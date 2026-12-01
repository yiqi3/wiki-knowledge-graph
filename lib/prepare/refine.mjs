// lib/prepare/refine.mjs —— 候选收敛：从「原始候选」到「可进预算的单元」
//
// 为什么单独成文件：这三步（映射回 Unit、scope 不一致降档、低相关度剔除）
// 加起来 50 余行，且都是**纯函数式的列表变换**，与 prepare() 的编排顺序无关。
// 留在 index.mjs 里会让主函数超过 50 行目标线。
//
// 三步的顺序不能换，理由见各自注释。
import { dedupeByTopic } from "./dedupe.mjs";

// 低相关度阈值：只作用于概率性通道（L3/L4）。
// L1（source_files 精确映射）与 L2（模块表导航）是确定性证据，
// 多低的分数都算真命中，不能按分数砍。
// 0.10 的依据：实测无关任务的真实余弦分落在 0.046~0.065，
// 而相关任务（如「配置系统」命中自己的架构设计）在 0.35 以上，中间有很宽的空隙。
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
// 理由：tier 原本只由 category（知识类型）决定，但「这篇文档讲的不是这个模块」
// 是比「它属于哪类知识」更强的相关性信号。实测反例：
// 「第三方登录接入」category=外部集成 → 永远 HIGH，而它只是把 config.go 当配置项引用。
// 不降档它就会占掉一个 HIGH 名额，触发层间熔断，把配置系统自己的概述/架构全挤进 gap。
// 只降一档不跨到底：source_files 命中仍是真证据，只是相关度没那么高。
export function applyScopeTierDown(candidates) {
  return candidates.map((u) =>
    u.level === "L1" && u.score < 1 && u.tier !== "LOW"
      ? { ...u, tier: TIER_DOWN[u.tier] }
      : u
  );
}

// 阶段 2.6：低相关度候选剔除。
// 为什么必须有这一步：词袋检索只要与查询共享任意一个二元组就算「命中」，
// 中文滑窗会把「量子计算模块怎么实现的」切成含「模块」等通用词的一堆二元组，
// 于是完全不相关的任务也能捞到十几条候选，最终供给 5 篇无关知识、
// gap.reason 还误报成 budget_exhausted（而非 not_found），
// 违反「不得假装掌握被省略的知识」。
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
