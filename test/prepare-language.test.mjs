// test/prepare-language.test.mjs —— 语言缺失与 HIGH 常驻的回归测试
//
// 这两个都是真实任务验收时暴露的问题，不是假想的边界：
//   1. language:"en" 但项目只有 zh 知识时，早期版本报成 index_unavailable，
//      会让 agent 以为「索引坏了」，实际只是该语言没建。
//   2. 按模块提问（只有 task 没有 files）时，早期版本拿不到横切主题的
//      HIGH 卡（安全设计/错误处理），因为它们靠 scope:"**" 命中，
//      而 scope 通道当时依赖 files 非空。
import { test } from "node:test";
import assert from "node:assert/strict";
import fs from "node:fs";
import os from "node:os";
import path from "node:path";
import { prepare } from "../lib/prepare/index.mjs";

function makeFixture() {
  const base = fs.mkdtempSync(path.join(os.tmpdir(), "prep-lang-"));
  const K = path.join(base, "wiki", "knowledge", "zh", "配置系统");
  const KH = path.join(base, "wiki", "knowledge", "zh", "横切主题");
  const M = path.join(base, "wiki", "memory");
  const S = path.join(base, "internal", "config");
  for (const d of [K, KH, M, S]) fs.mkdirSync(d, { recursive: true });
  fs.writeFileSync(path.join(S, "config.go"), "package config");
  // 记忆文件是语言无关的：任何 language 下都会加载到它
  fs.writeFileSync(path.join(M, "PROJECT.md"), "## 约定\n- 这是约定");

  fs.writeFileSync(path.join(K, "概述.md"),
    "---\nname: 配置系统概述\ncategory: 模块概述\nscope:\n  - 'internal/config/**'\nsource_files:\n  - internal/config/config.go\n---\n# 概述\n" + "内容".repeat(80));
  fs.writeFileSync(path.join(K, "架构设计.md"),
    "---\nname: 配置系统架构\ncategory: 模块架构\nscope:\n  - 'internal/config/**'\nsource_files:\n  - internal/config/config.go\n---\n# 架构\n" + "内容".repeat(80));
  // HIGH 卡，scope 全域，source_files 不指向 config.go
  fs.writeFileSync(path.join(KH, "安全设计.md"),
    "---\nname: 安全设计\ncategory: 安全\nscope:\n  - '**'\nsource_files:\n  - internal/config/config.go\n---\n# 安全\n" + "内容".repeat(60));
  fs.writeFileSync(path.join(KH, "错误处理与日志.md"),
    "---\nname: 错误处理与日志\ncategory: 错误处理\nscope:\n  - '**'\nsource_files:\n  - internal/config/config.go\n---\n# 错误\n" + "内容".repeat(50));

  return { base };
}

test("指定语言不存在 → reason=language_unavailable，且提示回退到 zh", async () => {
  const { base } = makeFixture();
  try {
    const r = await prepare(base, { task: "改配置", language: "en" });
    assert.equal(r.status, "language_unavailable");
    assert.equal(r.gap.reason, "language_unavailable");
    // 关键：不能报成 index_unavailable（那会让人以为索引坏了）
    assert.notEqual(r.gap.reason, "index_unavailable");
    assert.notEqual(r.gap.reason, "not_found");
    // hint 必须指出 zh 下有可用知识
    assert.ok(/zh/.test(r.gap.hint), "hint 应提示回退到 zh，实际：" + r.gap.hint);
  } finally { fs.rmSync(base, { recursive: true, force: true }); }
});

test("记忆文件不构成「该语言有知识」——只有 memory 时仍判语言缺失", async () => {
  const base = fs.mkdtempSync(path.join(os.tmpdir(), "prep-memonly-"));
  try {
    const M = path.join(base, "wiki", "memory");
    fs.mkdirSync(M, { recursive: true });
    fs.writeFileSync(path.join(M, "PROJECT.md"), "## 约定\n- x");
    const r = await prepare(base, { task: "改点东西", language: "en" });
    // memory/PROJECT.md 是语言无关的，en 下也会加载到它；
    // 但没有卡片和页面 = 该语言确实没建知识库
    assert.equal(r.gap.reason, "language_unavailable",
      "只有记忆文件时应判语言缺失，实际 reason=" + r.gap.reason);
  } finally { fs.rmSync(base, { recursive: true, force: true }); }
});

test("按模块提问（无 files）时也能拿到 HIGH 横切约定", async () => {
  const { base } = makeFixture();
  try {
    const r = await prepare(base, { task: "配置系统", budget: { maxTokens: 4000, maxItems: 10 } });
    const highs = r.provided.filter((p) => p.tier === "HIGH");
    assert.ok(highs.length >= 1,
      "按模块提问时必须能拿到 HIGH 横切约定（安全/错误处理），实际 HIGH 数=" + highs.length);
    // 模块内的卡片也应在
    assert.ok(r.provided.some((p) => p.path.includes("概述")), "模块内卡片应被提供");
  } finally { fs.rmSync(base, { recursive: true, force: true }); }
});

test("语言可用时正常供给（不误判为缺失）", async () => {
  const { base } = makeFixture();
  try {
    const r = await prepare(base, { files: ["internal/config/config.go"], language: "zh" });
    assert.notEqual(r.gap.reason, "language_unavailable");
    assert.ok(r.provided.length > 0, "zh 有知识时应正常供给");
  } finally { fs.rmSync(base, { recursive: true, force: true }); }
});
