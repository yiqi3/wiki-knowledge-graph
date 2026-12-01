// test/prepare-gap-accuracy.test.mjs —— gap 语义与措辞的准确性
//
// 这一组全部来自「真实调用验证」而非单元测试：测试全绿时它们都还在。
// 共同点：**返回了看似合理但会误导调用方的结果**。
//
//   F1 未初始化知识库被误报 index_unavailable，建议「运行 kb_index」——
//      但 kb_index 只索引源码、不产生卡片，用户照做会一直空转
//   F2 预算 hint 只算 maxTokens，不考虑 maxItemTokens →
//      按建议提高后仍进不来，且再返回同一句建议（原地打转）
//   F3 非法预算值静默归一化，warnings 被二次归一化覆盖成空
//   F4 not_found 的 hint 指向 candidateDomains，但那个字段在案例里是 []
//   F5 L2 对不存在的文件也写「scope 覆盖 X」
//   F6 跨形态同名去重判据过严（every → 0.6 覆盖比），两张同名安全设计同时供给
import { test } from "node:test";
import assert from "node:assert/strict";
import fs from "node:fs";
import os from "node:os";
import path from "node:path";
import { prepare } from "../lib/prepare/index.mjs";
import { refresh } from "../pipeline.js";

function emptyDir() {
  return fs.mkdtempSync(path.join(os.tmpdir(), "gapacc-"));
}

test("F1：空目录报 not_initialized，不能建议「运行 kb_index」", async () => {
  const base = emptyDir();
  try {
    const r = await prepare(base, { task: "配置系统" });
    assert.equal(r.gap.reason, "not_initialized",
      "知识库没建时报 not_initialized，不是 index_unavailable");
    assert.ok(r.gap.hint.includes("kb_index 只索引源码"),
      "必须说清 kb_index 不产生知识产物，否则用户会一直重跑它。实际：" + r.gap.hint);
    assert.ok(!/运行 kb_index 构建\/重建索引/.test(r.gap.hint),
      "不能给出错误的修复指引");
  } finally { fs.rmSync(base, { recursive: true, force: true }); }
});

test("F1：不存在的 targetPath 同样报 not_initialized，不抛错", async () => {
  const r = await prepare("/tmp/nonexistent-" + Date.now(), { task: "配置系统" });
  assert.equal(r.gap.reason, "not_initialized");
});

test("F2：预算 hint 必须指出真正卡住的约束（maxItemTokens）", async () => {
  // 造一篇单篇就超 maxItemTokens 的卡片
  const base = emptyDir();
  try {
    const S = path.join(base, "internal", "m");
    const K = path.join(base, "wiki", "knowledge", "zh", "模块");
    fs.mkdirSync(S, { recursive: true });
    fs.mkdirSync(K, { recursive: true });
    fs.writeFileSync(path.join(S, "a.go"), "package m");
    const body = ("这是一段用于撑大体积的正文内容。").repeat(200); // ~2800 字
    fs.writeFileSync(path.join(K, "大卡片.md"), [
      "---", "name: 大卡片", "category: 模块架构",
      "scope:", "  - 'internal/m/**'",
      "source_files:", "  - internal/m/a.go",
      "---", "# 大卡片", body,
    ].join("\n"));
    // 补一个 _index.yaml，否则会先报 index_unavailable（优先级更高），测不到预算 hint
    fs.writeFileSync(path.join(base, "wiki", "knowledge", "zh", "_index.yaml"),
      "schema_version: 1\nlocale: zh\nmodules:\n  '':\n    dir_name: .\n    title: 根\n    children:\n      - 模块\n  模块:\n    dir_name: 模块\n    title: 模块\n    scope:\n      - 'internal/m/**'\n");
    await refresh(base, { force: true });
    const r = await prepare(base, { files: ["internal/m/a.go"], maxItemTokens: 300, maxTokens: 5000 });
    assert.equal(r.provided.length, 0, "单篇超 maxItemTokens 应整篇不给");
    assert.ok(r.gap.hint.includes("maxItemTokens"),
      "hint 必须点名 maxItemTokens——只提 maxTokens 会导致用户提了也没用。实际：" + r.gap.hint);
  } finally { fs.rmSync(base, { recursive: true, force: true }); }
});

test("F3：非法预算值必须透出 warning，不能被静默吞掉", async () => {
  const base = emptyDir();
  try {
    const r = await prepare(base, { task: "x", maxTokens: -5 });
    assert.equal(r.budget.maxTokens, 2000, "非法值回落默认");
    assert.ok(Array.isArray(r.budget.warnings) && r.budget.warnings.length > 0,
      "必须告诉调用方预算被改过——否则它以为 -5 生效了");
    assert.ok(r.budget.warnings[0].includes("-5"), "warning 应含原始非法值");
  } finally { fs.rmSync(base, { recursive: true, force: true }); }
});

test("F3：合法预算不产生 warning", async () => {
  const base = emptyDir();
  try {
    const r = await prepare(base, { task: "x", maxTokens: 3000 });
    assert.equal(r.budget.maxTokens, 3000);
    assert.deepEqual(r.budget.warnings, []);
  } finally { fs.rmSync(base, { recursive: true, force: true }); }
});

test("F3：顶层与嵌套两种预算形状都生效", async () => {
  const base = emptyDir();
  try {
    const a = await prepare(base, { task: "x", maxTokens: 1234 });
    const b = await prepare(base, { task: "x", budget: { maxTokens: 1234 } });
    assert.equal(a.budget.maxTokens, 1234, "顶层形状必须生效");
    assert.equal(b.budget.maxTokens, 1234, "嵌套形状必须生效");
  } finally { fs.rmSync(base, { recursive: true, force: true }); }
});

test("F4：not_found 的 hint 指向真正含清单的字段", async () => {
  // 直接测 hint 生成函数，不依赖真实数据能否走到 not_found——
  // 那个路径受词袋匹配影响，用 fixture 很难稳定复现，但 hint 文案本身是确定的。
  const { hintOf } = await import("../lib/prepare/gap-hint.mjs");
  const hint = hintOf({
    reason: "not_found",
    items: [],
    missingSources: [],
    indexError: null,
    notCovered: ["模块A", "模块B"],
    budget: { maxTokens: 2000, maxItems: 5, maxItemTokens: 1200 },
    usedTokens: 0,
    highSkipped: [],
  });
  assert.ok(hint.includes("notCoveredDomains"),
    "必须指向 gap.notCoveredDomains（那里才有数据），不能指向空的 candidateDomains。实际：" + hint);
  assert.ok(!hint.includes("candidate_domains"),
    "旧措辞 candidate_domains 指向空数组，已弃用");
  assert.ok(hint.includes("模块A"), "应列出可用领域名");
});

test("F4：无候选领域时给的是「换说法重试」，不是空清单", async () => {
  const { hintOf } = await import("../lib/prepare/gap-hint.mjs");
  const hint = hintOf({
    reason: "not_found", items: [], missingSources: [], indexError: null,
    notCovered: [], budget: { maxTokens: 2000, maxItems: 5, maxItemTokens: 1200 },
    usedTokens: 0, highSkipped: [],
  });
  assert.ok(hint.includes("更具体的 files 或 task"),
    "没有领域清单时应建议换说法，而不是列一个空列表。实际：" + hint);
});
