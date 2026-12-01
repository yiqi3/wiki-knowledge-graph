// test/prepare-relevance.test.mjs —— 不相关任务不得供给无关知识
//
// 这是「静默假装掌握」的另一面：不相关的任务也被塞进几篇知识，
// 调用方会以为这些就是相关材料，而 gap.reason 还报 budget_exhausted
// （意思是「找到了但预算不够」），而不是 not_found（「真的没找到」）。
//
// 实测（修复前，yiqi-panel）：
//   「量子计算模块怎么实现的」→ 供给 5 篇，gap.reason = budget_exhausted
//   根因有两层：
//     ① L3-a 标题匹配用固定 0.7 分，中文滑窗产生的「模块」这个通用词
//        让所有路径含「模块」的页面（核心功能模块/*）都被判为命中
//     ② L3-c/L4 的 score 写死常量（0.5 / 0.3），不反映真实相关度
//
// 修复：标题匹配过滤通用词并按命中词长度给分；L3-c/L4 用真实余弦分；
//       阶段 2.6 剔除 L3/L4 的低分候选（阈值 0.10），
//       但**不按分数砍 L1/L2**（确定性证据）。
import { test } from "node:test";
import assert from "node:assert/strict";
import fs from "node:fs";
import os from "node:os";
import path from "node:path";
import { prepare } from "../lib/prepare/index.mjs";
import { refresh } from "../pipeline.js";

function makeFixture() {
  const base = fs.mkdtempSync(path.join(os.tmpdir(), "rel-"));
  const S = path.join(base, "internal", "config");
  const K = path.join(base, "wiki", "knowledge", "zh", "配置系统");
  fs.mkdirSync(S, { recursive: true });
  fs.mkdirSync(K, { recursive: true });
  fs.writeFileSync(path.join(S, "config.go"), "package config");
  const card = (name, body) => [
    "---", "name: " + name, "category: 模块架构",
    "scope:", "  - 'internal/config/**'",
    "source_files:", "  - internal/config/config.go",
    "---", "# " + name, body,
  ].join("\n");
  // 一篇真与「配置加载」相关
  fs.writeFileSync(path.join(K, "配置加载机制.md"),
    card("配置加载机制", "配置加载机制负责解析配置文件、校验参数、注入默认值。配置加载发生在服务启动阶段。".repeat(3)));
  return base;
}

test("完全不相关的任务 → 不供给任何知识，且不谎报 budget_exhausted", async () => {
  const base = makeFixture();
  try {
    await refresh(base, { force: true });
    const r = await prepare(base, { task: "量子计算模块怎么实现的" });
    assert.equal(r.provided.length, 0,
      "不相关任务不该供给知识，实际给了 " + r.provided.map((p) => p.path).join(", "));
    // 核心断言：绝不能报 budget_exhausted。
    // 那个语义是「找到了但预算不够」，会让调用方误以为「提高 maxTokens 就能拿到」，
    // 而实际上是真的没有这方面知识。
    assert.notEqual(r.gap.reason, "budget_exhausted",
      "不相关任务不能报 budget_exhausted——那是「找到了但预算不够」的语义");
    // fixture 没有 _index.yaml，所以模块导航不可用 → index_unavailable 是正确报告；
    // 真实仓库（有 _index.yaml）会是 not_found。两种都算「如实报告没找到」。
    assert.ok(["not_found", "index_unavailable"].includes(r.gap.reason),
      "应如实报告「没找到」，实际：" + r.gap.reason);
  } finally { fs.rmSync(base, { recursive: true, force: true }); }
});

test("相关任务仍能正常命中（修复不能把召回也砍掉）", async () => {
  const base = makeFixture();
  try {
    await refresh(base, { force: true });
    const r = await prepare(base, { task: "配置加载机制是怎么实现的" });
    assert.ok(r.provided.length > 0, "相关任务必须有供给");
    assert.ok(r.provided.some((p) => p.path.includes("配置加载机制")),
      "应命中配置加载机制，实际：" + r.provided.map((p) => p.path).join(", "));
  } finally { fs.rmSync(base, { recursive: true, force: true }); }
});

test("L1 确定性映射不受低分过滤影响（按文件问就不该被判无关）", async () => {
  const base = makeFixture();
  try {
    await refresh(base, { force: true });
    // 用 files 走 L1：source_files 精确映射，是确定性证据
    const r = await prepare(base, { files: ["internal/config/config.go"] });
    assert.ok(r.provided.length > 0,
      "L1 是确定性映射，不能因分数低被过滤掉——否则「按文件问」会失效");
  } finally { fs.rmSync(base, { recursive: true, force: true }); }
});
