// lib/prepare/budget.mjs —— 分层预算分配（设计文档 §5.2 / §5.4 / §5.5）
//
// 为什么不能用「全局贪心」：tier 是字典序（安全约定永远优先于技术栈），不是可折算的权重。
// 全局贪心把「优先级」与「体积」混进同一个目标函数，于是「HIGH 大文件放不下」和
// 「LOW 小文件放得下」被当成同一种取舍——实测结果就是 LOW 小文件挤掉 NORMAL 核心文档（§5.4）。
// 本实现用「分层填充 + 层间熔断」：某层有单元被跳过 → 所有更低层整层跳过，
// 且每一篇被跳过的单元都进 omitted（绝不静默丢）。
//
// 三条不变量：
//   1. 绝不截断正文——只提供完整单元，超 maxItemTokens 的整篇剔除；
//   2. maxTokens 与 maxItems 都是硬约束，语义不可互相折算（§5.6）；
//   3. 确定性——层内按 (score 降序, tokens 升序, path 升序) 全序排序，同输入必得同输出。
//
// 职责边界：本文件只认 {tokens, tier, score, path}，不知道单元从哪来；
// 「为什么只给了这些」的文案全部交给 budget-notes.mjs（那是给调用方看的解释，不是算法）。
import { budgetNotes, minTokens } from "./budget-notes.mjs";

export const DEFAULT_BUDGET = { maxTokens: 2000, maxItems: 5, maxItemTokens: 1200 };

// 层序即优先级（§7.3：REQUIRED > HIGH > NORMAL > LOW）。
// REQUIRED 是 §7 预留层，本轮没有单元会落进来；层序写死是为了 §7 落地时不必改 allocate 骨架。
export const TIER_ORDER = ["REQUIRED", "HIGH", "NORMAL", "LOW"];

// 每个字段的候选键：camelCase 为主，snake_case 兼容设计文档与工具入参（§5.2 写的是 snake_case）
const FIELDS = [
  { key: "maxTokens", aliases: ["maxTokens", "max_tokens"] },
  { key: "maxItems", aliases: ["maxItems", "max_items"] },
  { key: "maxItemTokens", aliases: ["maxItemTokens", "max_item_tokens"] },
];

function isPositiveInt(v) {
  return typeof v === "number" && Number.isInteger(v) && v > 0;
}

function pickRaw(input, aliases) {
  for (const a of aliases) if (input[a] !== undefined) return input[a];
  return undefined;
}

// 预算归一化：永不抛错，非法值一律回落默认值并记 warning。
// 「不自动放大 maxTokens」是刻意为之：预算是调用方的资源边界，工具无权替它决定多花（§5.5 E1）。
// maxItems=0 归一化为默认值而不是 1：0 是「漏传」的典型形态，猜成 1 会让供给量莫名其妙地少。
export function normalizeBudget(input) {
  const src = input && typeof input === "object" ? input : {};
  const out = { ...DEFAULT_BUDGET, warnings: [] };
  for (const f of FIELDS) {
    const raw = pickRaw(src, f.aliases);
    if (raw === undefined) continue;
    if (!isPositiveInt(raw)) {
      out.warnings.push(
        `预算 ${f.key}=${JSON.stringify(raw)} 非法（需正整数），已归一化为默认值 ${DEFAULT_BUDGET[f.key]}`,
      );
      continue;
    }
    out[f.key] = raw;
  }
  // 单个单元的防御性上限不可能比总量还大，否则 maxItemTokens 形同虚设
  if (out.maxItemTokens > out.maxTokens) {
    out.warnings.push(
      `预算 maxItemTokens(${out.maxItemTokens}) 大于 maxTokens(${out.maxTokens})，已收敛为 maxTokens`,
    );
    out.maxItemTokens = out.maxTokens;
  }
  return out;
}

function tokensOf(u) {
  const t = Number(u?.tokens);
  return Number.isFinite(t) && t > 0 ? t : 0;
}

function scoreOf(u) {
  const s = Number(u?.score);
  return Number.isFinite(s) ? s : 0;
}

// 未知 tier 取 NORMAL：降到 LOW 会被层间熔断整层跳过，等于「新知识写进去等于没写」（§4.1）。
// required:true 的单元无条件进 REQUIRED 层（§7.3），category 只影响层内排序。
function tierOf(u) {
  const t = typeof u?.tier === "string" ? u.tier.toUpperCase() : "";
  if (u?.required === true || t === "REQUIRED") return "REQUIRED";
  if (TIER_ORDER.includes(t)) return t;
  return "NORMAL";
}

// 全序比较：三个键缺一不可，否则同样输入两次调用可能给出不同结果，
// 回归测试无法钉死，agent 也会困惑「为什么刚才给的是这篇」（§5.4 确定性要求 1）。
// 不用 localeCompare：结果依赖运行环境的 locale，跨机器可能不同。
function compareUnits(a, b) {
  const d = scoreOf(b) - scoreOf(a);
  if (d !== 0) return d;
  const t = tokensOf(a) - tokensOf(b);
  if (t !== 0) return t;
  const pa = String(a?.path ?? "");
  const pb = String(b?.path ?? "");
  return pa < pb ? -1 : pa > pb ? 1 : 0;
}

function groupByTier(units) {
  const groups = { REQUIRED: [], HIGH: [], NORMAL: [], LOW: [] };
  for (const u of units) groups[tierOf(u)].push(u);
  for (const k of TIER_ORDER) groups[k].sort(compareUnits);
  return groups;
}

// 为什么 item_too_large 先于 max_tokens 判定：两者补救路径不同——
// 前者只能 kb_read_knowledge 单读（加预算也没用），后者加预算就有。
// 先判 max_tokens 会把「加预算就好」的建议安在「加预算也没用」的单元上。
function skipReason(u, ctx) {
  const tokens = tokensOf(u);
  if (ctx.count >= ctx.budget.maxItems) return "max_items";
  if (tokens > ctx.budget.maxItemTokens) return "item_too_large";
  if (ctx.used + tokens > ctx.budget.maxTokens) return "max_tokens";
  return null;
}

// 分层填充 + 层间单调熔断（§5.4 伪代码的直译）
function fillTiers(groups, budget) {
  const provided = [];
  const omitted = [];
  const tierStatus = {};
  let used = 0;
  let stopReason = null;

  for (const tier of TIER_ORDER) {
    const group = groups[tier];
    if (group.length === 0) {
      // E6：本层没有候选是「无从比较」，不是「被跳过」——必须能区分，否则只命中 LOW 时会被误判成熔断
      tierStatus[tier] = { state: "no_candidates", total: 0, taken: 0, skipped: [] };
      continue;
    }
    if (stopReason) {
      // 熔断：更高层没给全 → 本层整层跳过，但每篇都进 omitted 留痕（§〇.2 底线：不许静默丢）
      const skipped = group.map((unit) => ({ unit, reason: "higher_tier_incomplete" }));
      tierStatus[tier] = { state: "skipped", reason: stopReason, total: group.length, taken: 0, skipped };
      for (const s of skipped) omitted.push({ ...s.unit, reason: s.reason });
      continue;
    }
    const taken = [];
    const skipped = [];
    for (const unit of group) {
      const reason = skipReason(unit, { count: provided.length, used, budget });
      if (reason) {
        skipped.push({ unit, reason });
        omitted.push({ ...unit, reason });
        continue;
      }
      // 层内遇到装不下的就跳过、继续看下一篇：同层优先级相等，小篇顶上是覆盖率净收益（§5.4）
      taken.push(unit);
      provided.push(unit);
      used += tokensOf(unit);
    }
    tierStatus[tier] = {
      state: skipped.length ? "partial" : "complete",
      total: group.length, taken: taken.length, skipped,
    };
    if (skipped.length > 0) stopReason = "higher_tier_incomplete";
  }
  return { provided, omitted, usedTokens: used, tierStatus, stopReason };
}

// 三态判定（§5.5 E1/E2 + 任务书定义）
function statusOf({ provided, tierStatus }, totalCandidates) {
  // 有候选却一篇都给不了 = 供给为空，此时任何 "ok" 都是谎话（E1：必须让调用方看到「预算不足」本身）
  if (totalCandidates > 0 && provided.length === 0) return "budget_too_small";
  const high = tierStatus.HIGH;
  if (high.total > 0 && high.taken < high.total) return "high_incomplete";
  return "ok";
}

// 分配入口。返回的 provided 顺序 = 填充顺序（HIGH → NORMAL → LOW，层内按 score），
// 因为 agent 按顺序读，顺序本身就是提示（§5.4 确定性要求 2）。
export function allocate(units, budget) {
  // 已是归一化结果（含 warnings 数组）时直接复用，不再二次归一化。
  // 二次归一化的后果：第一次产生的 warnings 会被第二次的空 warnings 覆盖，
  // 调用方看到的是「没有任何警告」，但预算其实被静默改过。
  // 实测：maxTokens:-5 → 第一次归一化产生 warning「非法，已归一化为 2000」，
  // 第二次归一化输入已是 2000（合法）→ warnings 变成 []，警告彻底消失。
  const b = Array.isArray(budget?.warnings) ? budget : normalizeBudget(budget);
  const list = Array.isArray(units) ? units.filter((u) => u && typeof u === "object") : [];
  const notes = [...b.warnings];
  const groups = groupByTier(list);
  const emptyTiers = () =>
    Object.fromEntries(TIER_ORDER.map((t) => [t, { state: "no_candidates", total: 0, taken: 0, skipped: [] }]));

  if (list.length === 0) {
    notes.push("无候选单元：本次没有任何知识产物参与预算分配");
    return { provided: [], omitted: [], notes, usedTokens: 0, status: "ok", tierStatus: emptyTiers(), stopReason: null };
  }

  const fill = fillTiers(groups, b);
  const status = statusOf(fill, list.length);
  notes.push(...budgetNotes({ budget: b, ...fill, status, highMin: minTokens(groups.HIGH) }));
  return { ...fill, notes, status };
}
