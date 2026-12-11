// test/source-set.test.mjs —— 「什么算源码」单一来源的回归测试
//
// 守的是 api.yiqion.cn 2026-12-01 的实测事故：
//   快照 8804 条里 7866 条是 runtime/ 下的运行时垃圾（7857 个 Go 编译缓存），
//   真实源码只有 882 条；覆盖率分母虚高 10 倍（1.3% vs 真实 12.6%）。
// 根因是三处各自维护源码集合口径，snapshot.mjs 与 products.mjs 缺了
// 扩展名白名单与敏感路径过滤。本测试钉住「三处必须同一口径」这件事本身，
// 而不是只测某个函数——只测单个函数的话，下次再有人另写一份照样能过。
import { test } from "node:test";
import assert from "node:assert/strict";
import fs from "node:fs";
import os from "node:os";
import path from "node:path";
import { isSourceFile, isSourceExt, isSensitivePath, collectSourceSet } from "../lib/source-set.mjs";
import { buildSnapshot } from "../lib/snapshot.mjs";
import { collectSourceFiles } from "../lib/products.mjs";
import { skipReason } from "../lib/vector-collect.mjs";

// 造一个含「源码 + 运行时垃圾」的最小仓库，复刻事故现场的目录形态
function makeRepo() {
  const dir = fs.mkdtempSync(path.join(os.tmpdir(), "srcset-"));
  const write = (rel) => {
    const p = path.join(dir, rel);
    fs.mkdirSync(path.dirname(p), { recursive: true });
    fs.writeFileSync(p, "x");
  };
  write("internal/app/x.go");
  write("static/js/a.js");
  write("README.md");
  write("runtime/debug.log");
  write("runtime/.gocache/aa/bb-d");          // 无扩展名的 Go 编译缓存（事故主体）
  write("runtime/.gocache/cc/dd-d");
  write("node_modules/pkg/index.js");
  write(".keys/enc.key");
  write("proxy/config.yaml");
  write("bin/aiapigo");                        // 编译产物，无扩展名
  write("proxy/GeoSite.dat");
  return dir;
}

test("isSourceFile：运行时垃圾与二进制一律不算源码", () => {
  // 事故主体：无扩展名的编译缓存
  assert.equal(isSourceFile("runtime/.gocache/aa/bb-d"), false);
  assert.equal(isSourceFile("runtime/debug.log"), false);
  assert.equal(isSourceFile("bin/aiapigo"), false);
  assert.equal(isSourceFile("proxy/GeoSite.dat"), false);
  // 真实源码
  assert.equal(isSourceFile("internal/app/x.go"), true);
  assert.equal(isSourceFile("static/js/a.js"), true);
  assert.equal(isSourceFile("README.md"), true);
  // 忽略目录与敏感文件
  assert.equal(isSourceFile("node_modules/pkg/index.js"), false);
  assert.equal(isSourceFile(".keys/enc.key"), false);
  assert.equal(isSourceFile("proxy/config.yaml"), false);
});

test("isSourceExt：无扩展名文件判否（gocache 正是这一类）", () => {
  assert.equal(isSourceExt("runtime/.gocache/aa/bb-d"), false);
  assert.equal(isSourceExt("internal/app/x.go"), true);
  assert.equal(isSourceExt("a.GO"), true, "扩展名大小写不敏感");
});

test("isSensitivePath：runtime/ 在任何深度都被拦（不只是顶层）", () => {
  assert.equal(isSensitivePath("runtime/debug.log"), true);
  assert.equal(isSensitivePath("sub/runtime/x.txt"), true, "嵌套 runtime/ 同样敏感");
  assert.equal(isSensitivePath("internal/app/x.go"), false);
  assert.equal(isSensitivePath(".keys/enc.key"), true);
});

test("runtime/ 提前剪枝不得改变「什么算源码」的结论", async () => {
  // runtime 现在同时在两处出现：IGNORE_DIRS（glob 提前剪枝，快）
  // 与 SENSITIVE_PATH_PATTERNS（路径兜底，稳）。
  // 这是同一个判断的两种表达，不是两套口径——但若两者不一致，
  // 就会出现「扫得到但被判敏感」或反之的错位。本测试钉死它们等价。
  const dir = makeRepo();
  try {
    // runtime 下的源码文件（有合法扩展名）也必须被判非源码：
    // 目录级的判断优先，不因为「扩展名看起来像源码」就放行
    fs.writeFileSync(path.join(dir, "runtime", "conf.js"), "x");
    assert.equal(isSourceFile("runtime/conf.js"), false,
      "runtime/ 下即使扩展名合法也不算源码（目录级判断优先）");
    const files = await collectSourceSet(dir);
    assert.ok(!files.some((f) => f.startsWith("runtime/")), "扫描结果不得含 runtime/ 下任何文件");
    // 嵌套的 runtime/ 同样不得进入源码集合
    fs.mkdirSync(path.join(dir, "sub", "runtime"), { recursive: true });
    fs.writeFileSync(path.join(dir, "sub", "runtime", "y.js"), "x");
    const again = await collectSourceSet(dir);
    assert.ok(!again.some((f) => f.includes("runtime/")), "嵌套 runtime/ 也不得进源码集合");
  } finally { fs.rmSync(dir, { recursive: true, force: true }); }
});

test("collectSourceSet：只返回真实源码，垃圾与缓存全部剔除", async () => {
  const dir = makeRepo();
  try {
    const files = await collectSourceSet(dir);
    assert.deepEqual(files.sort(), ["README.md", "internal/app/x.go", "static/js/a.js"]);
  } finally { fs.rmSync(dir, { recursive: true, force: true }); }
});

test("三处口径一致：快照文件集 / 覆盖率分母 / 索引判定必须同一结论", async () => {
  const dir = makeRepo();
  try {
    const snap = await buildSnapshot(dir);
    const snapFiles = Object.keys(snap);
    const coverFiles = await collectSourceFiles(dir);
    const setFiles = await collectSourceSet(dir);

    // 快照与覆盖率分母必须逐位相同——这正是事故里不一致的地方
    assert.deepEqual(snapFiles.sort(), coverFiles.sort(),
      "快照文件集与覆盖率分母必须完全一致（事故根因就是这两处各算一套）");
    assert.deepEqual(snapFiles.sort(), setFiles.sort());

    // 事故主体绝不能出现在任何一处
    for (const f of snapFiles) {
      assert.ok(!f.startsWith("runtime/"), "runtime/ 不得进快照：" + f);
      assert.ok(!f.startsWith("node_modules/"), "node_modules 不得进快照：" + f);
    }
    // 索引判定（skipReason）对同一批文件也不得放行垃圾：
    // 它是「能不能进检索库」，规则更严，所以只断言「源码文件不会被 skip」这一方向
    for (const f of setFiles) {
      assert.equal(skipReason(f), null, "源码文件不该被索引跳过：" + f);
    }
  } finally { fs.rmSync(dir, { recursive: true, force: true }); }
});

test("collectSourceSet：unignore 放开 wiki/ 时仍过滤垃圾", async () => {
  const dir = makeRepo();
  try {
    fs.mkdirSync(path.join(dir, "wiki", "knowledge", "zh"), { recursive: true });
    fs.writeFileSync(path.join(dir, "wiki", "knowledge", "zh", "a.md"), "x");
    const withWiki = await collectSourceSet(dir, { unignore: ["wiki"] });
    assert.ok(withWiki.includes("wiki/knowledge/zh/a.md"), "放开后 wiki/ 计入");
    assert.ok(!withWiki.some((f) => f.startsWith("runtime/")), "放开 wiki 不得顺带放进 runtime/");
    // 两次调用互不影响
    const again = await collectSourceSet(dir);
    assert.ok(!again.some((f) => f.startsWith("wiki/")));
  } finally { fs.rmSync(dir, { recursive: true, force: true }); }
});

test("buildSnapshot：scope 不能绕过过滤（点名 runtime/** 也塞不进缓存）", async () => {
  const dir = makeRepo();
  try {
    const snap = await buildSnapshot(dir, ["runtime/**", "internal/**"]);
    const files = Object.keys(snap);
    assert.ok(!files.some((f) => f.startsWith("runtime/")),
      "scope 是「看哪些文件」的视角，不是「什么算源码」的后门");
    assert.ok(files.includes("internal/app/x.go"), "scope 内的真实源码照常收录");
  } finally { fs.rmSync(dir, { recursive: true, force: true }); }
});
