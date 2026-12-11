// test/graph-defines.test.mjs —— 图谱里不能有孤立节点
//
// 守的是「图谱看起来有几百个节点，实际能查的只有文件」这件事：
// 早先只注册实体节点、不连边，实测 392 个函数节点全部零连接，
// 邻居展开永远查不到它们，kb_graph_query 报的节点数是虚的。
import { test } from "node:test";
import assert from "node:assert/strict";
import fs from "node:fs";
import os from "node:os";
import path from "node:path";
import { DatabaseSync } from "node:sqlite";
import { buildGraph } from "../lib/graph/build.mjs";
import { queryGraph } from "../lib/graph/query.mjs";
import { graphDbPath } from "../lib/graph/db.mjs";

function makeRepo() {
  const dir = fs.mkdtempSync(path.join(os.tmpdir(), "gdef-"));
  const write = (rel, text) => {
    const p = path.join(dir, rel);
    fs.mkdirSync(path.dirname(p), { recursive: true });
    fs.writeFileSync(p, text);
  };
  write("lib/a.mjs", [
    "export function alpha() { return 1; }",
    "export function beta() { return 2; }",
    "export class Gamma {}",
  ].join("\n"));
  write("lib/b.mjs", "import { alpha } from './a.mjs';\nexport const run = () => alpha();\n");
  return dir;
}

test("建图后每个节点都必须至少有一条边", async () => {
  const dir = makeRepo();
  try {
    await buildGraph(dir);
    const db = new DatabaseSync(await graphDbPath(dir));
    const orphan = db.prepare(
      "SELECT COUNT(*) c FROM nodes n WHERE NOT EXISTS(" +
      "SELECT 1 FROM edges e WHERE e.src = n.id OR e.dst = n.id)"
    ).get().c;
    db.close();
    assert.equal(orphan, 0, "存在孤立节点——函数/类节点没连到定义它的文件，邻居展开查不到");
  } finally { fs.rmSync(dir, { recursive: true, force: true }); }
});

test("defines 边把函数节点连到它所在的文件", async () => {
  const dir = makeRepo();
  try {
    await buildGraph(dir);
    const q = await queryGraph(dir, { node: "alpha", kind: "function", depth: 1 });
    assert.ok(q.ok, "查询应成功：" + JSON.stringify(q));
    const names = (q.links || []).map((l) => l.name);
    assert.ok(names.includes("a.mjs") || names.some((n) => String(n).endsWith("a.mjs")),
      "alpha 必须能展开到定义它的文件 a.mjs，实际：" + JSON.stringify(names));
  } finally { fs.rmSync(dir, { recursive: true, force: true }); }
});

test("同一函数名在多个文件定义时，每个定义处都要连边", async () => {
  const dir = makeRepo();
  try {
    fs.writeFileSync(path.join(dir, "lib", "c.mjs"), "export function alpha() { return 3; }\n");
    await buildGraph(dir);
    const db = new DatabaseSync(await graphDbPath(dir));
    // 名字叫 alpha 的 function 节点（可能多个）都不该是孤立的
    const rows = db.prepare(
      "SELECT n.file, (SELECT COUNT(*) FROM edges e WHERE e.src = n.id OR e.dst = n.id) links " +
      "FROM nodes n WHERE n.kind = 'function' AND n.name = 'alpha'"
    ).all();
    db.close();
    assert.ok(rows.length >= 1, "至少要有一个 alpha 节点");
    for (const r of rows) {
      assert.ok(r.links > 0, `文件 ${r.file} 里的 alpha 是孤立节点`);
    }
  } finally { fs.rmSync(dir, { recursive: true, force: true }); }
});
