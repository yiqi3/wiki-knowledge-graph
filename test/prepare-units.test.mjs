// test/prepare-units.test.mjs —— 知识产物单元化的回归测试
//
// Unit 是预算的原子单位：要么整篇给、要么整篇不给。所以这三件事必须对：
// 多大（tokens）、多重要（tier）、属于谁（moduleName）。
// 特别是 tier：它是排序依据，但**不是**任务必读性（§7.2），
// 所以这里只测「映射正确」，不测「会不会阻断」——阻断逻辑在 gap 层。
import { test } from "node:test";
import assert from "node:assert/strict";
import fs from "node:fs";
import os from "node:os";
import path from "node:path";
import { loadUnits, tierOfCategory } from "../lib/prepare/units.mjs";

// 造一个最小知识库：1 张卡片 + 1 个页面 + 1 份记忆 + 1 个真实源码文件
function makeFixture() {
  const base = fs.mkdtempSync(path.join(os.tmpdir(), "units-"));
  const kdir = path.join(base, "wiki", "knowledge", "zh", "配置系统");
  const cdir = path.join(base, "wiki", "zh", "content", "架构设计");
  const mdir = path.join(base, "wiki", "memory");
  const sdir = path.join(base, "internal", "config");
  for (const d of [kdir, cdir, mdir, sdir]) fs.mkdirSync(d, { recursive: true });

  fs.writeFileSync(path.join(sdir, "config.go"), "package config");
  fs.writeFileSync(path.join(base, "internal", "config", "other.go"), "package config");

  // 卡片：安全类（HIGH）
  fs.writeFileSync(path.join(kdir, "安全设计.md"), [
    "---",
    "kind: security",
    "name: 配置安全设计",
    "category: 安全",
    "scope:",
    "  - 'internal/config/**'",
    "source_files:",
    "  - internal/config/config.go",
    "---",
    "",
    "# 配置安全设计",
    "",
    "这是安全相关的内容。",
  ].join("\n"));

  // 页面：有 cite 引用
  fs.writeFileSync(path.join(cdir, "整体架构.md"), [
    "# 整体架构",
    "",
    "页面正文。",
    "",
    "<cite>",
    "- file://internal/config/config.go",
    "</cite>",
  ].join("\n"));

  // 记忆
  fs.writeFileSync(path.join(mdir, "PROJECT.md"), [
    "## 项目约定",
    "- **结论**：这是约定。",
  ].join("\n"));

  return { base, kdir, cdir };
}

test("category → tier 映射：HIGH 三类", () => {
  assert.equal(tierOfCategory("安全"), "HIGH");
  assert.equal(tierOfCategory("外部集成"), "HIGH");
  assert.equal(tierOfCategory("错误处理"), "HIGH");
});

test("category → tier 映射：LOW 两类", () => {
  assert.equal(tierOfCategory("技术栈"), "LOW");
  assert.equal(tierOfCategory("编码规范"), "LOW");
});

test("category → tier 映射：其余落 NORMAL", () => {
  assert.equal(tierOfCategory("模块架构"), "NORMAL");
  assert.equal(tierOfCategory("模块概述"), "NORMAL");
  assert.equal(tierOfCategory("术语"), "NORMAL");
  assert.equal(tierOfCategory(""), "NORMAL");
  assert.equal(tierOfCategory(null), "NORMAL");
});

test("卡片正确解析 front matter（name/category/scope/source_files）", async () => {
  const { base } = makeFixture();
  try {
    const r = await loadUnits(base);
    assert.equal(r.ok, true);
    const card = r.units.find((u) => u.kind === "card");
    assert.ok(card, "应加载到卡片");
    assert.equal(card.name, "配置安全设计");
    assert.equal(card.category, "安全");
    assert.equal(card.tier, "HIGH");
    assert.deepEqual(card.scope, ["internal/config/**"]);
    assert.deepEqual(card.sourceFiles, ["internal/config/config.go"]);
    assert.equal(card.moduleName, "配置系统");
    assert.ok(card.tokens > 0, "tokens 应大于 0");
  } finally { fs.rmSync(base, { recursive: true, force: true }); }
});

test("页面 kind=page、tier=NORMAL、抽取 cite 引用", async () => {
  const { base } = makeFixture();
  try {
    const r = await loadUnits(base);
    const page = r.units.find((u) => u.kind === "page");
    assert.ok(page);
    assert.equal(page.tier, "NORMAL");
    assert.equal(page.name, "整体架构");
    assert.deepEqual(page.sourceFiles, ["internal/config/config.go"]);
  } finally { fs.rmSync(base, { recursive: true, force: true }); }
});

test("记忆 kind=memory、tier=HIGH", async () => {
  const { base } = makeFixture();
  try {
    const r = await loadUnits(base);
    const mem = r.units.find((u) => u.kind === "memory");
    assert.ok(mem);
    assert.equal(mem.tier, "HIGH");
  } finally { fs.rmSync(base, { recursive: true, force: true }); }
});

test("空壳判定：source_files 全部不存在的卡片 isShell=true", async () => {
  const { base, kdir } = makeFixture();
  try {
    fs.writeFileSync(path.join(kdir, "已失效.md"), [
      "---",
      "name: 已失效",
      "category: 模块概述",
      "source_files:",
      "  - internal/nonexistent/gone.go",
      "---",
      "正文",
    ].join("\n"));
    const r = await loadUnits(base);
    const shell = r.units.find((u) => u.name === "已失效");
    assert.equal(shell.isShell, true, "引用全部不存在的产物应判为空壳");
    // 有真实引用的不应判空壳
    const alive = r.units.find((u) => u.name === "配置安全设计");
    assert.equal(alive.isShell, false);
  } finally { fs.rmSync(base, { recursive: true, force: true }); }
});

test("没有 source_files 的产物不算空壳（页面本来就可能不引用源码）", async () => {
  const { base } = makeFixture();
  try {
    const r = await loadUnits(base);
    const mem = r.units.find((u) => u.kind === "memory");
    assert.equal(mem.isShell, false, "无引用不等于空壳");
  } finally { fs.rmSync(base, { recursive: true, force: true }); }
});

test("空知识库返回空 units 而不是报错", async () => {
  const base = fs.mkdtempSync(path.join(os.tmpdir(), "units-empty-"));
  try {
    const r = await loadUnits(base);
    assert.equal(r.ok, true);
    assert.deepEqual(r.units, []);
  } finally { fs.rmSync(base, { recursive: true, force: true }); }
});
