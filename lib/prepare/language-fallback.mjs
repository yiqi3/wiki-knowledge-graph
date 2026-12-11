// lib/prepare/language-fallback.mjs —— 指定语言知识库为空时的降级返回
// 判据只看「卡片 + 页面」，不能看记忆：记忆语言无关、任何语言下都会加载，
// 用它判断会让「en 只有记忆」被误判成「en 有知识」，于是空结果却不提示语言问题。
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
    // 语言缺失同样属于「知识库没建好」，必须给漂移提示，
    // 否则这条提前返回路径会让 agent 收不到任何建库信号。
    drift: null,
  };
}
