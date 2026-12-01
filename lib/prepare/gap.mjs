// lib/prepare/gap.mjs —— gap 状态判定（设计文档 §6 / §7）
//
// gap 回答一个比 provided 更重要的问题：「你没给我的那些，是因为没有，还是因为没找到，还是因为预算？」
// 三种回答对 agent 的下一步动作完全不同——去读源码 / 换个说法重试 / 加预算（§6.2）。
// 所以 gap 是**状态容器**而不是一个枚举字段：多个状态可以同时成立（§6.1）。
//
// 两条铁律：
//   1. mapping_missing 非空时绝不能判 not_found（§6.2 红线）。否则 agent 会把
//      「系统没建映射」误读成「项目没有这方面知识」——这是本设计最容易被写歪的一处。
//   2. stale_or_unverified 必须有真实依据（调用方用 isShellProduct 判过），
//      **不能因为「文档旧」就标**——文档旧是常态，空壳才是事实。
//
// 职责边界：本文件只判定与组装，绝不改变 provided；文案全部委托 gap-hint.mjs。
import { matchScope } from "./module-index.mjs";
import { hintOf } from "./gap-hint.mjs";

// 单项 reason 的优先级（任务书 §6.3 修订：索引不可用 > 过期 > 预算）。
// 注意这与 docs/P1-DESIGN.md §6.3 的 1/2 位相反（那里 stale 排第一）。
// 采用任务书顺序：索引不可用时「漏了什么完全不知道」，比「某篇可能过期」更难自查。
export const ITEM_PRIORITY = [
  "index_unavailable", "stale_or_unverified", "budget_exhausted",
  // 去重淘汰排最后：它是最「良性」的未提供原因（知识本身没问题，只是同主题已给了另一份）。
  // 但必须存在于此列表——否则 indexOf 返回 -1，排序会把它错排到最前。
  "superseded_by_topic_duplicate",
];

// 主因（gap.reason）优先级：没找到类（mapping_missing / not_found）排在预算之后，
// 因为它们的补救路径是「去读源码 / 换说法」，而预算问题有明确的机械补救路径。
const REASON_PRIORITY = [
  // not_initialized 排最前：知识库都没建时，讨论「预算不够」「映射缺失」都没意义，
  // 那些状态只会把用户引向错误的修复方向。
  "not_initialized", "index_unavailable", "stale_or_unverified",
  "mapping_missing", "budget_exhausted", "not_found",
];

// omitted 里哪些 reason 属于「找到了但预算不够」（§6.2 budget_exhausted 的判定闭集）。
// superseded（同主题去重）不在其中：那不是预算问题，进 notes 而不是状态。
export const BUDGET_REASONS = new Set(["max_tokens", "max_items", "item_too_large", "higher_tier_incomplete"]);

export function tokensOf(u) {
  const t = Number(u?.tokens);
  return Number.isFinite(t) && t > 0 ? t : 0;
}

export function tierOf(u) {
  return typeof u?.tier === "string" ? u.tier.toUpperCase() : "";
}

function higherReason(a, b) {
  return ITEM_PRIORITY.indexOf(b) < ITEM_PRIORITY.indexOf(a) ? b : a;
}

// 把「omitted（预算跳过）」与「staleUnits（可能过期）」合成统一条目。
// 同一单元可能同时满足多个状态 → 按优先级取一个（§6.3「同一单元可能满足多个」）。
function buildItems({ omitted, staleUnits, indexError }) {
  const byPath = new Map();
  const put = (unit, reason) => {
    const p = String(unit?.path ?? "");
    if (!p) return;
    const next = { path: p, tokens: tokensOf(unit), reason, tier: tierOf(unit) };
    const prev = byPath.get(p);
    byPath.set(p, prev ? { ...next, reason: higherReason(prev.reason, reason) } : next);
  };
  for (const o of omitted) {
    const reason = String(o?.reason);
    if (BUDGET_REASONS.has(reason)) { put(o, "budget_exhausted"); continue; }
    // 同主题去重淘汰的条目也必须可追溯（P1-DESIGN §4.2 的 D3）。
    // 早期实现只认 BUDGET_REASONS，superseded_by_topic_duplicate 被完全忽略，
    // 于是「这篇为什么没给我」在返回里查不到——违反「绝不静默丢弃」的底线。
    // 兼容两种写法：调用方可能传全名或简写 superseded
    if (reason === "superseded_by_topic_duplicate" || reason === "superseded") {
      put(o, "superseded_by_topic_duplicate");
    }
  }
  // 空壳单元（引用的源码全部不存在）= 知识可能过期，标 stale_or_unverified。
  // 注意：**不因为 indexError 就改标 index_unavailable**——
  // 模块索引不可用只影响「L2 模块导航」这一级检索，不代表这些单元本身不可信。
  // 早期实现把所有条目一律改成 index_unavailable，结果一张卡片因为没建 _index.yaml
  // 就被从供给里剔除，而它其实完全可用。索引不可用是「检索能力降级」，不是「知识失效」。
  for (const u of staleUnits) put(u, "stale_or_unverified");
  return [...byPath.values()].sort((a, b) => {
    const r = ITEM_PRIORITY.indexOf(a.reason) - ITEM_PRIORITY.indexOf(b.reason);
    if (r !== 0) return r;
    const t = b.tokens - a.tokens;
    return t !== 0 ? t : a.path < b.path ? -1 : 1;
  });
}

// 模块表 → 「本次没有任何供给覆盖到的领域」。not_found 时它就是候选领域清单（§2.6）。
function notCoveredDomains(moduleIndex, provided) {
  if (!moduleIndex || !(moduleIndex.modules instanceof Map)) return [];
  const covered = new Set();
  for (const u of provided) {
    const name = String(u?.moduleName ?? "");
    if (name) covered.add(name);
    const src = Array.isArray(u?.sourceFiles) ? u.sourceFiles : [];
    for (const [key, mod] of moduleIndex.modules) {
      if (mod && Array.isArray(mod.scope) && src.some((f) => matchScope(mod.scope, f))) covered.add(key);
    }
  }
  return [...moduleIndex.modules.keys()].filter((k) => !covered.has(k)).sort();
}

// 同模块下已有卡片：给补卡建议提供「照这个写法补」的参考（任务书授权新增）
export function relatedCardsOf(moduleOrDir, units, limit = 3) {
  if (!moduleOrDir || !Array.isArray(units)) return [];
  return units
    .filter((u) => u && u.kind === "card")
    .filter((u) => String(u.moduleName || "") === moduleOrDir || String(u.path || "").startsWith("knowledge/"))
    .filter((u) => {
      const segs = String(u.path).split("/");
      return String(u.moduleName || "") === moduleOrDir || (segs.length > 2 && segs[2] === moduleOrDir);
    })
    .map((u) => u.path)
    .slice(0, limit);
}

// 由模块表的 scope 反推这个源码文件属于哪个模块（推断不出给空串，不猜）
// 导出：kb_check_changes 的 uncovered 建议与 kb_prepare 的 missingSources 用同一套反推，
// 否则同一个未映射文件会在两个工具里给出不同的建议模块。
export function suggestedModuleOf(file, moduleIndex) {
  if (!moduleIndex || !(moduleIndex.modules instanceof Map)) return "";
  for (const [key, mod] of moduleIndex.modules) {
    if (mod && Array.isArray(mod.scope) && matchScope(mod.scope, file)) return key;
  }
  return "";
}

// 补卡建议：mapping_missing 是最高频状态（覆盖率 45.7%），只报告「没映射」不够，
// 要告诉维护者「补哪张卡、补到哪个模块、参照哪张卡的写法」。
// 注意：**只建议不写卡**——自动写卡会产出没人复核的知识，比没有更危险。
function buildMissingSources(mappingMissing, { moduleIndex, units }) {
  const files = Array.isArray(mappingMissing) ? mappingMissing : [];
  return files.map((raw) => {
    const p = String(raw ?? "");
    const dir = p.includes("/") ? p.slice(0, p.lastIndexOf("/")) : "";
    const module = suggestedModuleOf(p, moduleIndex);
    const related = relatedCardsOf(module || dir, units);
    const reason = related.length
      ? `同目录已有知识产物（${related[0]}），说明该目录在知识库覆盖范围内，本文件被漏掉了`
      : "该源码文件未被任何知识产物引用（当前知识库源码覆盖率 45.7%），建议补卡以消除盲区";
    return { path: p, dir, reason, suggestedModule: module, relatedCards: related };
  });
}

function reasonOf({ items, missingSources, indexError, notFound, hasProvided }) {
  const states = new Set(items.map((i) => i.reason));
  // not_initialized 必须单独成状态，不能并进 index_unavailable：
  // 两者的修复指引相反（前者要建知识库，后者要重建索引）。
  // 实测空目录曾报 index_unavailable 并建议「运行 kb_index」，
  // 而 kb_index 只索引源码、不产生卡片 → 用户照做会一直空转。
  if (indexError) {
    const code = indexError.subcode || indexError.code;
    states.add(code === "not_initialized" ? "not_initialized" : "index_unavailable");
  }
  if (missingSources.length > 0) states.add("mapping_missing");
  if (notFound) states.add("not_found");
  for (const r of REASON_PRIORITY) if (states.has(r)) return r;
  // 一条供给都没有 = not_found（不是 complete）；有供给且无状态 = 无缺口
  return hasProvided ? "" : "not_found";
}

// 顶层三态（§6.5）：status 说「能不能用」，gap.reason 说「为什么不能用/不全」。
function statusOf({ reason, provided, highSkipped }) {
  if (provided.length === 0) return "blocked";
  return reason === "" && highSkipped.length === 0 ? "complete" : "partial";
}

// gap 主入口。绝不抛错、绝不改变 provided——只判定与写文案。
export function buildGap(input = {}) {
  const provided = Array.isArray(input.provided) ? input.provided : [];
  const omitted = Array.isArray(input.omitted) ? input.omitted : [];
  const notFound = input.notFound === true;
  const mappingMissing = Array.isArray(input.mappingMissing) ? input.mappingMissing : [];
  const indexError = input.indexError || null;
  const staleUnits = Array.isArray(input.staleUnits) ? input.staleUnits : [];
  const budget = input.budget || { maxTokens: 0, maxItems: 0, maxItemTokens: 0 };
  const moduleIndex = input.moduleIndex || null;
  const units = Array.isArray(input.units) ? input.units : [];

  const items = buildItems({ omitted, staleUnits, indexError });
  const missingSources = buildMissingSources(mappingMissing, { moduleIndex, units });
  const notCovered = notCoveredDomains(moduleIndex, provided);
  const highSkipped = omitted.filter((o) => tierOf(o) === "HIGH" && BUDGET_REASONS.has(String(o?.reason)));

  const reason = reasonOf({ items, missingSources, indexError, notFound, hasProvided: provided.length > 0 });
  const usedTokens = provided.reduce((n, u) => n + tokensOf(u), 0);
  const hint = hintOf({
    reason, items, missingSources, indexError, notCovered, budget, usedTokens, highSkipped, notFound,
  });

  return {
    // complete 只表示「没有缺口」；HIGH 层不全时必为 false（advisory 不阻断，但必须如实标）
    complete: reason === "" && highSkipped.length === 0 && items.length === 0,
    reason,
    status: statusOf({ reason, provided, highSkipped }),
    items,
    notCoveredDomains: notCovered,
    missingSources,
    hint,
    advisory: {
      highTierIncomplete: highSkipped.length > 0,
      highTierMissing: highSkipped.map((u) => u.path),
      note: highSkipped.length ? "HIGH 层未全部供给（仅警示，不阻断）" : "HIGH 层已全部供给或本层无候选",
    },
  };
}
