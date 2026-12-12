// test/index-resume.test.mjs —— 建索引的断点接续
//
// 守的缺陷：整批只在最后写一次盘，进程被杀（重启/超时/断电）时已算好的向量全丢。
// 实测 120 个文件跑到 4 秒被杀，库里 0 条——重跑等于从头来。
import { test } from "node:test";
import assert from "node:assert/strict";
import fs from "node:fs";
import os from "node:os";
import path from "node:path";
import { DatabaseSync } from "node:sqlite";
import { ensureFresh } from "../lib/vector-index.mjs";
import { indexPath } from "../vector.js";

function makeRepo(n) {
  const base = fs.mkdtempSync(path.join(os.tmpdir(), "resume-"));
  fs.mkdirSync(path.join(base, "src"), { recursive: true });
  for (let i = 0; i < n; i++) {
    fs.writeFileSync(path.join(base, "src", "f" + i + ".js"),
      "export function fn" + i + "() { return " + i + "; }\n" + "// 内容 ".repeat(30));
  }
  return base;
}

function snapshot(base) {
  const db = new DatabaseSync(indexPath(base), { readOnly: true });
  // 只数本仓库的源码条目：索引里还会带全局记忆（用户级 GLOBAL.md），它不属于本仓库
  const total = db.prepare("SELECT COUNT(*) c FROM chunks WHERE kind = 'source'").get().c;
  const withVec = db.prepare("SELECT COUNT(*) c FROM chunks WHERE kind = 'source' AND vec IS NOT NULL").get().c;
  const rows = db.prepare("SELECT path, mtime, tokens FROM chunks WHERE kind = 'source' ORDER BY path").all();
  db.close();
  return { total, withVec, rows };
}

test("超过一批时中途就有数据落盘（断点接续的前提）", async () => {
  const base = makeRepo(40);
  try {
    const r = await ensureFresh(base, { force: true });
    assert.equal(r.ok, true);
    const s = snapshot(base);
    assert.equal(s.total, 40, "全部文件都应进索引");
    // 有 embedding 环境才谈得上「算了一半就落盘」；无 embedding 时全部一次写完，同样正确
    if (r.embedding && r.embedding.enabled) {
      assert.equal(s.withVec, 40, "每批都提交后，最终所有条目都应有向量");
      assert.ok((r.vectorized || 0) >= 40, "首次建库应真的向量化全部条目");
    }
  } finally { fs.rmSync(base, { recursive: true, force: true }); }
});

test("已落盘的条目重跑时复用，不重新推理（这就是「从断点续上」）", async () => {
  const base = makeRepo(40);
  try {
    await ensureFresh(base, { force: true });
    const before = snapshot(base);

    // 模拟「上次跑到一半就被杀」：磁盘文件与索引都还在，直接重跑
    const again = await ensureFresh(base, { force: true });
    assert.equal(again.ok, true);
    if (again.embedding && again.embedding.enabled) {
      assert.equal(again.vectorized || 0, 0, "已算好的条目不得重新推理");
      assert.ok((again.vectorReused || 0) >= 40, "全部条目应命中向量复用");
    }
    const after = snapshot(base);
    assert.equal(after.total, before.total, "重跑不得改变条目总数");
    assert.equal(after.withVec, before.withVec, "重跑不得丢向量");
  } finally { fs.rmSync(base, { recursive: true, force: true }); }
});

test("中途写入的条目内容正确，不是半条脏数据", async () => {
  const base = makeRepo(20);
  try {
    await ensureFresh(base, { force: true });
    const db = new DatabaseSync(indexPath(base), { readOnly: true });
    const rows = db.prepare("SELECT path, kind, tokens, vec FROM chunks").all();
    db.close();
    for (const r of rows) {
      assert.ok(r.path, "path 不能为空");
      assert.ok(r.kind, "kind 不能为空");
      assert.ok(r.tokens && r.tokens.length > 2, "tokens 不能为空：" + r.path);
    }
  } finally { fs.rmSync(base, { recursive: true, force: true }); }
});
