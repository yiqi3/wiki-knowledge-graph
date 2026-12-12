// test/graph-rebuild-integrity.test.mjs —— 图谱重建的完整性：清空的库必须自愈、写入必须真的落盘
//
// 守两个都「不报错、只变空或变慢」的缺陷：
//   1. 「无变更不重建」只比对 mtime：建到一半被打断（图已清空、snap 还在）后永久空图；
//   2. 节点逐条 INSERT 等于每条单独落盘，1618 个文件实测 107 秒（改成单事务后 0.6 秒）。
import { test } from "node:test";
import assert from "node:assert/strict";
import fs from "node:fs";
import os from "node:os";
import path from "node:path";
import { DatabaseSync } from "node:sqlite";
import { buildGraph } from "../lib/graph/build.mjs";
import { queryGraph } from "../lib/graph/query.mjs";
import { graphDbPath } from "../lib/graph/db.mjs";

function makeRepo(n = 20) {
  const dir = fs.mkdtempSync(path.join(os.tmpdir(), "gint-"));
  fs.mkdirSync(path.join(dir, "src"), { recursive: true });
  for (let i = 0; i < n; i++) {
    fs.writeFileSync(
      path.join(dir, "src", `f${i}.mjs`),
      `export function fn${i}() { return ${i}; }\nexport class C${i} {}\n`
    );
  }
  return dir;
}

async function counts(dir) {
  const db = new DatabaseSync(await graphDbPath(dir));
  const nodes = db.prepare("SELECT COUNT(*) c FROM nodes").get().c;
  const edges = db.prepare("SELECT COUNT(*) c FROM edges").get().c;
  db.close();
  return { nodes, edges };
}

test("图被清空但快照还在时必须自愈重建，不能返回 0 节点", async () => {
  const dir = makeRepo();
  try {
    const first = await buildGraph(dir);
    assert.ok(first.nodes > 0, "首次建图应有节点");

    // 模拟「建到一半被打断」：节点与边都没了，snap 仍是完整的
    const db = new DatabaseSync(await graphDbPath(dir));
    db.exec("DELETE FROM nodes; DELETE FROM edges;");
    db.close();

    const again = await buildGraph(dir);
    assert.ok(again.nodes > 0, "空图必须重建，不能因为 mtime 没变就跳过");
    assert.equal(again.nodes, first.nodes, "重建后的节点数应与首次一致");
    assert.equal(again.edges, first.edges, "重建后的边数应与首次一致");
  } finally { fs.rmSync(dir, { recursive: true, force: true }); }
});

test("事务提交后写入真的落盘：改源码后新实体可查到", async () => {
  const dir = makeRepo();
  try {
    await buildGraph(dir);
    const before = await queryGraph(dir, { node: "fn0", kind: "function" });
    assert.ok(before.ok && before.node, "首次建图后 fn0 应可查");

    // 改内容并让 mtime 明显变化，再加一个全新实体
    await new Promise((r) => setTimeout(r, 20));
    fs.writeFileSync(
      path.join(dir, "src", "f0.mjs"),
      "export function fn0() { return 42; }\nexport function brandNew() { return 7; }\n"
    );
    const again = await buildGraph(dir);
    assert.ok(again.nodes > 0, "重建后节点数不能是 0（事务未提交会表现为全空）");

    const added = await queryGraph(dir, { node: "brandNew", kind: "function" });
    assert.ok(added.ok && added.node, "新增实体必须落盘可查，实际：" + JSON.stringify(added));
  } finally { fs.rmSync(dir, { recursive: true, force: true }); }
});

test("源码没变时重复建图结果稳定（自愈不得变成每次都重建出不同的图）", async () => {
  const dir = makeRepo();
  try {
    const first = await buildGraph(dir);
    const second = await buildGraph(dir);
    assert.equal(second.nodes, first.nodes, "节点数应稳定");
    assert.equal(second.edges, first.edges, "边数应稳定");
    const c = await counts(dir);
    assert.equal(c.nodes, first.nodes);
    assert.equal(c.edges, first.edges);
  } finally { fs.rmSync(dir, { recursive: true, force: true }); }
});
