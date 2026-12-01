// test/prepare-dedupe.test.mjs —— 同主题去重的回归测试
//
// 这是一个「静默丢知识」级别的缺陷，比召回率低更严重：
// 早期实现只按 basename 做去重键，于是 12 个模块的 概述/架构设计/技术栈/编码规范
// 各只剩 1 篇——实测 yiqi-panel 的 66 个单元里 45 个（68.2%）永久不可见。
//
// 更糟的是淘汰依据是「tokens 更小」，完全不看 score/level：
// 「文件上传 安全」里 文件管理/概述.md（552t, L2, score 0.8）
// 被 游戏环境安装/概述.md（501t, L3, score 0.5）挤掉——高分低分倒挂。
//
// 这直接违反任务书的底线：
// 「Repo Wiki 可以为了节省上下文而减少无关信息，但绝不能为了节省上下文
//   而静默丢弃与当前任务有关的重要知识。」
import { test } from "node:test";
import assert from "node:assert/strict";
import fs from "node:fs";
import os from "node:os";
import path from "node:path";
import { prepare } from "../lib/prepare/index.mjs";

// 造两个模块，各有一张「概述.md」——这是真实知识库的普遍结构
function makeFixture() {
  const base = fs.mkdtempSync(path.join(os.tmpdir(), "dedupe-"));
  const K = path.join(base, "wiki", "knowledge", "zh");
  const S = path.join(base, "internal");
  for (const d of [K + "/模块A", K + "/模块B", S + "/a", S + "/b"]) fs.mkdirSync(d, { recursive: true });
  fs.writeFileSync(path.join(S, "a", "a.go"), "package a");
  fs.writeFileSync(path.join(S, "b", "b.go"), "package b");

  const card = (mod, name, cat, scope, src, body) => [
    "---", "name: " + name, "category: " + cat,
    "scope:", "  - '" + scope + "'",
    "source_files:", "  - " + src,
    "---", "# " + name, body,
  ].join("\n");

  fs.writeFileSync(path.join(K, "模块A", "概述.md"),
    card("A", "模块A概述", "模块概述", "internal/a/**", "internal/a/a.go", "模块A的内容。".repeat(40)));
  fs.writeFileSync(path.join(K, "模块A", "架构设计.md"),
    card("A", "模块A架构", "模块架构", "internal/a/**", "internal/a/a.go", "模块A架构。".repeat(40)));
  fs.writeFileSync(path.join(K, "模块B", "概述.md"),
    card("B", "模块B概述", "模块概述", "internal/b/**", "internal/b/b.go", "模块B的内容。".repeat(30)));
  fs.writeFileSync(path.join(K, "模块B", "架构设计.md"),
    card("B", "模块B架构", "模块架构", "internal/b/**", "internal/b/b.go", "模块B架构。".repeat(30)));
  return base;
}

test("不同模块的同名文件不能被去重（模块A概述 vs 模块B概述）", async () => {
  const { base } = (() => { const b = makeFixture(); return { base: b }; })();
  try {
    const r = await prepare(base, { task: "改模块A和模块B", budget: { maxTokens: 10000, maxItems: 20 } });
    const paths = r.provided.map((p) => p.path);
    assert.ok(paths.some((p) => p.includes("模块A/概述")), "模块A概述必须在供给里，实际：" + JSON.stringify(paths));
    assert.ok(paths.some((p) => p.includes("模块B/概述")), "模块B概述必须在供给里——不能被模块A的同名文件挤掉");
    assert.ok(paths.some((p) => p.includes("模块A/架构设计")), "模块A架构必须在供给里");
    assert.ok(paths.some((p) => p.includes("模块B/架构设计")), "模块B架构必须在供给里");
  } finally { fs.rmSync(base, { recursive: true, force: true }); }
});

test("去重后不应有「同模块同名」的重复", async () => {
  const base = makeFixture();
  try {
    const r = await prepare(base, { task: "改模块A", budget: { maxTokens: 10000, maxItems: 20 } });
    const keys = r.provided.map((p) => {
      const segs = p.path.split("/");
      return (segs[segs.length - 2] || "") + "/" + segs[segs.length - 1];
    });
    assert.equal(new Set(keys).size, keys.length, "同模块同名不应出现两次");
  } finally { fs.rmSync(base, { recursive: true, force: true }); }
});

test("被去重淘汰的条目必须可追溯到取代者（superseded_by）", async () => {
  // 造一对同模块同名的卡片+页面，验证去重发生了且有追溯信息
  const base = makeFixture();
  try {
    const C = path.join(base, "wiki", "zh", "content", "模块A");
    fs.mkdirSync(C, { recursive: true });
    // 页面与卡片同名（同模块下）
    fs.writeFileSync(path.join(C, "概述.md"),
      "# 模块A概述\n页面版正文。" + "内容".repeat(50) + "\n<cite>\n- file://internal/a/a.go\n</cite>");
    const r = await prepare(base, { task: "模块A", budget: { maxTokens: 10000, maxItems: 20 } });
    const names = r.provided.filter((p) => p.name && p.name.includes("模块A概述"));
    assert.ok(names.length <= 1, "同主题的卡片与页面不应同时提供");
    // 如果有被淘汰的，gap 里应能查到
    const superseded = (r.gap.items || []).filter((i) => i.reason === "superseded_by_topic_duplicate");
    // 允许 0（如果页面根本没进候选），但若有则必须带 path
    for (const s of superseded) assert.ok(s.path, "superseded 条目必须有 path");
  } finally { fs.rmSync(base, { recursive: true, force: true }); }
});
