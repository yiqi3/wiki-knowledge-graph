// test/write-incremental-refresh.test.mjs —— 写入后的刷新只重建被写的文件
//
// 守的缺陷：写一张卡片会触发全库重建。大库实测每次写卡 2~3 秒，
// 而真正变的只有那一条 chunk——写 20 张卡要等一分钟，看起来像「知识库很慢」。
import { test } from "node:test";
import assert from "node:assert/strict";
import fs from "node:fs";
import os from "node:os";
import path from "node:path";
import { DatabaseSync } from "node:sqlite";
import { refreshAfterWrite, toRel } from "../lib/tools/context.mjs";
import { ensureFresh, indexPath } from "../vector.js";

function makeRepo() {
  const base = fs.mkdtempSync(path.join(os.tmpdir(), "winc-"));
  fs.mkdirSync(path.join(base, "src"), { recursive: true });
  for (const n of ["a", "b", "c"]) {
    fs.writeFileSync(path.join(base, "src", n + ".js"), "export const " + n + "Token = 1;\n");
  }
  return base;
}

function chunkMtimes(base) {
  const db = new DatabaseSync(indexPath(base));
  const rows = db.prepare("SELECT path, mtime FROM chunks").all();
  db.close();
  return new Map(rows.map((r) => [r.path, r.mtime]));
}

test("refreshAfterWrite 传 files 时只重建点名的文件", async () => {
  const base = makeRepo();
  try {
    await ensureFresh(base, { force: true });
    const before = chunkMtimes(base);
    assert.ok(before.size >= 3, "全量索引后至少应有 3 条 chunk");

    await new Promise((r) => setTimeout(r, 20));
    const target = path.join(base, "src", "a.js");
    fs.writeFileSync(target, "export const aToken = 999;\n");

    const r = await refreshAfterWrite(base, { files: [toRel(base, target)] });
    assert.equal(r.synced, true, "写入后的刷新必须真的执行（不能被限频吞掉）");

    const after = chunkMtimes(base);
    assert.notEqual(after.get("src/a.js"), before.get("src/a.js"), "被写的文件必须重建");
    assert.equal(after.get("src/b.js"), before.get("src/b.js"), "没写的文件不得被重建");
    assert.equal(after.get("src/c.js"), before.get("src/c.js"), "没写的文件不得被重建");
  } finally { fs.rmSync(base, { recursive: true, force: true }); }
});

test("toRel：仓库内给相对路径，仓库外保留绝对路径", () => {
  assert.equal(toRel("/repo", "/repo/wiki/knowledge/zh/a.md"), "wiki/knowledge/zh/a.md");
  assert.equal(toRel("/repo", "/elsewhere/GLOBAL.md"), "/elsewhere/GLOBAL.md");
});
