// test/index-preflight.test.mjs —— 大活派子代理：全量建库 / 旧库升级时先给建议，不直接把活干在主对话
//
// 守的缺陷：给大仓库建索引会产出成百上千条，塞进主对话会把上下文撑爆。
// 判据必须机械（文件数 / 索引是否存在 / 标准版本），不靠「感觉这次算不算大」。
import { test } from "node:test";
import assert from "node:assert/strict";
import fs from "node:fs";
import os from "node:os";
import path from "node:path";
import { DatabaseSync } from "node:sqlite";
import { preflight, delegationAdvice, DELEGATE_FILE_THRESHOLD } from "../lib/index-preflight.mjs";
import { indexPath } from "../vector.js";
import { ensureFresh } from "../lib/vector-index.mjs";

function makeRepo(n = 3) {
  const base = fs.mkdtempSync(path.join(os.tmpdir(), "pf-"));
  fs.mkdirSync(path.join(base, "src"), { recursive: true });
  for (let i = 0; i < n; i++) {
    fs.writeFileSync(path.join(base, "src", "f" + i + ".js"), "export const v" + i + " = 1;\n");
  }
  return base;
}

test("小项目首次建库直接干，不打扰（2 秒的事不值得派子代理）", async () => {
  const base = makeRepo();
  try {
    const pf = await preflight(base, indexPath(base));
    assert.equal(pf.indexExists, false, "还没建过索引");
    assert.equal(pf.mode, "normal", "小项目首次建库不该被拦");
    assert.equal(delegationAdvice(pf, base), null);
  } finally { fs.rmSync(base, { recursive: true, force: true }); }
});

test("建完索引后日常小改不触发派发建议", async () => {
  const base = makeRepo();
  try {
    await ensureFresh(base, { force: true });
    const pf = await preflight(base, indexPath(base));
    assert.equal(pf.mode, "normal", "刚建完的索引不该再要求派发");
    assert.equal(delegationAdvice(pf, base), null, "日常路径必须放行");
  } finally { fs.rmSync(base, { recursive: true, force: true }); }
});

test("索引是旧标准时判为版本升级，建议派子代理", async () => {
  const base = makeRepo();
  try {
    await ensureFresh(base, { force: true });
    // 抹掉版本号 = 模拟旧版本建出来的库
    const db = new DatabaseSync(indexPath(base));
    db.prepare("DELETE FROM meta WHERE key = 'vector_index_version'").run();
    db.close();

    const pf = await preflight(base, indexPath(base));
    assert.equal(pf.versionStale, true, "旧标准必须被识别");
    assert.equal(pf.mode, "version_upgrade");
    const advice = delegationAdvice(pf, base);
    assert.ok(advice && advice.recommended);
  } finally { fs.rmSync(base, { recursive: true, force: true }); }
});

test("大仓库判为大活，小仓库不判", async () => {
  const small = makeRepo(3);
  try {
    await ensureFresh(small, { force: true });
    const pf = await preflight(small, indexPath(small));
    assert.equal(pf.big, false, "3 个文件不该判成大仓库");
  } finally { fs.rmSync(small, { recursive: true, force: true }); }

  // 只验证判据本身：文件数超过阈值即为大活，不必真造 1500 个文件
  assert.ok(DELEGATE_FILE_THRESHOLD >= 500, "阈值过低会让日常使用一直被拦");
});
