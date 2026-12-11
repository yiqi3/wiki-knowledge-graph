// test/coverage-denominator.test.mjs —— 覆盖率分母必须排除测试目录
//
// 守的是「测试没建卡」被显示成「知识库缺 40%」这件事：
// check-kb-sync.sh 明确不要求测试建卡，但覆盖率分母把 test/ 算进去，
// 于是真实缺口（业务代码没建卡）被大量测试文件稀释，看数字判断不出该补哪里。
import { test } from "node:test";
import assert from "node:assert/strict";
import fs from "node:fs";
import os from "node:os";
import path from "node:path";
import { isCoverageSource, collectSourceSet } from "../lib/source-set.mjs";
import { collectCoverageFiles } from "../lib/products.mjs";
import { handle } from "../lib/tools/admin.mjs";
import { ctx } from "../lib/tools/context.mjs";

function makeRepo() {
  const dir = fs.mkdtempSync(path.join(os.tmpdir(), "cov-"));
  const write = (rel) => {
    const p = path.join(dir, rel);
    fs.mkdirSync(path.dirname(p), { recursive: true });
    fs.writeFileSync(p, "x");
  };
  write("lib/core.mjs");
  write("bin/cli.mjs");
  write("test/core.test.mjs");
  write("test/nested/deep.test.mjs");
  write("tests/legacy.test.mjs");
  return dir;
}

test("isCoverageSource：测试目录不计入分母，业务代码计入", () => {
  assert.equal(isCoverageSource("test/a.test.mjs"), false);
  assert.equal(isCoverageSource("test/nested/deep.test.mjs"), false);
  assert.equal(isCoverageSource("tests/a.test.mjs"), false);
  assert.equal(isCoverageSource("lib/core.mjs"), true);
  assert.equal(isCoverageSource("bin/cli.mjs"), true);
  // 名字里带 test 但不是测试目录的，不能误伤
  assert.equal(isCoverageSource("lib/latest.mjs"), true);
  assert.equal(isCoverageSource("lib/contest/entry.mjs"), true);
});

test("collectCoverageFiles 排除测试，collectSourceSet 仍包含测试", async () => {
  const dir = makeRepo();
  try {
    const all = await collectSourceSet(dir);
    const cov = await collectCoverageFiles(dir);

    assert.ok(all.includes("test/core.test.mjs"), "全量源码集必须包含测试文件");
    assert.ok(!cov.includes("test/core.test.mjs"), "覆盖率分母不得包含测试文件");
    assert.ok(cov.includes("lib/core.mjs"), "业务代码必须在分母里");
    assert.ok(cov.length < all.length, "分母必须小于全量源码集");
  } finally { fs.rmSync(dir, { recursive: true, force: true }); }
});

test("kb_stats 的 source.total 与 collectCoverageFiles 同一口径（不含测试）", async () => {
  const dir = makeRepo();
  try {
    const kd = path.join(dir, "wiki", "knowledge", "zh");
    fs.mkdirSync(kd, { recursive: true });
    fs.writeFileSync(path.join(kd, "core.md"),
      "---\nkind: card\nname: 核心\ncategory: 业务逻辑\nscope: [\"lib/core.mjs\"]\nsource_files: [\"lib/core.mjs\"]\n---\n\n## 说明\n\n核心逻辑。\n");

    const res = await handle("kb_stats", { targetPath: dir }, ctx);
    const out = JSON.parse(res.text);
    // 分母 = lib/core.mjs + bin/cli.mjs（两个业务文件），测试文件三个都不该算
    assert.equal(out.source.total, 2, "kb_stats 分母必须排除 test/ 与 tests/");
    assert.equal(out.source.referenced, 1);
    assert.equal(out.source.coverage, "50.0%");
  } finally { fs.rmSync(dir, { recursive: true, force: true }); }
});

test("空壳判定不受影响：卡片引用测试文件时仍算「存在」", async () => {
  const dir = makeRepo();
  try {
    // 空壳判定走 collectSourceSet（不排除测试），否则引用测试文件的卡片会被误判为空壳
    const all = await collectSourceSet(dir);
    assert.ok(all.includes("test/core.test.mjs"),
      "引用测试文件的卡片不能被判成空壳——空壳判定必须看到测试文件");
  } finally { fs.rmSync(dir, { recursive: true, force: true }); }
});
