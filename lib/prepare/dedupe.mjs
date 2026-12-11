// lib/prepare/dedupe.mjs —— 同主题去重
// 「同一主题」两类判据不同：① 同模块同名；② 跨形态同名（卡片 vs 页面）。
// 键必须带模块目录，只按 basename 做键会让各模块的概述/架构设计互相顶掉。

function topicKeyOf(u) {
  const segs = u.path.split("/");
  const base = segs[segs.length - 1].replace(/\.md$/, "");
  const moduleKey = u.moduleName || (segs.length >= 2 ? segs[segs.length - 2] : "");
  return moduleKey + "\u0000" + base;
}

// 两条候选是否讲同一件事（跨形态去重的安全判据）
// 判据是「页面引用的源码大部分被卡片覆盖」，不是全部——写 every() 太严，
// 页面多引一个设计文档就为 false，两张同名文件会同时进供给，去重完全失效。
// 阈值 0.6：页面通常比卡片多引 1~2 个源文件，低于 0.6 说明讲的确实是另一块东西。
const FORM_DUP_COVERAGE = 0.6;

function sameTopicAcrossForms(card, page) {
  const cardSrc = new Set(card.sourceFiles || []);
  const pgSrc = page.sourceFiles || [];
  if (cardSrc.size === 0 || pgSrc.length === 0) return false;
  const covered = pgSrc.filter((s) => cardSrc.has(s)).length;
  return covered / pgSrc.length >= FORM_DUP_COVERAGE;
}

function pickBetter(a, b) {
  const rank = (u) => (u.kind === "card" ? 0 : u.kind === "page" ? 1 : 2);
  const ra = rank(a), rb = rank(b);
  if (ra !== rb) return ra < rb ? a : b;
  const sa = a.score ?? 0, sb = b.score ?? 0;
  if (sa !== sb) return sa > sb ? a : b;
  return a.tokens <= b.tokens ? a : b;
}

export function dedupeByTopic(units) {
  // 阶段 1：同模块同名只留一个
  const byTopic = new Map();
  for (const u of units) {
    const k = topicKeyOf(u);
    const prev = byTopic.get(k);
    byTopic.set(k, prev ? pickBetter(prev, u) : u);
  }
  let kept = [...byTopic.values()];

  // 阶段 2：跨形态同名（卡片 vs 页面）。只在两者讲同一主题时才去重——
  // 否则页面可能讲的是另一件事（比如「安全设计」卡片讲编码约定、页面讲部署加固）。
  const byBase = new Map();
  for (const u of kept) {
    const base = u.path.split("/").pop().replace(/\.md$/, "");
    if (!byBase.has(base)) byBase.set(base, []);
    byBase.get(base).push(u);
  }
  const dropSet = new Set();
  for (const group of byBase.values()) {
    if (group.length < 2) continue;
    const cards = group.filter((u) => u.kind === "card");
    const pages = group.filter((u) => u.kind === "page");
    if (cards.length === 0 || pages.length === 0) continue;
    for (const pg of pages) {
      const dup = cards.filter((c) => sameTopicAcrossForms(c, pg));
      if (dup.length === 0) continue;
      // 留卡片，不留页面——即便页面这次 score 更高。
      // tier 由 category 决定、是稳定属性，score 只是单次查询的偶然值；
      // 按 score 留会让「问安全设计时安全约定变 NORMAL」，被低层挤掉。
      dropSet.add(pg.path);
    }
  }
  const dropped = kept.filter((u) => dropSet.has(u.path));
  kept = kept.filter((u) => !dropSet.has(u.path));

  // 记录被谁取代，供 gap 追溯 superseded_by，不能静默丢弃
  const supersededBy = new Map();
  for (const d of dropped) {
    const base = d.path.split("/").pop().replace(/\.md$/, "");
    const group = byBase.get(base) || [];
    const card = group.find((u) => u.kind === "card" && !dropSet.has(u.path));
    if (card) supersededBy.set(d.path, card.path);
  }
  return { kept, dropped, supersededBy };
}
