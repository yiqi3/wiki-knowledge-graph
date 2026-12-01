// lib/prepare/full-inject.mjs —— 小项目全量注入：知识库足够小就整篇给出，不做检索
//
// 为什么需要：RAG 不是免费的。当知识库总量远小于上下文预算时，
// 检索反而引入两个风险——召回不全（漏掉本该给的）与排序噪声（给了不相关的）。
// 直接全量注入没有这两个问题，且省掉一次检索调用。
//
// 门槛由 lib/context-tier.mjs 决定（上游窗口的 30%），**不是**照搬 Anthropic 的 20 万：
// 用户实测上游模型可能只支持 12 万窗口，照搬会直接超限。
//
// 关键约束：全量注入只在「确实装得下」时发生，且必须如实报告用了哪条路径。
// 装不下却硬塞，会让请求超限失败——比检索不到更糟。
import fs from "fs/promises";
import fg from "fast-glob";
import { decideTier, estimateTokens } from "../context-tier.mjs";

// 读取知识产物正文（卡片/页面/记忆），按路径排序保证输出稳定
async function loadKnowledgeDocs(targetPath) {
  const wikiRoot = targetPath + "/wiki";
  let files = [];
  try {
    files = await fg(["knowledge/**/*.md", "zh/content/**/*.md", "en/content/**/*.md", "memory/**/*.md"], {
      cwd: wikiRoot, onlyFiles: true, unique: true,
    });
  } catch (e) { return []; }
  files.sort();
  const out = [];
  for (const f of files) {
    try {
      const text = await fs.readFile(wikiRoot + "/" + f, "utf8");
      out.push({ path: f, text, tokens: estimateTokens(text) });
    } catch (e) { /* 读失败跳过 */ }
  }
  return out;
}

// 主入口：返回 null 表示「不适用全量注入」（装不下，或没有知识），调用方继续走检索。
// 返回对象时，docs 已按 token 预算裁剪——宁可少给也不要超限。
export async function tryFullInject(targetPath) {
  const tier = await decideTier(targetPath);
  if (tier.mode !== "full") return null;
  const docs = await loadKnowledgeDocs(targetPath);
  if (docs.length === 0) return null; // 没有知识产物，全量注入无意义

  // 二次校验：实际读取的 token 可能比估算略多（估算基于正则，边界情况会偏小）。
  // 超预算就裁剪到预算内，并如实标记被省略的部分。
  const kept = [];
  let used = 0;
  const omitted = [];
  for (const d of docs) {
    if (used + d.tokens <= tier.budget) {
      kept.push(d);
      used += d.tokens;
    } else {
      omitted.push({ path: d.path, tokens: d.tokens, reason: "budget_exhausted" });
    }
  }
  return {
    tier,
    provided: kept.map((d) => ({ path: d.path, tokens: d.tokens, text: d.text })),
    omitted,
    usedTokens: used,
    // 必须透出：调用方要知道「这次是整篇给的，不是检索出来的」
    mode: "full_inject",
    reason: tier.reason,
  };
}
