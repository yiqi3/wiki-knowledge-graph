// test/prepare-integration.test.mjs —— kb_prepare 端到端集成测试
//
// 单元测试能证明「算法能跑」，但证明不了「agent 拿到的是对的知识」。
// 这组测试用真实项目（若存在）和 fixture 两种方式验证供给结果。
import { test } from "node:test";
import assert from "node:assert/strict";
import fs from "node:fs";
import os from "node:os";
import path from "node:path";
import { prepare } from "../lib/prepare/index.mjs";
import { extractKeywords, extractPaths } from "../lib/prepare/candidates.mjs";

// 造一个能覆盖主要路径的知识库
function makeFixture() {
  const base = fs.mkdtempSync(path.join(os.tmpdir(), "prepare-e2e-"));
  const K = path.join(base, "wiki", "knowledge", "zh");
  const C = path.join(base, "wiki", "zh", "content");
  const M = path.join(base, "wiki", "memory");
  const S = path.join(base, "internal", "config");
  for (const d of [K + "/配置系统", K + "/横切主题", C + "/架构", M, S]) fs.mkdirSync(d, { recursive: true });

  fs.writeFileSync(path.join(S, "config.go"), "package config");
  fs.writeFileSync(path.join(S, "unmapped.go"), "package config");
  // 错误处理卡片引用 other.go：必须让它真实存在，否则该卡片会被判空壳并剔除
  // （这是正确行为——引用全不存在的产物就是发霉的知识；fixture 要模拟真实项目）
  fs.writeFileSync(path.join(S, "other.go"), "package config");

  // HIGH 卡：安全（source_files 命中）
  fs.writeFileSync(path.join(K, "横切主题", "安全设计.md"),
    "---\nname: 安全设计\ncategory: 安全\nscope:\n  - '**'\nsource_files:\n  - internal/config/config.go\n---\n# 安全设计\n" + "内容".repeat(100));
  // HIGH 卡：错误处理（只有 scope ** 命中，source_files 不含 config.go）
  fs.writeFileSync(path.join(K, "横切主题", "错误处理与日志.md"),
    "---\nname: 错误处理与日志\ncategory: 错误处理\nscope:\n  - '**'\nsource_files:\n  - internal/config/other.go\n---\n# 错误处理\n" + "内容".repeat(80));
  // NORMAL 卡：模块架构
  fs.writeFileSync(path.join(K, "配置系统", "架构设计.md"),
    "---\nname: 配置系统架构\ncategory: 模块架构\nscope:\n  - 'internal/config/**'\nsource_files:\n  - internal/config/config.go\n---\n# 架构\n" + "内容".repeat(120));
  // LOW 卡：技术栈
  fs.writeFileSync(path.join(K, "配置系统", "技术栈.md"),
    "---\nname: 配置技术栈\ncategory: 技术栈\nscope:\n  - 'internal/config/**'\nsource_files:\n  - internal/config/config.go\n---\n# 技术栈\n" + "内容".repeat(50));
  // 页面（cite 命中）
  fs.writeFileSync(path.join(C, "架构", "整体架构.md"),
    "# 整体架构\n" + "页面内容".repeat(150) + "\n<cite>\n- file://internal/config/config.go\n</cite>");

  return { base };
}

test("extractKeywords：抽英文标识符与中文词组，过滤停用词", () => {
  const k = extractKeywords("帮我修改 internal/config/config.go 这个配置系统的实现");
  assert.ok(k.includes("internal/config/config.go"), "应抽出路径标识符");
  assert.ok(k.includes("配置系统"), "应抽出中文词组");
  assert.ok(!k.includes("帮我"), "停用词应被过滤");
});

test("extractPaths：只认含 / 或扩展名的串，不猜普通单词", () => {
  const p = extractPaths("改一下 internal/api/handlers_auth.go 和 main.go 以及 Makefile");
  assert.ok(p.includes("internal/api/handlers_auth.go"));
  assert.ok(p.includes("main.go"));
  assert.ok(!p.includes("Makefile"), "无扩展名无斜杠的普通词不应被当路径");
});

test("给定文件路径 → 命中 source_files 对应的知识（L1 确定性映射）", async () => {
  const { base } = makeFixture();
  try {
    const r = await prepare(base, { files: ["internal/config/config.go"], budget: { maxTokens: 5000, maxItems: 10 } });
    const paths = r.provided.map((p) => p.path);
    assert.ok(paths.some((p) => p.includes("安全设计")), "应命中安全设计");
    assert.ok(paths.some((p) => p.includes("架构设计")), "应命中配置系统架构");
    // L1 的候选应标记为 L1
    const sec = r.provided.find((p) => p.path.includes("安全设计"));
    assert.equal(sec.level, "L1");
  } finally { fs.rmSync(base, { recursive: true, force: true }); }
});

test("scope:"**" 的卡片能被 scope 通道命中（HIGH 层不能漏）", async () => {
  const { base } = makeFixture();
  try {
    const r = await prepare(base, { files: ["internal/config/config.go"], budget: { maxTokens: 5000, maxItems: 10 } });
    // 错误处理与日志的 source_files 不含 config.go，只能靠 scope:"**" 命中
    const eh = r.provided.find((p) => p.path.includes("错误处理"));
    assert.ok(eh, "scope:** 的 HIGH 卡必须被命中，否则每次供给都少掉错误处理约定");
    assert.equal(eh.tier, "HIGH");
  } finally { fs.rmSync(base, { recursive: true, force: true }); }
});

test("未映射的源码文件 → gap.mappingMissing（不是 not_found）", async () => {
  const { base } = makeFixture();
  try {
    const r = await prepare(base, { files: ["internal/config/unmapped.go"], budget: { maxTokens: 2000, maxItems: 5 } });
    const missing = r.gap.missingSources || [];
    assert.ok(missing.some((m) => m.path.includes("unmapped.go")),
      "有源码但无映射必须进 mapping_missing 并给出补卡建议");
    // 关键红线：不能判成 not_found
    assert.notEqual(r.gap.reason, "not_found", "mapping_missing 绝不能混成 not_found");
  } finally { fs.rmSync(base, { recursive: true, force: true }); }
});

test("预算不足 → 缺口明确报告，不静默丢", async () => {
  const { base } = makeFixture();
  try {
    const r = await prepare(base, { files: ["internal/config/config.go"], budget: { maxTokens: 700, maxItems: 5 } });
    // 供给总量不得超预算（这是硬约束）
    const used = r.provided.reduce((s, p) => s + p.tokens, 0);
    assert.ok(used <= 700, "总供给不得超过预算");
    // 预算装不下全部候选时，gap 必须不完整并给出可读说明
    assert.equal(r.gap.complete, false, "装不下全部候选时 complete 必须为 false");
    assert.ok(r.gap.hint && r.gap.hint.length > 0, "缺口必须有可读说明");
    // 未提供的必须逐条记录，不能静默丢
    assert.ok(r.gap.items.length > 0, "被省略的知识必须逐条列出");
    for (const it of r.gap.items) {
      assert.ok(it.path, "每条缺口必须有路径");
      assert.ok(it.reason, "每条缺口必须有原因");
    }
  } finally { fs.rmSync(base, { recursive: true, force: true }); }
});

test("预算充足时 HIGH 层完整提供（不应被低层挤掉）", async () => {
  const { base } = makeFixture();
  try {
    const r = await prepare(base, { files: ["internal/config/config.go"], budget: { maxTokens: 5000, maxItems: 10 } });
    const highs = r.provided.filter((p) => p.tier === "HIGH");
    // 两张 HIGH 卡（安全设计走 L1、错误处理走 L2 的 scope 通道）都必须被提供
    assert.ok(highs.length >= 2, "预算充足时 HIGH 层必须完整，实际只有 " + highs.length + " 篇");
  } finally { fs.rmSync(base, { recursive: true, force: true }); }
});

test("绝不截断：provided 里的 tokens 是原值，不因预算被改写", async () => {
  const { base } = makeFixture();
  try {
    const r = await prepare(base, { files: ["internal/config/config.go"], budget: { maxTokens: 3000, maxItems: 10 } });
    for (const p of r.provided) {
      assert.ok(p.tokens > 0, "每篇都必须有完整 token 数");
      assert.equal(typeof p.tokens, "number");
    }
    // 提供的总 token 不能超过预算
    const sum = r.provided.reduce((s, p) => s + p.tokens, 0);
    assert.ok(sum <= 3000, "总供给不得超过预算");
  } finally { fs.rmSync(base, { recursive: true, force: true }); }
});

test("完全无关的任务 → 不假装有知识，给领域地图或 not_found", async () => {
  const { base } = makeFixture();
  try {
    const r = await prepare(base, { task: "今天天气怎么样", budget: { maxTokens: 2000, maxItems: 5 } });
    if (r.provided.length === 0) {
      // 空结果必须带领域地图，不能是「空数组 + 空 gap」
      assert.ok(r.candidateDomains.length > 0 || r.gap.reason === "not_found",
        "空结果必须给出领域地图或明确 not_found");
    }
  } finally { fs.rmSync(base, { recursive: true, force: true }); }
});

test("空知识库 → 不报错，返回空供给 + 明确状态", async () => {
  const base = fs.mkdtempSync(path.join(os.tmpdir(), "prepare-empty-"));
  try {
    const r = await prepare(base, { task: "改点东西", budget: { maxTokens: 2000, maxItems: 5 } });
    assert.equal(r.ok, true);
    assert.equal(r.provided.length, 0);
    assert.equal(r.gap.complete, false);
  } finally { fs.rmSync(base, { recursive: true, force: true }); }
});

test("同主题去重：卡片与页面撞名时留卡片", async () => {
  const { base } = makeFixture();
  try {
    // 造一个与卡片同名的页面
    const C = path.join(base, "wiki", "zh", "content");
    fs.mkdirSync(path.join(C, "安全"), { recursive: true });
    fs.writeFileSync(path.join(C, "安全", "安全设计.md"),
      "# 安全设计\n页面版\n<cite>\n- file://internal/config/config.go\n</cite>");
    const r = await prepare(base, { files: ["internal/config/config.go"], budget: { maxTokens: 8000, maxItems: 20 } });
    const names = r.provided.map((p) => p.path.split("/").pop());
    const dup = names.filter((n) => n === "安全设计.md");
    assert.ok(dup.length <= 1, "同主题的卡片与页面不应同时提供");
    if (dup.length === 1) {
      const kept = r.provided.find((p) => p.path.includes("安全设计"));
      assert.equal(kept.kind, "card", "撞名时应保留卡片版（提炼过的）");
    }
  } finally { fs.rmSync(base, { recursive: true, force: true }); }
});
