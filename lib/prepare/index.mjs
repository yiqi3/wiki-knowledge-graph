// lib/prepare/index.mjs —— kb_prepare 的编排层
//
// 职责：串起「加载 → 发现 → 过滤 → 预算 → 组装 gap」六个阶段，组装最终返回。
// **不做任何判定逻辑**——每个判定都由下层负责，这里只负责顺序和数据结构。
// 这样每层的规则可以独立测试，也避免这个文件随功能增长变成第二个 server.mjs。
//
// 返回契约的核心要求（AGENTS.md §2.6 / 任务书）：
//   找到什么、实际提供什么、哪些被省略、为什么省略、哪些根本没找到、
//   哪些需要人工补充——这六件事必须能从返回值里读出来。
// 空结果必须带领域地图，不能是「空数组 + 空 gap」——那等于谎称「项目没有这方面知识」。
import { loadModuleIndex } from "./module-index.mjs";
import { loadUnits } from "./units.mjs";
import { collectCandidates } from "./candidates.mjs";
import { normalizeBudget, allocate } from "./budget.mjs";
import { buildGap } from "./gap.mjs";
import { dedupeByTopic } from "./dedupe.mjs";

// 过滤：把「候选」收敛成「可进入预算的单元」
// 顺序严格照 §3.4 的级联：分层 → 同主题去重 → 空壳剔除 → 超长剔除
// （模块配额与层间单调分别在 filter 和 budget 里，这里不重复）
//
// 「同一主题」有两类，必须分开判：
//   ① 同模块同名：knowledge/{lang}/<模块>/概述.md 与另一个同模块同名文件
//   ② 跨形态同名：卡片 knowledge/zh/<模块>/安全设计.md 与页面 zh/content/安全/安全设计.md
//
// 早期实现只按 basename 做键，把 12 个模块的 概述/架构设计/技术栈/编码规范
// 各只剩 1 篇——实测 yiqi-panel 的 66 个单元里 45 个（68.2%）永久不可见，
// 且淘汰依据是「tokens 更小」（不看 score/level），出现高分被低分挤掉的倒挂。
// 这直接违反任务书底线：「绝不能为了节省上下文而静默丢弃与当前任务有关的重要知识」。
// 知识库是否已初始化：有任何一个知识产物（卡片/页面/记忆）就算已初始化。
// 用于区分「已建库但缺模块表」与「根本没建库」——两者的修复指引完全不同。
function knowledgeBaseState(units) {
  const hasAny = units.some((u) => u.kind === "card" || u.kind === "page" || u.kind === "memory");
  if (hasAny) {
    return { code: "index_unavailable", message: "模块索引（_index.yaml）缺失，L2 模块导航已跳过" };
  }
  return {
    code: "not_initialized",
    message: "该仓库没有可用的知识库（未找到卡片/页面/记忆）。kb_index 只索引源码、不产生知识产物，"
      + "运行它不会让这里出现知识；应先用 kb_write_card / kb_write_wiki 建知识库，或确认 targetPath 是否正确。",
  };
}

// 主入口
export async function prepare(targetPath, {
  task = "", files = [], budget: budgetInput, language = "zh",
  // 顶层形状兼容：内部签名是 budget:{}，但工具 schema 暴露的是顶层参数。
  // 调用方很容易传错形状，而 normalizeBudget 对缺字段是「静默用默认值」——
  // 实测传顶层 maxTokens:2136 被完全忽略，返回默认 2000，且不报错不警告。
  // 顶层优先（与 schema 声明的形状一致），嵌套兜底。
  maxTokens, maxItems, maxItemTokens,
} = {}) {
  const nested = budgetInput && typeof budgetInput === "object" ? budgetInput : {};
  const budget = normalizeBudget({
    maxTokens: maxTokens ?? nested.maxTokens,
    maxItems: maxItems ?? nested.maxItems,
    maxItemTokens: maxItemTokens ?? nested.maxItemTokens,
  });

  // 阶段 0：加载模块表与单元。两者失败都不致命——模块表缺失只影响 L2，
  // 单元缺失则整体无候选（由 gap 如实报告，而不是抛错）。
  const moduleIndex = await loadModuleIndex(targetPath, { language });
  const unitsResult = await loadUnits(targetPath, { language });
  const allUnits = unitsResult.ok ? unitsResult.units : [];

  // 指定语言的知识完全不存在时，必须明确报告「语言缺失」，
  // 而不是含糊地报成 index_unavailable 或 not_found——
  // 后者会让 agent 以为「项目没有这方面知识」，实际只是该语言没建。
  //
  // 判据只看「卡片 + 页面」，**不能看 allUnits.length**：
  // 记忆文件（memory/PROJECT.md）是语言无关的，任何语言下都会加载到它，
  // 用它判断会让「en 下只有记忆、没有任何卡片页面」被误判成「en 有知识」。
  const langUnits = allUnits.filter((u) => u.kind === "card" || u.kind === "page");
  if (langUnits.length === 0 && language !== "zh") {
    const zhResult = await loadUnits(targetPath, { language: "zh" });
    const zhCount = zhResult.ok
      ? zhResult.units.filter((u) => u.kind === "card" || u.kind === "page").length
      : 0;
    return {
      ok: true,
      budget: { maxTokens: budget.maxTokens, maxItems: budget.maxItems, maxItemTokens: budget.maxItemTokens, usedTokens: 0, providedItems: 0, utilization: 0 },
      status: "language_unavailable",
      provided: [],
      gap: {
        complete: false,
        reason: "language_unavailable",
        items: [],
        notCoveredDomains: [],
        missingSources: [],
        hint: `指定语言 "${language}" 的知识库为空` + (zhCount > 0
          ? `，但 "zh" 下有 ${zhCount} 个知识单元。请用 language:"zh" 重试，或先为该语言生成知识库。`
          : "，且 zh 下也为空——需要先为该仓库生成知识库。"),
      },
      notes: [],
      trace: { levels: [], candidates: 0, keywords: [] },
      candidateDomains: [],
    };
  }

  // 阶段 1：五级候选发现
  const found = await collectCandidates(targetPath, {
    task,
    files,
    budget,
    moduleIndex,
    units: allUnits,
  });

  // 阶段 2：把候选路径映射回完整 Unit（候选只带 path，Unit 才带 tokens/tier/scope）
  const unitByPath = new Map(allUnits.map((u) => [u.path, u]));
  let candidates = found.candidates
    .map((c) => {
      const u = unitByPath.get(c.path);
      if (!u) return null;
      // 候选自带的 score/why/level 覆盖 Unit 的默认值，其余字段（tokens/tier）来自 Unit
      return { ...u, score: c.score, why: c.why, level: c.level, confidence: c.confidence };
    })
    .filter(Boolean);

  // 阶段 2.5：scope 不一致时降一档 tier。
  // 理由：tier 原本只由 category（知识类型）决定，但「这篇文档讲的不是这个模块」
  // 是比「它属于哪类知识」更强的相关性信号。实测反例：
  // 「第三方登录接入」category=外部集成 → 永远 HIGH，而它只是把 config.go 当配置项引用。
  // 不降档它就会占掉一个 HIGH 名额，触发层间熔断，把配置系统自己的概述/架构全挤进 gap。
  // 只降一档不跨到底：source_files 命中仍是真证据，只是相关度没那么高。
  const TIER_DOWN = { HIGH: "NORMAL", NORMAL: "LOW", LOW: "LOW" };
  candidates = candidates.map((u) =>
    u.level === "L1" && u.score < 1 && u.tier !== "LOW"
      ? { ...u, tier: TIER_DOWN[u.tier] }
      : u
  );

  // 阶段 2.6：低相关度候选剔除。
  //
  // 为什么必须有这一步：词袋检索只要与查询共享任意一个二元组就算「命中」，
  // 中文滑窗会把「量子计算模块怎么实现的」切成含「模块」等通用词的一堆二元组，
  // 于是完全不相关的任务也能捞到十几条候选，最终供给 5 篇无关知识、
  // gap.reason 还误报成 budget_exhausted（而非 not_found），
  // 违反「不得假装掌握被省略的知识」。
  //
  // 阈值只作用于概率性通道（L3/L4）：L1（source_files 精确映射）
  // 和 L2（模块表导航）是确定性证据，多低的分数都算真命中，不能按分数砍。
  // 0.10 的依据：实测无关任务的真实余弦分落在 0.046~0.065，
  // 而相关任务（如「配置系统」命中自己的架构设计）在 0.35 以上，中间有很宽的空隙。
  const MIN_PROBABILISTIC_SCORE = 0.10;
  const beforeLowScore = candidates.length;
  candidates = candidates.filter((u) => {
    const probabilistic = u.level === "L3" || u.level === "L4";
    if (!probabilistic) return true;
    return (u.score ?? 0) >= MIN_PROBABILISTIC_SCORE;
  });
  const lowScoreDropped = beforeLowScore - candidates.length;

  // 阶段 3：过滤（空壳剔除 + 同主题去重）
  const shells = candidates.filter((u) => u.isShell);
  candidates = candidates.filter((u) => !u.isShell);
  const { kept, dropped, supersededBy } = dedupeByTopic(candidates);

  // 阶段 4：预算分配（分层 + 熔断，绝不截断）
  const alloc = allocate(kept, budget);

  // 阶段 5：组装 gap
  const gap = buildGap({
    provided: alloc.provided,
    omitted: [...alloc.omitted, ...dropped.map((u) => ({ ...u, reason: "superseded_by_topic_duplicate" }))],
    notFound: alloc.provided.length === 0 && kept.length === 0,
    mappingMissing: found.mappingMissing,
    // 模块索引不可用是「检索能力降级」（L2 跳过），不是「知识失效」。
    // 它会进 gap 提示调用方，但**不应把任何单元标成不可用**。
    //
    // 但必须区分两种情况，否则会给出错误的修复指引：
    //   a) 知识库已初始化（有卡片/页面/记忆）但 _index.yaml 缺失
    //      → index_unavailable，建议跑 kb_index 补模块表
    //   b) 知识库**完全没初始化**（一个产物都没有，或 targetPath 根本不存在）
    //      → 这是 not_initialized，不是 index_unavailable。
    //        实测空目录与不存在的目录都曾报 index_unavailable 并建议「运行 kb_index」，
    //        但 kb_index 只索引源码、不产生知识卡片，用户照做会一直空转。
    //        真正该做的是先用 kb_write_card / kb_write_wiki 建知识库（或确认路径）。
    indexError: !moduleIndex.ok
      ? { code: "index_unavailable", message: "模块索引加载失败，L2 模块导航已跳过" }
      : (moduleIndex.hasExplicitIndex ? null : knowledgeBaseState(allUnits)),
    staleUnits: shells,
    budget,
    moduleIndex,
    units: allUnits,
  });

  // 阶段 6：组装返回
  return {
    ok: true,
    budget: {
      maxTokens: budget.maxTokens,
      maxItems: budget.maxItems,
      maxItemTokens: budget.maxItemTokens,
      usedTokens: alloc.usedTokens,
      providedItems: alloc.provided.length,
      utilization: alloc.usedTokens > 0 ? +(alloc.usedTokens / budget.maxTokens).toFixed(3) : 0,
      // warnings 必须透出：非法预算值会被静默归一化成默认值（如 maxTokens:-5 → 2000），
      // 不透出的话调用方以为自己的设置生效了，实际用的是默认值。
      warnings: budget.warnings || [],
    },
    status: alloc.status,
    provided: alloc.provided.map((u) => ({
      path: u.path,
      kind: u.kind,
      name: u.name,
      tier: u.tier,
      tokens: u.tokens,
      level: u.level,
      why: u.why,
      confidence: u.confidence || "high",
    })),
    gap,
    notes: alloc.notes,
    trace: {
      levels: found.levelTrace,
      candidates: found.candidates.length,
      keywords: found.keywords,
    },
    // L5 兜底：没有候选时给出领域地图，而不是空数组 + 空 gap
    candidateDomains: found.candidateDomains,
  };
}