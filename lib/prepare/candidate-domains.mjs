// lib/prepare/candidate-domains.mjs —— L5：无法确定时返回候选领域地图
//
// 为什么这不是「失败」：
//   「空结果 + 领域列表」= 我不知道你指哪个，但这是我能提供的地图；
//   「空结果 + 空 gap」= 项目没有这方面知识 —— 后者是谎言，因为系统根本不知道有没有。
// 这是 docs/ARCH-REVIEW.md §三修正 2 的直接推论，也是 AGENTS.md §2.6
// 「检索无结果 ≠ 项目不存在相关知识」的机制化落地。
//
// 从 candidates.mjs 拆出（原文件 241 行超 240 死线）。L5 是「兜底表达」，
// 与 L1~L4 的「候选发现」职责不同，独立成文件后两边都不必再挤。
// 「空结果 + 领域列表」= 我不知道你指哪个，但这是地图；
// 「空结果 + 空 gap」= 项目没有这方面知识——后者是谎言，因为系统根本不知道有没有。
export function buildCandidateDomains(moduleIndex, units) {
  const out = [];
  for (const [name, mod] of moduleIndex.modules) {
    const cards = units.filter((u) => u.kind === "card" && u.moduleName === name);
    if (cards.length === 0) continue;
    out.push({
      module: name,
      title: mod.title || name,
      cards: cards.length,
      tokens: cards.reduce((s, c) => s + c.tokens, 0),
    });
  }
  return out.sort((a, b) => b.cards - a.cards);
}