// test/prepare-budget.test.mjs —— 分层预算分配（lib/prepare/budget.mjs）
//
// 这组测试的核心是 T-B1/T-B2 两条「缺陷回归」：
// 全局贪心会让 LOW 的小文件挤掉 NORMAL 的核心文档（design §5.4 的实测记录），
// 分层 + 层间熔断必须让这种情况不可能发生。
// 如果实现退化成贪心，这两条必挂——它们是本次改造的唯一防线。
//
// 关于层内排序：实现严格按 design §5.4 的全序 (score 降序, tokens 升序, path 升序)。
// 设计文档 §6.4 的示例顺序 744→592→454 只有在 score 不等时才成立，
// 所以 fixture 给了贴近真实的分层 score（L1 直命中 1.0 > L2 scope 命中 0.9 > 0.85），
// 而不是让同分情况去「猜」顺序——同分时 tokens 升序是文档写死的规则。
import { test } from "node:test";
import assert from "node:assert/strict";
import { allocate, normalizeBudget, DEFAULT_BUDGET, TIER_ORDER } from "../lib/prepare/budget.mjs";

// lead 实测的 7 张卡（tier: HIGH×3 / NORMAL×2 / LOW×2），tokens 为真实值
function leadUnits() {
  return [
    { path: "knowledge/zh/横切主题/第三方登录接入.md", tier: "HIGH", tokens: 744, score: 1.0 },
    { path: "knowledge/zh/横切主题/安全设计.md", tier: "HIGH", tokens: 592, score: 0.9 },
    { path: "knowledge/zh/横切主题/错误处理与日志.md", tier: "HIGH", tokens: 454, score: 0.85 },
    { path: "knowledge/zh/配置系统/概述.md", tier: "NORMAL", tokens: 489, score: 0.8 },
    { path: "knowledge/zh/配置系统/架构设计.md", tier: "NORMAL", tokens: 347, score: 0.75 },
    { path: "knowledge/zh/配置系统/编码规范.md", tier: "LOW", tokens: 244, score: 0.6 },
    { path: "knowledge/zh/配置系统/技术栈.md", tier: "LOW", tokens: 183, score: 0.6 },
  ];
}

function pathsOf(list) {
  return list.map((u) => u.path);
}

test("T-B1 缺陷回归：budget 2000/5 → 3 篇 1790t，LOW 的小文件绝不挤进来", () => {
  const r = allocate(leadUnits(), { maxTokens: 2000, maxItems: 5, maxItemTokens: 1200 });
  assert.deepEqual(pathsOf(r.provided), [
    "knowledge/zh/横切主题/第三方登录接入.md",
    "knowledge/zh/横切主题/安全设计.md",
    "knowledge/zh/横切主题/错误处理与日志.md",
  ]);
  assert.equal(r.usedTokens, 1790);
  assert.ok(!pathsOf(r.provided).includes("knowledge/zh/配置系统/技术栈.md"), "LOW 的技术栈不能入选");
  assert.ok(!pathsOf(r.provided).includes("knowledge/zh/配置系统/编码规范.md"), "LOW 的编码规范不能入选");
  // 利用率 89.5%（§5.6 的验收数字）
  assert.equal(((r.usedTokens / 2000) * 100).toFixed(1), "89.5");
  assert.equal(r.status, "ok", "HIGH 层 3 篇全给，status 为 ok");
});

test("T-B1b 反向验证：若实现退化成全局贪心，LOW 的 183t 会被塞进来", () => {
  // 贪心的标志性特征：按 tokens 升序能塞满就塞 —— 1790+183=1973 < 2000
  // 正确实现必须让它留在 omitted，且 reason 是 higher_tier_incomplete（级联跳过）
  const r = allocate(leadUnits(), { maxTokens: 2000, maxItems: 5, maxItemTokens: 1200 });
  const lowOmitted = r.omitted.filter((o) => o.tier === "LOW");
  assert.equal(lowOmitted.length, 2, "两篇 LOW 都必须出现在 omitted");
  for (const o of lowOmitted) assert.equal(o.reason, "higher_tier_incomplete");
  assert.equal(r.stopReason, "higher_tier_incomplete", "熔断必须被置位");
  // 若贪心，这 2 篇至少 1 篇会被 provided 拿走
  assert.equal(r.usedTokens, 1790, "贪心会变成 1973，1790 是唯一正确答案");
});

test("T-B2 budget 1200/3：HIGH 部分供给，不含 592 的安全设计，熔断置位", () => {
  const r = allocate(leadUnits(), { maxTokens: 1200, maxItems: 3, maxItemTokens: 1200 });
  const paths = pathsOf(r.provided);
  assert.ok(paths.includes("knowledge/zh/横切主题/第三方登录接入.md"), "744 应放入");
  assert.ok(paths.includes("knowledge/zh/横切主题/错误处理与日志.md"), "454 应放入（层内继续看下一篇）");
  assert.ok(!paths.includes("knowledge/zh/横切主题/安全设计.md"), "592 放不下（744+592 > 1200）");
  assert.equal(r.usedTokens, 1198);
  assert.equal(r.stopReason, "higher_tier_incomplete");
  assert.equal(r.status, "high_incomplete", "HIGH 给了但不全");
});

test("T-B3 E1：budget 300 连最小 HIGH(454) 都放不下 → provided 空 + budget_too_small", () => {
  const r = allocate(leadUnits(), { maxTokens: 300, maxItems: 5, maxItemTokens: 1200 });
  assert.equal(r.provided.length, 0);
  assert.equal(r.status, "budget_too_small");
  assert.ok(r.notes.some((n) => n.includes("454")), "notes 必须给出 HIGH 层最小单元 tokens");
  assert.ok(r.notes.some((n) => n.includes("不降级到低层供给")), "必须说明为什么不降级");
  // 不降级：LOW 的 183t 明明装得下，也绝不能给
  assert.ok(!pathsOf(r.provided).includes("knowledge/zh/配置系统/技术栈.md"));
});

test("T-B4 E6：只有 LOW 候选 → 正常供给，HIGH 层状态为 no_candidates", () => {
  const units = [{ path: "a.md", tier: "LOW", tokens: 100, score: 1 }];
  const r = allocate(units, { maxTokens: 2000, maxItems: 5, maxItemTokens: 1200 });
  assert.deepEqual(pathsOf(r.provided), ["a.md"]);
  assert.equal(r.tierStatus.HIGH.state, "no_candidates");
  assert.equal(r.status, "ok");
  assert.equal(r.stopReason, null, "没有更高层可比，不该熔断");
});

test("T-B5 E7：10 个 100t 单元 → 5 篇，maxItems 先卡住，notes 写明篇数", () => {
  const units = Array.from({ length: 10 }, (_, i) => ({ path: `c${i}.md`, tier: "NORMAL", tokens: 100, score: 1 }));
  const r = allocate(units, { maxTokens: 2000, maxItems: 5, maxItemTokens: 1200 });
  assert.equal(r.provided.length, 5);
  assert.equal(r.usedTokens, 500);
  const itemSkipped = r.omitted.filter((o) => o.reason === "max_items");
  assert.equal(itemSkipped.length, 5);
  assert.ok(r.notes.some((n) => n.includes("maxItems(5)") && n.includes("仅提供 5 篇")));
});

test("T-B6 maxTokens 先卡住时 notes 必须写明「仅提供 N/M 篇，omitted 中还有 K 篇」", () => {
  const units = [
    { path: "a.md", tier: "HIGH", tokens: 900, score: 1 },
    { path: "b.md", tier: "HIGH", tokens: 900, score: 0.9 },
    { path: "c.md", tier: "HIGH", tokens: 900, score: 0.8 },
  ];
  const r = allocate(units, { maxTokens: 2000, maxItems: 5, maxItemTokens: 1200 });
  assert.equal(r.provided.length, 2, "900+900=1800 ≤ 2000，第三篇超");
  const note = r.notes.find((n) => n.includes("maxTokens(2000)"));
  assert.ok(note, "必须有 maxTokens 先卡住的说明");
  assert.ok(note.includes("仅提供 2/5 篇"), "必须写「仅提供 N/M 篇」：" + note);
  assert.ok(note.includes("omitted 中还有"), "必须写「omitted 中还有 K 篇」：" + note);
  assert.equal(r.status, "high_incomplete");
});

test("T-B6b notes 的升级建议必须指向 partial 层，不能指向被级联熔断的 LOW 层", () => {
  // 真实数据下的缺陷：熔断根源是 NORMAL 不完整，LOW 只是级联结果。
  // 若建议「提到 1973 纳入技术栈(183t)」，agent 会去补最不重要的一篇，NORMAL 核心文档仍缺。
  const r = allocate(leadUnits(), { maxTokens: 2000, maxItems: 5, maxItemTokens: 1200 });
  const note = r.notes.find((n) => n.includes("maxTokens 提到"));
  assert.ok(note, "必须有升级建议");
  assert.ok(note.includes("NORMAL 层的熔断"), "必须指向 NORMAL 层：" + note);
  assert.ok(!note.includes("LOW 层的熔断"), "不能指向级联熔断的 LOW 层：" + note);
  assert.ok(note.includes("配置系统/概述.md"), "应指向 NORMAL 层填充顺序里第一篇被跳过的：" + note);
  assert.ok(note.includes("2279"), "744+592+454+489=2279：" + note);
});

test("T-B7 空 units → provided 空，status ok，notes 说明无候选", () => {
  const r = allocate([], { maxTokens: 2000, maxItems: 5, maxItemTokens: 1200 });
  assert.deepEqual(r.provided, []);
  assert.deepEqual(r.omitted, []);
  assert.equal(r.usedTokens, 0);
  assert.equal(r.status, "ok");
  assert.ok(r.notes.some((n) => n.includes("无候选单元")));
});

test("T-B8 所有单元都超 maxItemTokens → 全进 omitted（item_too_large），不截断", () => {
  const units = [
    { path: "big1.md", tier: "NORMAL", tokens: 1392, score: 1 },
    { path: "big2.md", tier: "NORMAL", tokens: 1315, score: 0.9 },
  ];
  const r = allocate(units, { maxTokens: 5000, maxItems: 5, maxItemTokens: 1200 });
  assert.equal(r.provided.length, 0);
  assert.equal(r.omitted.length, 2);
  for (const o of r.omitted) assert.equal(o.reason, "item_too_large");
  assert.ok(r.notes.some((n) => n.includes("超过 maxItemTokens(1200)") && n.includes("不截断")));
});

test("T-B9 绝不截断：provided 里是原对象，tokens 未被改写", () => {
  const units = [{ path: "a.md", tier: "HIGH", tokens: 744, score: 0.9, name: "A" }];
  const r = allocate(units, { maxTokens: 2000, maxItems: 5, maxItemTokens: 1200 });
  assert.equal(r.provided[0].tokens, 744, "tokens 不得被改写");
  assert.equal(r.provided[0].name, "A", "其余字段必须完整保留");
  assert.equal(r.provided[0].score, 0.9);
  assert.equal(r.usedTokens, 744);
});

test("T-B10 非法 budget 归一化：0/负数/NaN/非整数 → 默认值 + warning", () => {
  const r = normalizeBudget({ maxTokens: 0, maxItems: -3, maxItemTokens: NaN });
  assert.equal(r.maxTokens, DEFAULT_BUDGET.maxTokens);
  assert.equal(r.maxItems, DEFAULT_BUDGET.maxItems);
  assert.equal(r.maxItemTokens, DEFAULT_BUDGET.maxItemTokens);
  assert.equal(r.warnings.length, 3);
  assert.ok(r.warnings.every((w) => w.includes("非法")));
});

test("T-B11 maxItems=0 视为非法 → 归一化为默认值（不是 1）", () => {
  const r = normalizeBudget({ maxItems: 0 });
  assert.equal(r.maxItems, DEFAULT_BUDGET.maxItems);
  assert.ok(r.warnings.some((w) => w.includes("maxItems")));
});

test("T-B12 maxItemTokens > maxTokens → 收敛为 maxTokens", () => {
  const r = normalizeBudget({ maxTokens: 800, maxItemTokens: 1200 });
  assert.equal(r.maxItemTokens, 800);
  assert.ok(r.warnings.some((w) => w.includes("收敛为 maxTokens")));
});

test("T-B13 未传 budget / 传 null → 全默认值，无 warning", () => {
  for (const input of [undefined, null, {}]) {
    const r = normalizeBudget(input);
    assert.equal(r.maxTokens, 2000);
    assert.equal(r.maxItems, 5);
    assert.equal(r.maxItemTokens, 1200);
    assert.equal(r.warnings.length, 0);
  }
});

test("T-B14 snake_case 入参也被接受（设计文档 §5.2 的写法）", () => {
  const r = normalizeBudget({ max_tokens: 3000, max_items: 2, max_item_tokens: 500 });
  assert.equal(r.maxTokens, 3000);
  assert.equal(r.maxItems, 2);
  assert.equal(r.maxItemTokens, 500);
});

test("T-B15 确定性：同输入 10 次调用，provided 的 path 序列完全一致", () => {
  const seqs = new Set();
  for (let i = 0; i < 10; i++) seqs.add(pathsOf(allocate(leadUnits(), { maxTokens: 2000 }).provided).join("|"));
  assert.equal(seqs.size, 1);
});

test("T-B16 层内排序全序：score 优先，同分按 tokens 升序，再按 path 升序", () => {
  const units = [
    { path: "b.md", tier: "HIGH", tokens: 100, score: 0.5 },
    { path: "a.md", tier: "HIGH", tokens: 100, score: 0.5 },
    { path: "big.md", tier: "HIGH", tokens: 300, score: 0.5 },
    { path: "top.md", tier: "HIGH", tokens: 500, score: 1 },
  ];
  const r = allocate(units, { maxTokens: 5000 });
  assert.deepEqual(pathsOf(r.provided), ["top.md", "a.md", "b.md", "big.md"]);
});

test("T-B17 provided 顺序为 HIGH→NORMAL→LOW，不是按 path 排序", () => {
  const units = [
    { path: "z-low.md", tier: "LOW", tokens: 10, score: 1 },
    { path: "m-normal.md", tier: "NORMAL", tokens: 10, score: 1 },
    { path: "a-high.md", tier: "HIGH", tokens: 10, score: 1 },
  ];
  const r = allocate(units, { maxTokens: 5000, maxItems: 5 });
  assert.deepEqual(pathsOf(r.provided), ["a-high.md", "m-normal.md", "z-low.md"]);
});

test("T-B18 未知 tier 落 NORMAL（不静默降到 LOW）", () => {
  const units = [{ path: "x.md", tokens: 10, score: 1 }];
  const r = allocate(units, { maxTokens: 5000 });
  assert.equal(r.provided[0].path, "x.md");
  assert.equal(r.tierStatus.NORMAL.taken, 1);
  assert.equal(r.tierStatus.LOW.taken, 0);
});

test("T-B19 TIER_ORDER 层序固定 REQUIRED > HIGH > NORMAL > LOW", () => {
  assert.deepEqual(TIER_ORDER, ["REQUIRED", "HIGH", "NORMAL", "LOW"]);
});
