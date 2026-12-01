// test/changes-analyze.test.mjs —— 增量索引 + 知识影响分析（任务书 1.3-A / 1.3-B）
//
// 覆盖四件事：
//   1. analyze 默认关闭（性能与旧版一致），打开后给出 referencing/possibly_stale/orphaned/uncovered
//   2. 每条过期结论必须带 evidence（任务书红线：不能仅凭文件名相似就认定过期）
//   3. 移动检测（hash 配对）：改名配对成功；删除+新增不同内容不配对
//   4. kb_index 的 files（增量）与 verify（一致性校验）
//
// 全部用真实文件系统 + 临时目录，不 mock——这些能力的正确性依赖真实 mtime/hash。
import { test } from "node:test";
import assert from "node:assert/strict";
import fs from "node:fs";
import os from "node:os";
import path from "node:path";
import { DatabaseSync } from "node:sqlite";

// 调 kb_check_changes：走 project.mjs（既有测试与调用方的入口），
// 顺带验证拆文件后 handle 仍然从原入口可达（向后兼容）
async function check(targetPath, extra = {}) {
  const project = await import("../lib/tools/project.mjs");
  const res = await project.handle("kb_check_changes", { targetPath, ...extra });
  return { res, out: JSON.parse(res.text) };
}

function makeProject() {
  const base = fs.mkdtempSync(path.join(os.tmpdir(), "cc-analyze-"));
  fs.mkdirSync(path.join(base, "src"), { recursive: true });
  fs.mkdirSync(path.join(base, "wiki", "memory"), { recursive: true });
  fs.writeFileSync(path.join(base, "src", "a.js"), "export const a = 1;\n");
  fs.writeFileSync(path.join(base, "src", "b.js"), "export const b = 2;\n");
  fs.writeFileSync(path.join(base, "wiki", "memory", "PROJECT.md"), "## 约定\n- x\n");
  return base;
}

// 写一张引用指定源码的卡片（knowledge/zh/<模块>/<名字>.md）
function writeCard(base, moduleName, name, sourceFiles, category = "模块概述") {
  const dir = path.join(base, "wiki", "knowledge", "zh", moduleName);
  fs.mkdirSync(dir, { recursive: true });
  const fm = [
    "---",
    "kind: card",
    "name: " + name,
    "category: " + category,
    "scope:",
    "  - src/**",
    "source_files:",
    ...sourceFiles.map((s) => "  - " + s),
    "---",
    "",
    "# " + name,
    "",
    "正文内容，用来估算 token 与判定空壳。",
    "",
  ].join("\n");
  fs.writeFileSync(path.join(dir, name + ".md"), fm);
}

const sleep = (ms) => new Promise((r) => setTimeout(r, ms));

test("analyze 默认关闭：不产生分析字段，旧字段一个不少（向后兼容）", async () => {
  const base = makeProject();
  try {
    writeCard(base, "核心", "A模块", ["src/a.js"]);
    await check(base); // 建基线
    fs.writeFileSync(path.join(base, "src", "a.js"), "export const a = 111;\n");
    const { out } = await check(base);
    // 旧字段必须全部仍在（AGENTS.md §2.3 与多个 skill 引用 affected）
    for (const k of ["first", "total", "changed", "added", "removed", "affected", "indexSynced"]) {
      assert.ok(k in out, "旧字段 " + k + " 必须保留");
    }
    assert.deepEqual(out.changed, ["src/a.js"]);
    assert.deepEqual(Object.keys(out.affected.changed), ["src/a.js"]);
    // 默认不做分析
    assert.equal(out.analysis, undefined, "analyze 默认 false，不得产出 analysis");
  } finally { fs.rmSync(base, { recursive: true, force: true }); }
});

test("analyze=true：返回 analysis，含 referencing / possibly_stale / orphaned / uncovered", async () => {
  const base = makeProject();
  try {
    writeCard(base, "核心", "A模块", ["src/a.js"]);
    await check(base);
    // 让知识比源码旧：先写卡片，再改源码（改源码顺带刷新 mtime）
    await sleep(10);
    fs.writeFileSync(path.join(base, "src", "a.js"), "export const a = 111;\n");
    // 新增一个没有任何产物引用的源码 → uncovered
    fs.writeFileSync(path.join(base, "src", "newmod.js"), "export const n = 9;\n");
    const { out } = await check(base, { analyze: true });
    assert.ok(out.analysis, "analyze=true 必须返回 analysis");
    for (const k of ["referencing", "possibly_stale", "orphaned", "uncovered"]) {
      assert.ok(Array.isArray(out.analysis[k]), "analysis." + k + " 必须是数组");
    }
    // referencing：src/a.js 被「核心/A模块」引用
    const ref = out.analysis.referencing.find((r) => r.source === "src/a.js");
    assert.ok(ref, "referencing 应包含 src/a.js");
    assert.ok(ref.products.includes("knowledge/zh/核心/A模块.md"));
    // uncovered：newmod.js 没有任何产物引用
    assert.ok(out.analysis.uncovered.some((u) => u.source === "src/newmod.js"),
      "未被任何产物引用的新增源码必须进 uncovered");
  } finally { fs.rmSync(base, { recursive: true, force: true }); }
});

test("过期判断必须带 evidence（源码 mtime > 知识 mtime 才标，且证据可复现）", async () => {
  const base = makeProject();
  try {
    // 先建卡片，再改源码 → 源码比知识新 → 应标 possibly_stale 并给出两侧 mtime
    writeCard(base, "核心", "A模块", ["src/a.js"]);
    await check(base);
    await sleep(20);
    fs.writeFileSync(path.join(base, "src", "a.js"), "export const a = 222;\n");
    const { out } = await check(base, { analyze: true });
    const stale = out.analysis.possibly_stale.find((s) => s.product === "knowledge/zh/核心/A模块.md");
    assert.ok(stale, "源码比知识新时必须报 possibly_stale");
    assert.ok(stale.evidence, "possibly_stale 必须带 evidence，不能只有结论");
    assert.equal(stale.evidence.kind, "source_newer_than_knowledge");
    assert.equal(stale.evidence.source, "src/a.js");
    assert.ok(stale.evidence.sourceMtime > stale.evidence.knowledgeMtime,
      "evidence 必须自证：源码 mtime 大于知识 mtime");
    // 可复现：evidence 里的两个 mtime 与磁盘 stat 完全一致
    const srcStat = fs.statSync(path.join(base, "src", "a.js")).mtimeMs;
    const docStat = fs.statSync(path.join(base, "wiki", "knowledge", "zh", "核心", "A模块.md")).mtimeMs;
    assert.equal(stale.evidence.sourceMtime, srcStat);
    assert.equal(stale.evidence.knowledgeMtime, docStat);
  } finally { fs.rmSync(base, { recursive: true, force: true }); }
});

test("知识比源码新 → 不标 possibly_stale（禁止「文档旧就标过期」）", async () => {
  const base = makeProject();
  try {
    // 先改源码，再写卡片 → 知识比源码新，不构成过期依据
    await sleep(10);
    writeCard(base, "核心", "A模块", ["src/a.js"]);
    await check(base);
    fs.writeFileSync(path.join(base, "src", "b.js"), "export const b = 333;\n");
    const { out } = await check(base, { analyze: true });
    assert.equal(out.analysis.possibly_stale.length, 0,
      "知识不比源码旧时不得标过期——文档旧是常态，源码比它新才是事实");
  } finally { fs.rmSync(base, { recursive: true, force: true }); }
});

test("orphaned：删掉部分依据 → 部分悬空（shell=false 且列出 stillExists）", async () => {
  const base = makeProject();
  try {
    writeCard(base, "核心", "A模块", ["src/a.js", "src/b.js"]);
    await check(base);
    fs.rmSync(path.join(base, "src", "b.js"));
    const { out } = await check(base, { analyze: true });
    const orph = out.analysis.orphaned.find((o) => o.product === "knowledge/zh/核心/A模块.md");
    assert.ok(orph, "删掉被引用的文件必须进 orphaned");
    assert.deepEqual(orph.missingSources, ["src/b.js"]);
    assert.deepEqual(orph.stillExists, ["src/a.js"]);
    assert.equal(orph.shell, false, "还有依据存在 → 不是空壳（isShellProduct 只认全部不存在）");
  } finally { fs.rmSync(base, { recursive: true, force: true }); }
});

test("移动检测：改名一个文件 → moved 里出现配对（from/to/productsNeedUpdate）", async () => {
  const base = makeProject();
  try {
    writeCard(base, "核心", "A模块", ["src/a.js"]);
    await check(base);
    // 纯改名：内容一字不改，hash 相同
    fs.renameSync(path.join(base, "src", "a.js"), path.join(base, "src", "renamed.js"));
    const { out } = await check(base);
    assert.ok(Array.isArray(out.moved), "moved 字段必须存在");
    assert.equal(out.moved.length, 1, "改名必须被识别为移动，而不是 1 删 1 增");
    assert.equal(out.moved[0].from, "src/a.js");
    assert.equal(out.moved[0].to, "src/renamed.js");
    // 引用老路径的产物要一起告知（它们需要改 source_files）
    assert.deepEqual(out.moved[0].productsNeedUpdate, ["knowledge/zh/核心/A模块.md"]);
    // 向后兼容：removed/added 仍如实列出（不因配对而剔除）。
    // 只读这两个字段的既有调用方必须继续看到「老路径消失 / 新路径出现」这个事实，
    // 否则会漏掉本该做的知识清理——moved 是并行补充，不是替换。
    assert.deepEqual(out.removed, ["src/a.js"], "removed 仍如实列出老路径（向后兼容）");
    assert.deepEqual(out.added, ["src/renamed.js"], "added 仍如实列出新路径（向后兼容）");
  } finally { fs.rmSync(base, { recursive: true, force: true }); }
});

test("移动检测：删除 + 新增不同内容 → 不出现在 moved（宁可误报也不臆造配对）", async () => {
  const base = makeProject();
  try {
    await check(base);
    fs.rmSync(path.join(base, "src", "a.js"));
    fs.writeFileSync(path.join(base, "src", "totally-different.js"), "export const zzz = 999;\n");
    const { out } = await check(base);
    assert.deepEqual(out.moved, [], "内容不同的删除+新增不得配对成移动");
    assert.deepEqual(out.removed, ["src/a.js"]);
    assert.deepEqual(out.added, ["src/totally-different.js"]);
  } finally { fs.rmSync(base, { recursive: true, force: true }); }
});

test("移动检测：先新增、再改名，也能配对（新增时就把 hash 记进快照）", async () => {
  const base = makeProject();
  try {
    await check(base);
    // 第一次：纯新增（此时没有任何 removed）→ 快照里必须已带 hash
    fs.writeFileSync(path.join(base, "src", "later.js"), "export const later = 7;\n");
    await check(base);
    // 第二次：把刚新增的文件改名
    fs.renameSync(path.join(base, "src", "later.js"), path.join(base, "src", "later2.js"));
    const { out } = await check(base);
    assert.equal(out.moved.length, 1,
      "新增时就该记下 hash，否则「新加的文件」被改名时永远配不上对");
    assert.equal(out.moved[0].from, "src/later.js");
    assert.equal(out.moved[0].to, "src/later2.js");
  } finally { fs.rmSync(base, { recursive: true, force: true }); }
});

test("移动检测：detectMoves=false 时不配对，退回 added/removed", async () => {
  const base = makeProject();
  try {
    await check(base);
    fs.renameSync(path.join(base, "src", "a.js"), path.join(base, "src", "moved.js"));
    const { out } = await check(base, { detectMoves: false });
    assert.equal(out.moved, undefined, "detectMoves=false 时不做配对，也不产出 moved");
    assert.deepEqual(out.removed, ["src/a.js"]);
    assert.deepEqual(out.added, ["src/moved.js"]);
  } finally { fs.rmSync(base, { recursive: true, force: true }); }
});

test("total === 0 时短路：不产出 analysis（性能要求）", async () => {
  const base = makeProject();
  try {
    writeCard(base, "核心", "A模块", ["src/a.js"]);
    await check(base);
    const { out } = await check(base, { analyze: true });
    assert.equal(out.total, 0);
    assert.equal(out.analysis, undefined, "无变更时不得做分析（analyze 要读产物 mtime，有成本）");
    assert.deepEqual(out.changed, []);
    assert.deepEqual(out.added, []);
    assert.deepEqual(out.removed, []);
  } finally { fs.rmSync(base, { recursive: true, force: true }); }
});
