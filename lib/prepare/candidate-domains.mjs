// lib/prepare/candidate-domains.mjs —— L5：无法确定时返回候选领域地图
// 「空结果 + 领域列表」= 我不知道你指哪个，但这是地图；
// 「空结果 + 空 gap」= 谎称项目没这方面知识（系统根本不知道有没有），绝不能出现。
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