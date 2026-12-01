// test/vector-exact.test.mjs —— 精确标识符检索回归测试
//
// 代码场景最高频的查询不是「自然语言同义词」，而是「搜一个准确的名字」：
// 文件路径、函数名、配置项。词袋 TF-IDF 在这类查询上是失效的。
//
// 实测（yiqi-panel，修复前）：
//   internal/filemgr/path.go → 目标排 36/97，top1 是 internal/api/handlers_files.go
//   handlers_config          → 未进 top5
// 根因：tokenize 先 toLowerCase 再按 [a-z0-9_]{2,} 取词，
// 路径 "internal/filemgr/path.go" 被切成 internal/filemgr/path/go 几个词，
// 每个词在大量文件里都出现，区分度被稀释。
import { test } from "node:test";
import assert from "node:assert/strict";
import { extractIdentifiers, exactScore, applyExactBoost } from "../lib/vector-exact.mjs";

test("extractIdentifiers：路径、文件名、下划线符号、驼峰、全大写", () => {
  assert.deepEqual(extractIdentifiers("internal/filemgr/path.go").sort(), ["internal/filemgr/path.go", "path.go"].sort());
  assert.ok(extractIdentifiers("LOAD_SERVER_CFG").includes("LOAD_SERVER_CFG"));
  assert.ok(extractIdentifiers("rp_session").includes("rp_session"));
  assert.ok(extractIdentifiers("LoadServerCfg").includes("LoadServerCfg"));
  assert.ok(extractIdentifiers("改一下 auth.go 的登录").includes("auth.go"));
});

test("extractIdentifiers：普通中文与短词不产生标识符", () => {
  assert.deepEqual(extractIdentifiers("配置加载怎么实现的"), []);
  assert.deepEqual(extractIdentifiers("OK"), [], "两字大写词不应算标识符");
});

test("exactScore：路径完全相等得最高分", () => {
  assert.equal(exactScore("internal/filemgr/path.go", "internal/filemgr/path.go", ""), 100);
});

test("exactScore：文件名后缀匹配也算命中", () => {
  assert.equal(exactScore("auth.go", "internal/api/auth.go", ""), 100);
});

test("exactScore：下划线/驼峰归一化后相等（LOAD_SERVER_CFG ≈ LoadServerCfg）", () => {
  // 这是代码检索最常见的「命名风格不一致」问题
  assert.equal(exactScore("LOAD_SERVER_CFG", "internal/config/config.go", "loadservercfg"), 90);
  assert.equal(exactScore("LoadServerCfg", "internal/config/config.go", "loadservercfg"), 90);
});

test("exactScore：不相关路径得 0", () => {
  assert.equal(exactScore("internal/filemgr/path.go", "docs/README.md", "hello world"), 0);
});

test("applyExactBoost：精确命中的排在前面", () => {
  const hits = [
    { path: "internal/api/handlers_files.go", score: 0.9 },
    { path: "internal/filemgr/path.go", score: 0.1 },
  ];
  const out = applyExactBoost("internal/filemgr/path.go", hits);
  assert.equal(out[0].path, "internal/filemgr/path.go", "精确命中的必须置顶，不管词袋分多低");
  assert.equal(out[0].exact, 100);
});
