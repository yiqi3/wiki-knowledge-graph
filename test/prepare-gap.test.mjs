// test/prepare-gap.test.mjs —— gap 状态判定与文案（lib/prepare/gap.mjs）
//
// 最重要的两条：
//   T-G1 红线：mappingMissing 非空时 reason 绝不能是 not_found（design §6.2）。
//     写歪了 agent 会把「系统没建映射」误读成「项目没有这方面知识」。
//   T-G7 文案：mapping_missing 的 hint 必须含「不代表」，not_found 必须含「未找到」且不含「不代表」。
//     这两条是防文案写歪的唯一手段。
import { test } from "node:test";
import assert from "node:assert/strict";
import { buildGap, ITEM_PRIORITY, BUDGET_REASONS } from "../lib/prepare/gap.mjs";

const BUDGET = { maxTokens: 2000, maxItems: 5, maxItemTokens: 1200 };

function modIndex(entries) {
  return { ok: true, modules: new Map(entries.map(([k, v]) => [k, { title: k, scope: v.scope || [], implicit: false }])) };
}

const UNIT_A = { path: "knowledge/zh/配置系统/概述.md", tokens: 489, tier: "NORMAL", moduleName: "配置系统", sourceFiles: ["internal/config/config.go"] };
const UNIT_B = { path: "knowledge/zh/配置系统/架构设计.md", tokens: 347, tier: "NORMAL", moduleName: "配置系统", sourceFiles: [] };

test("T-G1 红线：mappingMissing 非空 + 无供给 → reason 必须是 mapping_missing", () => {
  const g = buildGap({ provided: [], mappingMissing: ["internal/api/jobs.go"], budget: BUDGET });
  assert.equal(g.reason, "mapping_missing");
  assert.notEqual(g.reason, "not_found");
});

test("T-G2 mapping_missing 与 budget_exhausted 并存 → mapping_missing 优先（任务书优先级）", () => {
  const g = buildGap({
    provided: [UNIT_A],
    omitted: [{ ...UNIT_B, reason: "max_tokens" }],
    mappingMissing: ["internal/api/jobs.go"],
    budget: BUDGET,
  });
  assert.equal(g.reason, "mapping_missing");
});

test("T-G3 stale 与 budget_exhausted 并存 → reason 为 stale_or_unverified", () => {
  const g = buildGap({
    provided: [UNIT_A],
    omitted: [{ ...UNIT_B, reason: "max_tokens" }],
    staleUnits: [{ ...UNIT_A }],
    budget: BUDGET,
  });
  assert.equal(g.reason, "stale_or_unverified");
});

test("T-G4 无任何状态 → complete true、status complete、hint 为空", () => {
  const g = buildGap({ provided: [UNIT_A], budget: BUDGET });
  assert.equal(g.complete, true);
  assert.equal(g.status, "complete");
  assert.equal(g.reason, "");
  assert.equal(g.hint, "");
  assert.deepEqual(g.items, []);
});

test("T-G5 index_unavailable + 有 L1 供给 → status partial，不是 blocked", () => {
  const g = buildGap({
    provided: [UNIT_A],
    indexError: { code: "index_unavailable", subcode: "module_index_missing" },
    budget: BUDGET,
  });
  assert.equal(g.reason, "index_unavailable");
  assert.equal(g.status, "partial", "索引不可用只降级，不阻断");
  assert.ok(g.hint.includes("索引不可用"));
  assert.ok(g.hint.includes("kb_index"), "hint 必须给出修复指引");
});

test("T-G6 E4：全空 → not_found + notCoveredDomains 非空（来自模块表）", () => {
  const idx = modIndex([["配置系统", { scope: ["internal/config/"] }], ["文件管理", { scope: ["internal/files/"] }]]);
  const g = buildGap({ provided: [], notFound: true, moduleIndex: idx, budget: BUDGET });
  assert.equal(g.reason, "not_found");
  assert.deepEqual(g.notCoveredDomains, ["文件管理", "配置系统"]);
  assert.equal(g.status, "blocked");
});

test("T-G7 文案：mapping_missing 含「不代表」，not_found 含「未找到」且不含「不代表」", () => {
  // hint 里带 markdown 加粗（**不代表**），断言前先剥掉标记，只验语义措辞
  const plain = (s) => s.replace(/\*\*/g, "");
  const miss = buildGap({ provided: [], mappingMissing: ["internal/api/jobs.go"], budget: BUDGET });
  assert.ok(plain(miss.hint).includes("不代表项目没有相关知识"), "mapping_missing 的 hint：" + miss.hint);
  assert.ok(miss.hint.includes("读源码取证"));
  assert.ok(!miss.hint.includes("未找到与任务相关的知识产物"), "不能说成 not_found");

  const nf = buildGap({ provided: [], notFound: true, budget: BUDGET });
  assert.ok(nf.hint.includes("未找到"), "not_found 的 hint：" + nf.hint);
  assert.ok(!plain(nf.hint).includes("不代表"), "not_found 绝不能含「不代表」");
});

test("T-G8 budget_exhausted：omitted 的四种预算 reason 都计入，superseded 不计入", () => {
  const g = buildGap({
    provided: [UNIT_A],
    omitted: [
      { ...UNIT_B, reason: "max_tokens" },
      { path: "x1.md", tokens: 10, tier: "LOW", reason: "max_items" },
      { path: "x2.md", tokens: 10, tier: "LOW", reason: "item_too_large" },
      { path: "x3.md", tokens: 10, tier: "LOW", reason: "higher_tier_incomplete" },
      { path: "dup.md", tokens: 984, tier: "NORMAL", reason: "superseded" },
    ],
    budget: BUDGET,
  });
  assert.equal(g.reason, "budget_exhausted");
  // 去重淘汰的条目现在**进** items（可追溯），但标成独立 reason 而不是 budget_exhausted——
  // 它没被预算卡住，是「同主题已给了另一份」。混成 budget_exhausted 会误导调用方去提预算。
  const dup = g.items.find((i) => i.path === "dup.md");
  assert.ok(dup, "被去重淘汰的条目必须可追溯（P1-DESIGN §4.2 D3）");
  assert.equal(dup.reason, "superseded_by_topic_duplicate");
  const budgeted = g.items.filter((i) => i.reason === "budget_exhausted");
  assert.equal(budgeted.length, 4, "其余 4 条仍是 budget_exhausted");
  assert.ok(!budgeted.some((i) => i.path === "dup.md"), "去重条目不能混进预算条目");
});

test("T-G9 reason 优先级：index_unavailable > stale_or_unverified > budget_exhausted", () => {
  const base = { provided: [UNIT_A], omitted: [{ ...UNIT_B, reason: "max_tokens" }], budget: BUDGET };
  const stale = buildGap({ ...base, staleUnits: [UNIT_A] });
  assert.equal(stale.reason, "stale_or_unverified");
  const idx = buildGap({ ...base, staleUnits: [UNIT_A], indexError: { code: "index_unavailable" } });
  assert.equal(idx.reason, "index_unavailable", "索引不可用高于过期");
  // 只断言相对顺序，不断言完整列表——新增良性状态（如 superseded）不该让这条测试失败。
  // 真正要守的是「索引不可用 > 过期 > 预算」这个次序。
  const idxOf = (r) => ITEM_PRIORITY.indexOf(r);
  assert.ok(idxOf("index_unavailable") < idxOf("stale_or_unverified"));
  assert.ok(idxOf("stale_or_unverified") < idxOf("budget_exhausted"));
  assert.ok(idxOf("budget_exhausted") < idxOf("superseded_by_topic_duplicate"),
    "去重淘汰应排最后：它是最良性的未提供原因");
});

test("T-G10 同一单元同时预算跳过 + 过期 → 取优先级更高的 stale", () => {
  const g = buildGap({
    provided: [],
    omitted: [{ ...UNIT_A, reason: "max_tokens" }],
    staleUnits: [UNIT_A],
    budget: BUDGET,
  });
  const item = g.items.find((i) => i.path === UNIT_A.path);
  assert.ok(item);
  assert.equal(item.reason, "stale_or_unverified", "同一单元只留一条，取最高危");
});

test("T-G11 mapping_missing 的补卡建议字段完整", () => {
  const idx = modIndex([["配置系统", { scope: ["internal/config/"] }]]);
  const units = [
    { path: "knowledge/zh/配置系统/概述.md", kind: "card", moduleName: "配置系统" },
    { path: "knowledge/zh/配置系统/架构设计.md", kind: "card", moduleName: "配置系统" },
  ];
  const g = buildGap({ provided: [], mappingMissing: ["internal/config/config.go"], moduleIndex: idx, units, budget: BUDGET });
  assert.equal(g.missingSources.length, 1);
  const m = g.missingSources[0];
  assert.equal(m.path, "internal/config/config.go");
  assert.equal(m.dir, "internal/config");
  assert.equal(m.suggestedModule, "配置系统", "由 scope 反推模块名");
  assert.ok(m.reason.includes("补卡") || m.reason.includes("漏掉"));
  assert.equal(m.relatedCards.length, 2, "同模块已有卡片最多 3 个");
  assert.ok(m.relatedCards.every((p) => p.startsWith("knowledge/zh/配置系统/")));
});

test("T-G12 补卡建议：推断不出模块时 suggestedModule 为空串，不猜", () => {
  const idx = modIndex([["配置系统", { scope: ["internal/config/"] }]]);
  const g = buildGap({ provided: [], mappingMissing: ["scripts/build.sh"], moduleIndex: idx, budget: BUDGET });
  assert.equal(g.missingSources[0].suggestedModule, "");
  assert.equal(g.missingSources[0].dir, "scripts");
});

test("T-G13 补卡建议 relatedCards 最多 3 个", () => {
  const idx = modIndex([["配置系统", { scope: ["internal/config/"] }]]);
  const units = Array.from({ length: 6 }, (_, i) => ({ path: `knowledge/zh/配置系统/c${i}.md`, kind: "card", moduleName: "配置系统" }));
  const g = buildGap({ provided: [], mappingMissing: ["internal/config/config.go"], moduleIndex: idx, units, budget: BUDGET });
  assert.equal(g.missingSources[0].relatedCards.length, 3);
});

test("T-G14 advisory：HIGH 层 omitted → complete false + hint 含具体路径 + 不阻断", () => {
  const highSkipped = { path: "knowledge/zh/横切主题/安全设计.md", tokens: 592, tier: "HIGH", reason: "max_tokens" };
  const g = buildGap({ provided: [UNIT_A], omitted: [highSkipped], budget: BUDGET });
  assert.equal(g.complete, false);
  assert.equal(g.advisory.highTierIncomplete, true);
  assert.deepEqual(g.advisory.highTierMissing, ["knowledge/zh/横切主题/安全设计.md"]);
  assert.ok(g.hint.includes("HIGH 层缺 1 篇"), "hint：" + g.hint);
  assert.ok(g.hint.includes("knowledge/zh/横切主题/安全设计.md"), "hint 必须写出具体路径");
  assert.ok(g.hint.includes("仅警示") || g.hint.includes("【警示】"));
  assert.equal(g.status, "partial", "advisory 不阻断");
});

test("T-G15 HIGH 层 complete（无 HIGH 被跳过）→ advisory 为 false", () => {
  const g = buildGap({ provided: [UNIT_A], omitted: [{ ...UNIT_B, reason: "higher_tier_incomplete" }], budget: BUDGET });
  assert.equal(g.advisory.highTierIncomplete, false);
});

test("T-G16 status 三态：provided 空 → blocked", () => {
  const g = buildGap({ provided: [], mappingMissing: ["a.go"], budget: BUDGET });
  assert.equal(g.status, "blocked");
});

test("T-G17 staleUnits 无 indexError → reason stale_or_unverified，hint 含路径", () => {
  const g = buildGap({ provided: [UNIT_A], staleUnits: [UNIT_A], budget: BUDGET });
  assert.equal(g.reason, "stale_or_unverified");
  assert.equal(g.items[0].reason, "stale_or_unverified");
  assert.ok(g.hint.includes(UNIT_A.path));
  assert.ok(g.hint.includes("kb_check_changes"), "hint 必须指向全库检测工具");
});

test("T-G18 不改变 provided：buildGap 只读，返回对象与入参无共享突变", () => {
  const provided = [UNIT_A];
  const before = JSON.stringify(provided);
  buildGap({ provided, omitted: [{ ...UNIT_B, reason: "max_tokens" }], staleUnits: [UNIT_A], budget: BUDGET });
  assert.equal(JSON.stringify(provided), before);
});

test("T-G19 空输入不抛错，返回完整结构", () => {
  const g = buildGap();
  assert.equal(g.complete, false);
  assert.equal(g.reason, "not_found");
  assert.equal(g.status, "blocked");
  assert.deepEqual(g.items, []);
  assert.deepEqual(g.missingSources, []);
  assert.deepEqual(g.notCoveredDomains, []);
  assert.equal(typeof g.hint, "string");
});

test("T-G20 BUDGET_REASONS 闭集固定四种，不含 superseded", () => {
  assert.deepEqual([...BUDGET_REASONS].sort(), ["higher_tier_incomplete", "item_too_large", "max_items", "max_tokens"]);
  assert.ok(!BUDGET_REASONS.has("superseded"));
});
