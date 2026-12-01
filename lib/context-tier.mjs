// lib/context-tier.mjs —— 上下文分级：判断该走「全量注入」还是「RAG 检索」
//
// 这个模块回答一个被上游限制推翻的问题：「多大算小项目？」
//
// 不能照搬 Anthropic 的 20 万 token 门槛。理由：
//   1. 上游模型上下文上限不一（用户实测有只支持 12 万的），20 万可能直接超限
//   2. 全量注入要和「对话历史 + 系统提示 + 工具返回」共享同一个窗口，
//      知识库全塞进去会挤掉对话本身，反而更笨
//   3. 实测本项目自身：145 个文件、29.5 万 token —— 一个中等仓库就远超门槛，
//      说明「小项目」比直觉中少得多
//
// 因此阈值按「上游窗口的 30%」动态计算：
//   12 万窗口 → 3.6 万 token 以内才全量注入
//   剩余 70% 留给对话历史与工具往返，这是全量注入能成立的前提
//
// 中文 token 估算：1 个汉字 ≈ 1 token，ASCII 约 4 字符 ≈ 1 token。
// 这是保守估计（偏大），宁可不全量注入也不要超限。
import fs from "fs/promises";
import fg from "fast-glob";

// 上游模型上下文窗口。可用 WIKI_CTX_LIMIT 覆盖（如 120000 / 200000）。
export const DEFAULT_CTX_LIMIT = 120000;
// 全量注入最多占窗口的 30%：其余留给对话历史、系统提示、工具返回。
export const INJECT_RATIO = 0.3;

export function contextLimit() {
  const v = Number(process.env.WIKI_CTX_LIMIT);
  return Number.isFinite(v) && v > 0 ? v : DEFAULT_CTX_LIMIT;
}

export function injectBudget() {
  return Math.floor(contextLimit() * INJECT_RATIO);
}

// 中文为主的 token 估算（保守）
const CJK_RE = /[\u4e00-\u9fff]/g;
export function estimateTokens(text) {
  const s = String(text || "");
  if (!s) return 0;
  const cjk = (s.match(CJK_RE) || []).length;
  const rest = s.length - cjk;
  // 必须向上取整（Math.ceil），不能用 round。
  // 原因：这是「能不能装下」的判断，低估会导致实际请求超限失败——
  // 比多估一点（浪费预算）危险得多。实测「登录 auth」若用 round 只得 3，
  // 而真实 tokenize 结果通常是 4~5。
  return Math.ceil(cjk + rest / 4);
}

// 估算知识库总量：只算知识产物（卡片/页面/记忆），不算源码。
// 全量注入的语义是「把知识塞给模型」，源码太多且噪音大，不在此列。
export async function estimateKnowledgeTokens(targetPath) {
  const wikiRoot = targetPath + "/wiki";
  let files = [];
  try {
    files = await fg(["knowledge/**/*.md", "zh/content/**/*.md", "en/content/**/*.md", "memory/**/*.md"], {
      cwd: wikiRoot, onlyFiles: true, unique: true,
    });
  } catch (e) { files = []; }
  let tokens = 0;
  for (const f of files) {
    try {
      const t = await fs.readFile(wikiRoot + "/" + f, "utf8");
      tokens += estimateTokens(t);
    } catch (e) { /* 读失败跳过 */ }
  }
  return { files: files.length, tokens };
}

// 分级结论：
//   full —— 全量注入（知识库总量在预算内）
//   rag  —— 走检索（超出预算）
// 返回值必须带依据数字，否则调用方无法判断「为什么走这条路」。
export async function decideTier(targetPath) {
  const { files, tokens } = await estimateKnowledgeTokens(targetPath);
  const budget = injectBudget();
  const limit = contextLimit();
  const pct = Math.round(INJECT_RATIO * 100);
  return {
    mode: tokens <= budget ? "full" : "rag",
    knowledgeTokens: tokens,
    knowledgeFiles: files,
    budget,
    ctxLimit: limit,
    reason: tokens <= budget
      ? "知识库 " + tokens + " token <= 预算 " + budget + "（上游窗口 " + limit + " 的 " + pct + "%），可全量注入"
      : "知识库 " + tokens + " token > 预算 " + budget + "（上游窗口 " + limit + " 的 " + pct + "%），走检索",
  };
}
