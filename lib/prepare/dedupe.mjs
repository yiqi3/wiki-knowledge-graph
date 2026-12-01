// lib/prepare/dedupe.mjs —— 同主题去重
//
// 从 index.mjs 拆出（原文件 298 行超 240 死线）。拆的边界是「同主题判定」这一整块：
// 它只认 {path, moduleName, kind, sourceFiles, tokens, score}，不碰预算、不碰 gap，
// 因此可以独立测试（test/prepare-dedupe.test.mjs 直接覆盖）。
//
// 「同一主题」有两类，判据不同：
//   ① 同模块同名：knowledge/{lang}/<模块>/概述.md 与另一同模块同名文件
//   ② 跨形态同名：卡片 knowledge/zh/<模块>/安全设计.md
//      与页面 zh/content/安全/安全设计.md
//
// 早期实现只按 basename 做键，把 12 个模块的 概述/架构设计/技术栈/编码规范
// 各只剩 1 篇——实测 yiqi-panel 的 66 个单元里 45 个（68.2%）永久不可见，
// 且淘汰依据是「tokens 更小」（不看 score/level），出现高分被低分挤掉的倒挂。
// 这直接违反任务书底线：「绝不能为了节省上下文而静默丢弃与当前任务有关的重要知识」。

function topicKeyOf(u) {
  const segs = u.path.split("/");
  const base = segs[segs.length - 1].replace(/\.md$/, "");
  const moduleKey = u.moduleName || (segs.length >= 2 ? segs[segs.length - 2] : "");
  return moduleKey + "\u0000" + base;
}

// 两条候选是否讲同一件事（用于跨形态去重的「安全」判据）
//
// 判据是「页面引用的源码**大部分**被卡片覆盖」，不是「全部覆盖」。
// 早期写 every() 太严：实测「安全设计」卡片（40 行提炼版）与页面（72 行展开版）
// 讲的是同一件事，但页面多引用了一个 docs/SECURITY_DESIGN.md，
// every() 就为 false → 两张同名文件同时进供给，去重完全没生效。
//
// 阈值 0.6：页面通常比卡片多引 1~2 个源文件（设计文档、示例），
// 但主体覆盖关系不变。低于 0.6 说明页面讲的确实是另一块东西，不能去重。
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
      //
      // 权衡过两种做法：
      //   a) 按 score 留（页面 0.740 > 卡片 0.444 时留页面）
      //   b) 一律留卡片（当前做法）
      // 选 b，因为 tier 是由 category 决定的**稳定**属性（安全/外部集成/错误处理 = HIGH），
      // 而 score 是单次查询的偶然值。按 score 留会导致「问安全设计时安全约定变成 NORMAL」，
      // 进而被低层挤掉——用一次查询的噪声去改写知识的优先级，代价比「这页更贴题」的收益大。
      // 卡片本身是提炼版，信息密度也更高。
      dropSet.add(pg.path);
    }
  }
  const dropped = kept.filter((u) => dropSet.has(u.path));
  kept = kept.filter((u) => !dropSet.has(u.path));

  // 记录被谁取代，供 gap 追溯（P1-DESIGN §4.2 的 D3 要求 superseded_by 可追溯）
  const supersededBy = new Map();
  for (const d of dropped) {
    const base = d.path.split("/").pop().replace(/\.md$/, "");
    const group = byBase.get(base) || [];
    const card = group.find((u) => u.kind === "card" && !dropSet.has(u.path));
    if (card) supersededBy.set(d.path, card.path);
  }
  return { kept, dropped, supersededBy };
}
