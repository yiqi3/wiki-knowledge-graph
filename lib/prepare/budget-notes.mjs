// lib/prepare/budget-notes.mjs —— 把「预算分配结果」翻译成调用方能执行的说明
//
// 为什么单独一个文件：§5.6 的结论是「预算机制没有解释就等于静默丢知识」——
// 这里每一句都要落到 agent 的下一步动作（加预算 / 单独 kb_read_knowledge），
// 与 allocate 的算法本身是两件不同的职责（一个决定给什么，一个解释为什么）。
//
// 文案铁律（§5.6）：maxTokens 先卡住时必须写出「仅提供 N/M 篇，omitted 中还有 K 篇」。
// 少了这句，agent 会以为知识库只有这么点，预算机制就等于静默丢知识。

export function pct(used, max) {
  if (!max) return "0.0%";
  return `${((used / max) * 100).toFixed(1)}%`;
}

export function minTokens(group) {
  if (!Array.isArray(group) || group.length === 0) return 0;
  return group.reduce((m, u) => {
    const t = Number(u?.tokens) > 0 ? Number(u.tokens) : 0;
    return t < m ? t : m;
  }, Infinity);
}

function tokensOf(u) {
  const t = Number(u?.tokens);
  return Number.isFinite(t) && t > 0 ? t : 0;
}

// 「还能提到多少」比只说「不够」有用：算出刚好纳入下一篇的预算，agent 才能一次调对
// （§6.4 的 hint 就是这么写的：「提到 2279 可纳入配置系统概述(489t)」）。
//
// 必须优先看 partial 层（层内有遗漏），不能只看 skipped 层（整层被熔断）：
// 真实数据下熔断的根源是 NORMAL 层不完整，LOW 层只是级联结果。
// 若只报 LOW 层的最小篇（183t 技术栈），agent 会去补最不重要的那篇，而 NORMAL 的核心文档仍缺。
function upgradeHint(tierStatus, usedTokens) {
  let fallback = "";
  for (const tier of Object.keys(tierStatus)) {
    const st = tierStatus[tier];
    if (!st || st.skipped.length === 0) continue;
    // 取填充顺序里第一个被跳过的：它就是「再加一点预算就能拿到」的那篇
    const next = st.skipped[0].unit;
    const msg =
      `把 maxTokens 提到 ${usedTokens + tokensOf(next)} 可纳入 ${next.path}` +
      `（${tokensOf(next)}t），从而解除 ${tier} 层的熔断`;
    if (st.state === "partial") return msg;
    if (!fallback) fallback = msg;
  }
  return fallback;
}

export function budgetNotes({ budget, provided, omitted, usedTokens, status, tierStatus, highMin }) {
  const notes = [];
  const tokenSkipped = omitted.filter((o) => o.reason === "max_tokens");
  const itemSkipped = omitted.filter((o) => o.reason === "max_items");
  const tooLarge = omitted.filter((o) => o.reason === "item_too_large");
  const usage = `${usedTokens}t，已用 ${pct(usedTokens, budget.maxTokens)}`;

  if (tokenSkipped.length > 0) {
    const up = upgradeHint(tierStatus, usedTokens);
    notes.push(
      `本次受 maxTokens(${budget.maxTokens}) 限制，仅提供 ${provided.length}/${budget.maxItems} 篇（${usage}），` +
        `omitted 中还有 ${omitted.length} 篇${up ? "；" + up : ""}；也可用 kb_read_knowledge 单独读取其中任意一篇`,
    );
  }
  if (itemSkipped.length > 0) {
    notes.push(
      `本次受 maxItems(${budget.maxItems}) 限制，仅提供 ${provided.length} 篇（${usage}），` +
        `omitted 中还有 ${omitted.length} 篇未超 maxTokens，提高 maxItems 即可纳入`,
    );
  }
  if (tooLarge.length > 0) {
    notes.push(
      `${tooLarge.length} 篇超过 maxItemTokens(${budget.maxItemTokens})，整篇未提供（不截断）：` +
        `${tooLarge.map((o) => o.path).join(", ")}；请用 kb_read_knowledge 单独读取，或调高该上限`,
    );
  }
  if (status === "budget_too_small") {
    const hmin = Number.isFinite(highMin) && highMin > 0 ? highMin : 0;
    notes.push(
      `预算不足：maxTokens(${budget.maxTokens}) 装不下任何可用单元` +
        `${hmin ? `（HIGH 层最小单元 ${hmin}t）` : ""}；` +
        "不降级到低层供给——给了低层会让调用方误以为已拿到核心知识，请提高 maxTokens 或直接读文件",
    );
  }
  return notes;
}
