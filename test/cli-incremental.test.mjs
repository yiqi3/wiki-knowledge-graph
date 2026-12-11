// test/cli-incremental.test.mjs —— CLI --incremental 必须真的增量
//
// 守的是一个曾经「参数被解析但没生效」的缺陷：cmdIndex 读了 --incremental，
// 但实际一律走 refresh(root, { force: true }) 全量刷新，参数只出现在返回值里。
// 这类缺陷不会报错，只会让人以为省了时间。
//
// 两条契约：
//   1. 点名的文件只重建它自己，其余 chunk 原样不动（增量语义）
//   2. 变更数超过清单上限时退回全量——只刷前 N 个、剩下的静默不刷比全量危险得多
import { test } from "node:test";
import assert from "node:assert/strict";
import fs from "node:fs";
import os from "node:os";
import path from "node:path";
import { DatabaseSync } from "node:sqlite";
import { refresh } from "../pipeline.js";
import { ensureFresh, indexPath } from "../vector.js";

function makeRepo() {
  const base = fs.mkdtempSync(path.join(os.tmpdir(), "cli-inc-"));
  const write = (rel, text) => {
    const abs = path.join(base, rel);
    fs.mkdirSync(path.dirname(abs), { recursive: true });
    fs.writeFileSync(abs, text);
  };
  write("src/a.js", "export const a = 1;\n");
  write("src/b.js", "export const b = 2;\n");
  write("src/c.js", "export const c = 3;\n");
  return base;
}

function chunkMtimes(base) {
  // 直接读索引库拿每个 chunk 的 mtime：这是「有没有被重建」最直接的证据
  const db = new DatabaseSync(indexPath(base));
  const rows = db.prepare("SELECT path, mtime FROM chunks").all();
  db.close();
  return new Map(rows.map((r) => [r.path, r.mtime]));
}

test("refresh 传 files 时只重建点名文件，其余 chunk 的 mtime 不变", async () => {
  const base = makeRepo();
  try {
    await ensureFresh(base, { force: true });
    const before = chunkMtimes(base);
    assert.ok(before.size >= 3, "全量索引后至少应有 3 条 chunk");

    // 只改一个文件，然后只点名刷新它
    await new Promise((r) => setTimeout(r, 20)); // 让 mtime 明显变化
    fs.writeFileSync(path.join(base, "src/a.js"), "export const a = 111;\n");
    const r = await refresh(base, { force: true, files: ["src/a.js"] });
    assert.equal(r.vector.incremental, true, "应当报告增量模式");
    assert.equal(r.graph, undefined, "增量模式不重建图谱（两遍处理与按文件增量语义冲突）");

    const after = chunkMtimes(base);
    assert.notEqual(after.get("src/a.js"), before.get("src/a.js"), "点名文件必须被重建");
    assert.equal(after.get("src/b.js"), before.get("src/b.js"), "未点名文件不得被重建");
    assert.equal(after.get("src/c.js"), before.get("src/c.js"), "未点名文件不得被重建");
  } finally {
    fs.rmSync(base, { recursive: true, force: true });
  }
});

test("点名的文件已不存在时删除其 chunk（增量语义里的「删除」）", async () => {
  const base = makeRepo();
  try {
    await ensureFresh(base, { force: true });
    fs.rmSync(path.join(base, "src/b.js"));
    await refresh(base, { force: true, files: ["src/b.js"] });
    const after = chunkMtimes(base);
    assert.equal(after.has("src/b.js"), false, "消失的文件必须从索引里移除");
    assert.ok(after.has("src/a.js"), "未点名的文件必须还在");
  } finally {
    fs.rmSync(base, { recursive: true, force: true });
  }
});
