// test/prepare-budget-shape.test.mjs —— 预算参数的两种形状都要生效
//
// 这是一个真实踩过的坑：
// 内部 prepare() 的签名是 budget: {maxTokens, maxItems, maxItemTokens}（嵌套对象），
// 而 MCP 工具 schema 暴露的是顶层 maxTokens / maxItems / maxItemTokens。
//
// 两者形状不一致，调用方（尤其照着内部 API 写的）很容易传成
// {budget: {maxTokens: 600}}，早期实现会**静默忽略**它、直接用默认 2000。
// 不报错、不警告——用户以为预算生效了，其实没有。
//
// 实测：传 budget 对象时返回 4 篇 / 1882 tokens（预算 2000），
//       而预期是 1 篇 / 454 tokens（预算 600）。
import { test } from "node:test";
import assert from "node:assert/strict";
import fs from "node:fs";
import os from "node:os";
import path from "node:path";
import { handlePrepare } from "../lib/tools/prepare.mjs";
import { refresh } from "../pipeline.js";

const ok = (t) => ({ text: t });
const fail = (t) => ({ text: t, isError: true });

// 造三张卡，每张约 400 token，总供给会超 600
function makeFixture() {
  const base = fs.mkdtempSync(path.join(os.tmpdir(), "bshape-"));
  const S = path.join(base, "internal", "mod");
  const K = path.join(base, "wiki", "knowledge", "zh", "模块");
  fs.mkdirSync(S, { recursive: true });
  fs.mkdirSync(K, { recursive: true });
  fs.writeFileSync(path.join(S, "a.go"), "package mod");
  const mk = (name, cat) => [
    "---", "name: " + name, "category: " + cat,
    "scope:", "  - 'internal/mod/**'",
    "source_files:", "  - internal/mod/a.go",
    "---", "# " + name, ("这是" + name + "的正文内容，用于撑起 token 数。").repeat(40),
  ].join("\n");
  fs.writeFileSync(path.join(K, "概述.md"), mk("模块概述", "模块概述"));
  fs.writeFileSync(path.join(K, "架构设计.md"), mk("架构设计", "模块架构"));
  fs.writeFileSync(path.join(K, "技术栈.md"), mk("技术栈", "技术栈"));
  return base;
}

async function callPrepare(base, extra) {
  const r = await handlePrepare({ targetPath: base, files: ["internal/mod/a.go"], ...extra }, { ok, fail });
  assert.ok(!r.isError, "不应报错：" + r.text);
  return JSON.parse(r.text);
}

test("顶层 maxTokens 生效", async () => {
  const base = makeFixture();
  try {
    await refresh(base, { force: true });
    const d = await callPrepare(base, { maxTokens: 600 });
    assert.equal(d.budget.maxTokens, 600, "预算必须被采纳");
    const used = (d.provided || []).reduce((s, x) => s + x.tokens, 0);
    assert.ok(used <= 600, "实际供给 " + used + "t 超过了 600 预算");
  } finally { fs.rmSync(base, { recursive: true, force: true }); }
});

test("嵌套 budget.maxTokens 也生效（不能静默忽略）", async () => {
  const base = makeFixture();
  try {
    await refresh(base, { force: true });
    const d = await callPrepare(base, { budget: { maxTokens: 600 } });
    assert.equal(d.budget.maxTokens, 600,
      "嵌套形状必须被采纳——早期实现会静默忽略，直接用默认 2000");
    const used = (d.provided || []).reduce((s, x) => s + x.tokens, 0);
    assert.ok(used <= 600, "实际供给 " + used + "t 超过了 600 预算");
  } finally { fs.rmSync(base, { recursive: true, force: true }); }
});

test("两种形状结果一致", async () => {
  const base = makeFixture();
  try {
    await refresh(base, { force: true });
    const a = await callPrepare(base, { maxTokens: 600 });
    const b = await callPrepare(base, { budget: { maxTokens: 600 } });
    assert.deepEqual(a.provided.map((p) => p.path), b.provided.map((p) => p.path),
      "两种传参形状应得到相同的供给集合");
    assert.equal(a.budget.maxTokens, b.budget.maxTokens);
  } finally { fs.rmSync(base, { recursive: true, force: true }); }
});

test("都不传时用默认 2000", async () => {
  const base = makeFixture();
  try {
    await refresh(base, { force: true });
    const d = await callPrepare(base, {});
    assert.equal(d.budget.maxTokens, 2000);
    assert.equal(d.budget.maxItems, 5);
  } finally { fs.rmSync(base, { recursive: true, force: true }); }
});

test("顶层优先于嵌套（同时传时以顶层为准）", async () => {
  const base = makeFixture();
  try {
    await refresh(base, { force: true });
    const d = await callPrepare(base, { maxTokens: 600, budget: { maxTokens: 8000 } });
    assert.equal(d.budget.maxTokens, 600, "schema 声明的顶层形状优先");
  } finally { fs.rmSync(base, { recursive: true, force: true }); }
});
