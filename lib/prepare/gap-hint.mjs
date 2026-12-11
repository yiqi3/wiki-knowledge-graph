// lib/prepare/gap-hint.mjs —— gap 的可执行文案生成
// hint 是 gap 唯一的可执行出口：每条状态都必须给出「agent 下一步该做什么」，否则只是噪音。
// 措辞铁律：mapping_missing 必须含「不代表项目没有相关知识」（结论是去读代码），
// not_found 必须含「未找到」（结论是换个说法再试）；两者混用会让 agent 误读。

// 索引不可用：必须给出「怎么修」，否则 agent 只能干等。
// not_initialized 与 index_unavailable 是两种完全不同的问题，修复指引相反：
// kb_index 只索引源码、不产生知识卡片，库没建时该建库而不是重建索引。
function indexHint(indexError) {
  const sub = indexError?.subcode || indexError?.code || "index_unavailable";
  if (sub === "not_initialized") {
    return (
      "该仓库没有可用的知识库（未找到卡片/页面/记忆）。"
      + "注意：kb_index 只索引源码、不产生知识产物，运行它不会让这里出现知识。"
      + "正确做法：先用 kb_write_card / kb_write_wiki 建立知识库，"
      + "或确认 targetPath 是否指向了正确的仓库根。"
    );
  }
  const fix = sub === "index_permission_denied" ? "检查文件权限" : "运行 kb_index 构建/重建索引";
  return (
    `索引不可用（${sub}）：本次召回可能不完整，已降级供给可读到的部分；修复方式：${fix}。` +
    "这不代表项目只有这些知识，索引恢复后应重试。"
  );
}

// 过期：必须指到具体文件 + 指向全库检测工具（不要和 kb_check_changes 合并）
function staleHint(items) {
  const stale = items.filter((i) => i.reason === "stale_or_unverified").map((i) => i.path);
  return (
    `以下知识的依据源码比知识本身更新或无法核实，结论可能已过期：${stale.join(", ")}。` +
    "引用其中结论前请先读源码确认；全库过期检测请用 kb_check_changes。"
  );
}

// 没映射：措辞必须与 not_found 明确区分，并给出补卡建议（只建议不写卡）
function mappingHint(missingSources) {
  const files = missingSources.map((m) => m.path);
  const text =
    `以下源码文件未被任何知识产物引用（当前知识库源码覆盖率 45.7%）：${files.join(", ")}。` +
    "这**不代表**项目没有相关知识，只代表系统没建立映射。请直接读源码取证。";
  const modules = [...new Set(missingSources.filter((m) => m.suggestedModule).map((m) => m.suggestedModule))];
  return modules.length
    ? `${text} 可考虑为这些文件补卡（模块：${modules.join(", ")}），补卡后映射会自动建立。`
    : text;
}

// 预算不够：给出具体数字（提到多少能纳入哪篇），agent 才能一次调对。
// 必须指出真正卡住的那个约束，否则建议会让人原地打转（提了预算仍然进不来）。
// 三个约束各自独立，必须分别判断：
//   maxItems —— 篇数上限，与单篇大小无关
//   maxItemTokens —— 单篇上限，超了整篇不给（不截断）
//   maxTokens —— 总量上限
// 优先级：先看单篇是否就超了（那是硬墙），再看篇数，最后才是总量。
function budgetHint({ budget, usedTokens, items }) {
  const budgetItems = items.filter((i) => i.reason === "budget_exhausted");
  if (budgetItems.length === 0) return "";

  const tooLarge = budgetItems.filter((i) => (i.tokens ?? 0) > budget.maxItemTokens);
  const fits = budgetItems.filter((i) => (i.tokens ?? 0) <= budget.maxItemTokens);
  const parts = [];

  // ① 单篇超 maxItemTokens：这是硬墙，提 maxTokens 没用
  if (tooLarge.length > 0) {
    const biggest = tooLarge.reduce((a, b) => ((b.tokens ?? 0) > (a.tokens ?? 0) ? b : a));
    parts.push(
      `有 ${tooLarge.length} 篇单篇就超过 maxItemTokens(${budget.maxItemTokens})，提高 maxTokens 无法纳入` +
      `（例如 ${biggest.path} 有 ${biggest.tokens}t）。` +
      `要么把 maxItemTokens 提到至少 ${biggest.tokens}，要么单独 kb_read_knowledge 读取。`
    );
  }

  // ② 篇数已满：提 maxTokens 也解决不了
  const atItemCap = (items.filter((i) => i.reason === "max_items").length > 0)
    || usedTokens === 0 && budgetItems.length > 0 && budget.maxItems <= 0;
  if (atItemCap) {
    parts.push(
      `同时 maxItems(${budget.maxItems}) 已满，还需要一并提高 maxItems 才能纳入更多篇。`
    );
  }

  // ③ 只在有「装得下但总量不够」的条目时，才给 maxTokens 建议
  if (fits.length > 0) {
    const min = fits.reduce((a, b) => (b.tokens < a.tokens ? b : a));
    parts.push(
      `本次受 maxTokens(${budget.maxTokens}) 限制，仅提供 ${usedTokens}t。` +
      `可提高 maxTokens 到 ${usedTokens + min.tokens} 以纳入 ${min.path}（${min.tokens}t）。`
    );
  }

  if (parts.length === 0) {
    parts.push(`omitted 中还有 ${budgetItems.length} 篇受预算限制未提供，可单独 kb_read_knowledge 读取。`);
  } else {
    parts.push("或对其中任意一篇单独 kb_read_knowledge。");
  }
  return parts.join("");
}

// 没找到：措辞绝不能出现「不代表」（那是 mapping_missing 的话）
function notFoundHint(notCovered) {
  return (
    "**未找到**与任务相关的知识产物。可能原因：任务描述过于模糊、知识库尚未覆盖该领域。" +
    // 措辞必须指向真正含有清单的字段：顶层 candidateDomains 只在「零候选」时才填充，
    // 真正的领域清单在 gap.notCoveredDomains，指到空数组等于让人无从下手。
    (notCovered.length
      ? `可用 gap.notCoveredDomains 中的领域名重试：${notCovered.slice(0, 5).join(", ")}。`
      : "可用更具体的 files 或 task 重试。")
  );
}

// advisory：HIGH 层不完整只警示不阻断（阻断必须稀缺，否则 agent 会学会无视它）
function advisoryHint(highSkipped) {
  if (highSkipped.length === 0) return "";
  return (
    `【警示】HIGH 层缺 ${highSkipped.length} 篇：${highSkipped.map((u) => u.path).join(", ")}。` +
    "按层间单调规则，低层已被整层跳过；可提高 maxTokens 纳入，或单独 kb_read_knowledge 读取 omitted 中的条目。"
  );
}

export function hintOf({ reason, items, missingSources, indexError, notCovered, budget, usedTokens, highSkipped }) {
  const parts = [];
  if (reason === "not_initialized") parts.push(indexHint({ code: "not_initialized" }));
  if (reason === "index_unavailable") parts.push(indexHint(indexError));
  if (reason === "stale_or_unverified") parts.push(staleHint(items));
  if (reason === "mapping_missing") parts.push(mappingHint(missingSources));
  if (reason === "budget_exhausted") parts.push(budgetHint({ budget, usedTokens, items }));
  if (reason === "not_found") parts.push(notFoundHint(notCovered));
  // advisory 独立于 reason：即使主因是别的，HIGH 层不全也必须警示（两条并行事实）
  parts.push(advisoryHint(highSkipped));
  return parts.filter(Boolean).join(" ");
}
