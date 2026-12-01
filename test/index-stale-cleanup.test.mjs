// test/index-stale-cleanup.test.mjs —— 增量索引必须清理「口径外」的历史脏条目
//
// 守的是实测事故（2026-12-01）：
//   test/fixtures/eval-queries.json 在 skipReason 加了 test_fixture 规则之后
//   仍长期留在索引里——因为增量模式只删「本次点名且已消失」的条目，
//   没被点名的脏数据永远留着。它是评测查询原文，被索引后「查什么它都排第一」，
//   导致 MRR 从 0.767 假降到 0.658、hitRate 虚高。
//   指标失真比没有指标更危险：会让人误以为改动把检索质量改坏了。
import { test } from "node:test";
import assert from "node:assert/strict";
import fs from "node:fs";
import os from "node:os";
import path from "node:path";
import { DatabaseSync } from "node:sqlite";
import { ensureFresh } from "../lib/vector-index.mjs";
import { indexPath } from "../vector.js";

function makeRepo() {
  const dir = fs.mkdtempSync(path.join(os.tmpdir(), "stale-"));
  const write = (rel, body = "x") => {
    const p = path.join(dir, rel);
    fs.mkdirSync(path.dirname(p), { recursive: true });
    fs.writeFileSync(p, body);
  };
  write("src/a.js", "export const a = 1;");
  write("src/b.js", "export const b = 2;");
  write("test/fixtures/eval-queries.json", '{"query":"登录"}');
  return dir;
}

function chunkPaths(dir) {
  const db = new DatabaseSync(indexPath(dir), { readOnly: true });
  const rows = db.prepare("SELECT path FROM chunks").all().map((r) => r.path);
  db.close();
  return rows.sort();
}

test("增量索引：已存在的口径外条目（test/fixtures）必须被清掉", async () => {
  const dir = makeRepo();
  try {
    // 先全量建索引：test/fixtures 会被 skipReason 挡住，不会进库
    await ensureFresh(dir, { force: true });
    assert.equal(chunkPaths(dir).includes("test/fixtures/eval-queries.json"), false,
      "全量建索引时就不该收评测夹具");

    // 手工塞一条脏 chunk，模拟「旧规则时期建进库、之后再没被点名」的历史残留
    const db = new DatabaseSync(indexPath(dir));
    db.prepare("INSERT OR REPLACE INTO chunks(path, kind, mtime, tokens) VALUES(?,?,?,?)")
      .run("test/fixtures/eval-queries.json", "source", Date.now(), "[]");
    db.close();
    assert.ok(chunkPaths(dir).includes("test/fixtures/eval-queries.json"), "脏 chunk 已就位");

    // 只点名 src/a.js 的增量刷新（不点名那条脏数据）
    const res = await ensureFresh(dir, { files: ["src/a.js"], force: true });
    assert.equal(res.ok, true);
    assert.equal(chunkPaths(dir).includes("test/fixtures/eval-queries.json"), false,
      "未被点名但口径外的脏条目也必须清掉，否则它会永久污染检索");
    assert.equal(res.staleSkipped, 1, "清理数必须单独报出，与「文件已消失」区分");
  } finally { fs.rmSync(dir, { recursive: true, force: true }); }
});

test("增量索引：干净索引上清理是幂等的（不误删合法条目）", async () => {
  const dir = makeRepo();
  try {
    await ensureFresh(dir, { force: true });
    const before = chunkPaths(dir);
    assert.ok(before.includes("src/a.js") && before.includes("src/b.js"));
    // 连续两次增量，合法条目不得被误删
    await ensureFresh(dir, { files: ["src/a.js"], force: true });
    const after = chunkPaths(dir);
    assert.deepEqual(after, before, "合法条目必须原样保留");
    const res = await ensureFresh(dir, { files: ["src/b.js"], force: true });
    assert.equal(res.staleSkipped, undefined, "干净索引不该报清理数");
  } finally { fs.rmSync(dir, { recursive: true, force: true }); }
});
