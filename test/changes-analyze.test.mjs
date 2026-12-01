// test/changes-analyze.test.mjs —— 知识影响分析（任务书 1.3-B）
//
// 覆盖三件事：
//   1. analyze 默认关闭（性能与旧版一致），打开后给出 referencing/possibly_stale/orphaned/uncovered
//   2. 每条过期结论必须带 evidence（任务书红线：不能仅凭文件名相似就认定过期）
//   3. total === 0 时短路，不做分析
//
// 移动检测与增量索引各在 test/changes-moves.test.mjs、test/index-incremental.test.mjs。
// 全部用真实文件系统 + 临时目录，不 mock——这些能力的正确性依赖真实 mtime/hash。
import { test } from "node:test";
import assert from "node:assert/strict";
import fs from "node:fs";
import path from "node:path";
import { check, makeProject, writeCard, sleep } from "./_fixtures.mjs";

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

test("uncovered 的判据与 kb_prepare 的 mappingMissing 同源（查不到才算未覆盖）", async () => {
  const base = makeProject();
  try {
    // 卡片只引用 a.js；b.js 虽同目录但确实没被引用 → 只有 b.js 算未覆盖
    writeCard(base, "核心", "A模块", ["src/a.js"]);
    await check(base);
    fs.writeFileSync(path.join(base, "src", "b.js"), "export const b = 444;\n");
    const { out } = await check(base, { analyze: true });
    const uncovered = out.analysis.uncovered.map((u) => u.source);
    assert.ok(uncovered.includes("src/b.js"), "未被引用的源码必须进 uncovered");
    assert.ok(!uncovered.includes("src/a.js"), "已被引用的源码不得进 uncovered");
    // 未覆盖只是「没建映射」，必须带依据说明，不能让人读成「项目没这方面知识」
    const item = out.analysis.uncovered.find((u) => u.source === "src/b.js");
    assert.ok(item.evidence && item.evidence.kind === "no_product_references_source");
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
