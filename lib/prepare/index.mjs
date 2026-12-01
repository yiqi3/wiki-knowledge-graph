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

// 过滤：把「候选」收敛成「可进入预算的单元」
// 顺序严格照 §3.4 的级联：分层 → 同主题去重 → 空壳剔除 → 超长剔除
// （模块配额与层间单调分别在 filter 和 budget 里，这里不重复）
function dedupeByTopic(units) {
  // 同主题去重：卡片与页面 basename 撞名时留卡片（卡片是提炼过的，页面是展开叙述）。
  // 实测「安全设计」同时有卡片版和页面版，两个都给等于让 agent 读两遍同一件事。
  const byBase = new Map();
  for (const u of units) {
    const base = u.path.split("/").pop().replace(/\.md$/, "");
    const prev = byBase.get(base);
    if (!prev) { byBase.set(base, u); continue; }
    // 卡片优先于页面；同为卡片/页面时保留 tokens 更小的（省预算）
    const prevRank = prev.kind === "card" ? 0 : 1;
    const curRank = u.kind === "card" ? 0 : 1;
    if (curRank < prevRank || (curRank === prevRank && u.tokens < prev.tokens)) byBase.set(base, u);
  }
  const kept = new Set(byBase.values());
  const dropped = units.filter((u) => !kept.has(u));
  return { kept: [...kept], dropped };
}

// 主入口
export async function prepare(targetPath, { task = "", files = [], budget: budgetInput, language = "zh" } = {}) {
  const budget = normalizeBudget(budgetInput);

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

  // 阶段 3：过滤（空壳剔除 + 同主题去重）
  const shells = candidates.filter((u) => u.isShell);
  candidates = candidates.filter((u) => !u.isShell);
  const { kept, dropped } = dedupeByTopic(candidates);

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
    indexError: moduleIndex.ok && !moduleIndex.hasExplicitIndex
      ? { code: "index_unavailable", message: "模块索引（_index.yaml）不可用，L2 模块导航已跳过" }
      : null,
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
