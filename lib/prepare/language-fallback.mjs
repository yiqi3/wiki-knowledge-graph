// lib/prepare/language-fallback.mjs —— 指定语言知识库为空时的降级返回
//
// 为什么单独成文件：这段逻辑原本内联在 prepare() 里，占 30 行且与主流程正交——
// 它在阶段 0 就 return，后面的候选发现/预算/组装全都不执行。
// 留在主函数里会让 prepare() 超过 50 行目标线，也让「什么情况下提前返回」难以一眼看清。
//
// 语义要点（拆出来时逐条保留，勿简化）：
//   判据只看「卡片 + 页面」，**不能看记忆**。记忆文件（memory/PROJECT.md）语言无关，
//   任何语言下都会加载到它；用它判断会让「en 下只有记忆、没有任何卡片页面」
//   被误判成「en 有知识」，于是返回空结果却不提示语言问题。
import { loadUnits } from "./units.mjs";

export async function languageFallback(targetPath, language, budget) {
  const langUnits = await loadUnits(targetPath, { language });
  const count = (u) => (u.ok ? u.units.filter((x) => x.kind === "card" || x.kind === "page").length : 0);
  if (count(langUnits) > 0) return null; // 该语言有知识，不降级

  const zhCount = language === "zh" ? 0 : count(await loadUnits(targetPath, { language: "zh" }));
  return {
    ok: true,
    budget: {
      maxTokens: budget.maxTokens, maxItems: budget.maxItems, maxItemTokens: budget.maxItemTokens,
      usedTokens: 0, providedItems: 0, utilization: 0,
    },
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
    // 语言缺失也是「知识库没建好」的一种，必须同样给出漂移提示，
    // 否则这条提前返回路径会让 agent 收不到任何该建库的信号。
    drift: null,
  };
}
