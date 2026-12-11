// lib/prepare/refine.mjs —— 候选收敛：从「原始候选」到「可进预算的单元」
// 三步顺序（映射 → 降档 → 低分剔除）不能换，理由见各自注释。
import { dedupeByTopic } from "./dedupe.mjs";

// 低相关度阈值：只作用于概率性通道（L3/L4）。
// L1（source_files 精确映射）与 L2（模块表导航）是确定性证据，多低的分数都算真命中。
// 0.10 取在「无关任务余弦分远低于 0.1」与「相关任务 0.35 以上」之间的空隙里。
const MIN_PROBABILISTIC_SCORE = 0.10;

// scope 不一致时的降档表
const TIER_DOWN = { HIGH: "NORMAL", NORMAL: "LOW", LOW: "LOW" };

// 阶段 2：把候选路径映射回完整 Unit（候选只带 path，Unit 才带 tokens/tier/scope）
export function mapToUnits(candidates, allUnits) {
  const unitByPath = new Map(allUnits.map((u) => [u.path, u]));
  return candidates
    .map((c) => {
      const u = unitByPath.get(c.path);
      if (!u) return null;
      // 候选自带的 score/why/level 覆盖 Unit 的默认值，其余字段（tokens/tier）来自 Unit
      return { ...u, score: c.score, why: c.why, level: c.level, confidence: c.confidence };
    })
    .filter(Boolean);
}

// 阶段 2.5：scope 不一致时降一档 tier。
// tier 只由 category 决定，但「这篇讲的不是这个模块」是更强的相关性信号。
// 不降档会让只把目标文件当配置项引用的卡片占掉 HIGH 名额、触发层间熔断。
// 只降一档不跨到底：source_files 命中仍是真证据，只是相关度没那么高。
export function applyScopeTierDown(candidates) {
  return candidates.map((u) =>
    u.level === "L1" && u.score < 1 && u.tier !== "LOW"
      ? { ...u, tier: TIER_DOWN[u.tier] }
      : u
  );
}

// 阶段 2.6：低相关度候选剔除。
// 不能省：词袋检索只要共享任意一个二元组就算命中，无关任务也能捞到十几条候选，
// 最终会供给无关知识并把 gap.reason 误报成 budget_exhausted 而非 not_found。
export function dropLowScore(candidates) {
  return candidates.filter((u) => {
    const probabilistic = u.level === "L3" || u.level === "L4";
    if (!probabilistic) return true;
    return (u.score ?? 0) >= MIN_PROBABILISTIC_SCORE;
  });
}

// 阶段 3：过滤（空壳剔除 + 同主题去重）。
// 返回 shells 供 gap 报告「哪些知识已发霉」，不能静默丢弃。
export function filterAndDedupe(candidates) {
  const shells = candidates.filter((u) => u.isShell);
  const alive = candidates.filter((u) => !u.isShell);
  const { kept, dropped, supersededBy } = dedupeByTopic(alive);
  return { shells, kept, dropped, supersededBy };
}
