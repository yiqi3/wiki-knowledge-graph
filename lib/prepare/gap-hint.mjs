// lib/prepare/gap-hint.mjs —— gap 的可执行文案生成（设计文档 §6.1 / §6.2 / §7.1）
//
// hint 是 gap 唯一的可执行出口：每条状态都必须给出「agent 下一步该做什么」，
// 否则它只是噪音（§6.1 设计原则 3）。所以文案与判定分开放——
// 判定会随数据变化，文案会随产品措辞变化，混在一个文件里两者互相拖累。
//
// 措辞铁律（§6.2 表格，这是设计里最容易被写歪的一处）：
//   mapping_missing → 必须含「不代表项目没有相关知识」，结论是「去读代码」
//   not_found       → 必须含「未找到」，结论是「换个说法再试 / 问用户」
//   两者绝不能混用，否则 agent 会把「系统没建映射」误读成「项目没有这方面知识」。
//
// 每种状态一个生成函数：状态之间互斥出现，塞进一个 if 长链会让措辞互相干扰。

// 索引不可用：必须给出「怎么修」，否则 agent 只能干等（§6.2 子码表）
function indexHint(indexError) {
  const sub = indexError?.subcode || indexError?.code || "index_unavailable";
  const fix = sub === "index_permission_denied" ? "检查文件权限" : "运行 kb_index 构建/重建索引";
  return (
    `索引不可用（${sub}）：本次召回可能不完整，已降级供给可读到的部分；修复方式：${fix}。` +
    "这不代表项目只有这些知识，索引恢复后应重试。"
  );
}

// 过期：必须指到具体文件 + 指向全库检测工具（分工见 §6.2 末段，不要和 kb_check_changes 合并）
function staleHint(items) {
  const stale = items.filter((i) => i.reason === "stale_or_unverified").map((i) => i.path);
  return (
    `以下知识的依据源码比知识本身更新或无法核实，结论可能已过期：${stale.join(", ")}。` +
    "引用其中结论前请先读源码确认；全库过期检测请用 kb_check_changes。"
  );
}

// 没映射：措辞必须与 not_found 明确区分（§6.2 表格），并给出补卡建议（只建议不写卡）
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

// 预算不够：给出具体数字（提到多少能纳入哪篇），agent 才能一次调对（§6.4）
function budgetHint({ budget, usedTokens, items }) {
  const budgetItems = items.filter((i) => i.reason === "budget_exhausted");
  if (budgetItems.length === 0) return "";
  const min = budgetItems.reduce((a, b) => (b.tokens < a.tokens ? b : a));
  return (
    `本次受 maxTokens(${budget.maxTokens}) 限制，仅提供 ${usedTokens}t，omitted 中还有 ${budgetItems.length} 篇。` +
    `可提高 maxTokens 到 ${usedTokens + min.tokens} 以纳入 ${min.path}（${min.tokens}t），` +
    "或对其中任意一篇单独 kb_read_knowledge。"
  );
}

// 没找到：措辞绝不能出现「不代表」（那是 mapping_missing 的话）
function notFoundHint(notCovered) {
  return (
    "**未找到**与任务相关的知识产物。可能原因：任务描述过于模糊、知识库尚未覆盖该领域。" +
    (notCovered.length
      ? `可用 candidate_domains 中的领域名重试：${notCovered.slice(0, 5).join(", ")}。`
      : "可用更具体的 files 或 task 重试。")
  );
}

// advisory：HIGH 层不完整只警示不阻断（§7.1：阻断必须稀缺，否则 agent 会学会无视它）
function advisoryHint(highSkipped) {
  if (highSkipped.length === 0) return "";
  return (
    `【警示】HIGH 层缺 ${highSkipped.length} 篇：${highSkipped.map((u) => u.path).join(", ")}。` +
    "按层间单调规则，低层已被整层跳过；可提高 maxTokens 纳入，或单独 kb_read_knowledge 读取 omitted 中的条目。"
  );
}

export function hintOf({ reason, items, missingSources, indexError, notCovered, budget, usedTokens, highSkipped }) {
  const parts = [];
  if (reason === "index_unavailable") parts.push(indexHint(indexError));
  if (reason === "stale_or_unverified") parts.push(staleHint(items));
  if (reason === "mapping_missing") parts.push(mappingHint(missingSources));
  if (reason === "budget_exhausted") parts.push(budgetHint({ budget, usedTokens, items }));
  if (reason === "not_found") parts.push(notFoundHint(notCovered));
  // advisory 独立于 reason：即使主因是别的，HIGH 层不全也必须警示（两条并行事实）
  parts.push(advisoryHint(highSkipped));
  return parts.filter(Boolean).join(" ");
}
