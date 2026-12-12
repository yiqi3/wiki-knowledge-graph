// lib/vector-semantic.mjs —— 语义检索增强：指纹提取、向量融合打分、相关度下限
//
// 为什么单独成文件：这段逻辑在 vector.js 里一度让该文件涨到 406 行（远超 240 死线），
// 且与「索引维护 / 检索编排」两类职责无关。抽出来后两边各自可独立测试。
//
// 设计上最重要的一条（踩过坑）：**词袋负责相关性判定，语义只负责召回内排序**。
//
//   错误做法：语义分与词袋分融合后，再用统一阈值过滤。
//     实测后果：bge 对长文档的余弦天然偏高（不相关文档也到 0.4~0.64），
//     「量子计算模块怎么实现的」这种完全不相关的查询也能通过阈值，
//     回归 test/prepare-relevance（应 0 条变 1 条），违反「不得假装掌握」。
//
//   正确做法：先按词袋下限过滤出存活集，再在存活集内用语义分重排。
//     语义不拥有否决权（不能踢掉词袋认为相关的），也不拥有独立召回首权。
import { getEmbedder } from "../embedding.js";
import { decodeVec } from "./vector-codec.mjs";

// 语义与词袋的融合权重。
// 0.6 语义 / 0.4 词袋：纯词袋搜不到同义词（已确认的缺陷），故语义权重更高；
// 但语义对精确标识符不敏感（函数名/配置键），保留 0.4 给词袋，
// 配合精确认命置顶，代码场景最高频的「搜函数名」不会被稀释。
export const SEMANTIC_WEIGHT = 0.6;
export const LEXICAL_WEIGHT = 0.4;

// 相对相关度下限：保留至少相当于最强命中 15% 的条目。
// 不用绝对值的原因：不同查询绝对分差异极大（标识符 0.6+，模糊中文 0.1），
// 固定阈值必然一边误杀一边漏放。
// 精确命中（exact>0）永不剔除：那是确定性证据，分数低只说明 chunk 短。
const RELATIVE_SCORE_FLOOR = 0.15;

export function applyScoreFloor(scored, topN) {
  if (!scored || scored.length === 0) return { kept: [], dropped: 0 };
  const window = scored.slice(0, topN);
  const best = window[0]?.score || 0;
  if (best <= 0) return { kept: window, dropped: 0 };
  const floor = best * RELATIVE_SCORE_FLOOR;
  const kept = window.filter((h) => h.exact > 0 || h.score >= floor);
  return { kept, dropped: window.length - kept.length };
}

// 语义指纹：把文件压成「路径 + 标题 + 首段」的高密度摘要（约 300 字符）。
//
// 为什么不能直接截正文前 2000 字符：实测长文档与短查询的余弦会挤在
// 0.34~0.43 的窄带里，相关与不相关几乎无法区分；而短对区分度很好
// （相关 0.32~0.47，不相关 0.15~0.20）。所以指纹必须短且代表性。
// 保留路径的原因：路径含模块名与文件名，是代码场景最强的语义信号之一。
export function fingerprint(rel, raw) {
  const lines = String(raw).split("\n");
  const heads = [];
  for (const l of lines) {
    if (/^#{1,3}\s+/.test(l)) heads.push(l.replace(/^#+\s*/, "").trim());
    if (heads.length >= 3) break;
  }
  let body = "";
  let started = false;
  for (const l of lines) {
    const t = l.trim();
    if (!t || /^#{1,3}\s+/.test(t) || t.startsWith("---")) { if (started) break; continue; }
    started = true;
    body += t + " ";
    if (body.length > 180) break;
  }
  return `${rel} ${heads.join(" ")} ${body}`.slice(0, 300).trim();
}

// 把语义余弦分混进已通过词袋过滤的存活集，只做重排。
// 返回 null 表示无法融合（无 embedder / 库中无向量 / 查询向量为空），调用方保持原结果。
export async function mixSemantic(scored, rows, query) {
  try {
    const e = await getEmbedder();
    if (!e) return null;
    const vecByPath = new Map();
    // 向量有两种存储形态（新的 float32 BLOB / 老库的 JSON 文本），解码统一交给 codec；
    // 坏向量跳过而不是抛错：语义是增强，不能让它把整次检索带崩。
    for (const r of rows) {
      const v = decodeVec(r.vec);
      if (v) vecByPath.set(r.path, v);
    }
    if (vecByPath.size === 0) return null;
    // 向量不齐就整次不融合，绝不「部分融合」。缺向量的条目只能拿到词袋分（上限 0.4），
    // 有向量的能到 1.0，部分融合会把它们系统性挤出前几名：实测 hitRate 0.9 → 0.1，
    // 而「语义确实改变了排序」那条测试仍然通过，现象看起来像检索质量退化。
    // 要么全部按语义重排，要么整次退回纯词袋——中间态比两端都坏。
    if (vecByPath.size < scored.length) return null;
    const qv = (await e.embed([String(query)]))[0];
    if (!qv || !qv.length) return null;

    // 词袋分归一化到 [0,1]：原分数可能是余弦（可负）或 RRF（1/61 量级），
    // 不归一化就直接加权会让语义分完全主导，等于关掉词袋通道。
    const maxLex = scored.reduce((m, s) => Math.max(m, s.score), 0) || 1;
    const minLex = scored.reduce((m, s) => Math.min(m, s.score), 0);
    const span = maxLex - minLex || 1;

    const out = scored.map((s) => {
      const v = vecByPath.get(s.path);
      const lex = (s.score - minLex) / span;
      // 兜底：上面已保证向量齐全，正常不会走到这里；真走到只保留词袋贡献，不无故踢掉
      if (!v) return { ...s, score: lex * LEXICAL_WEIGHT };
      let dot = 0;
      const n = Math.min(v.length, qv.length);
      for (let i = 0; i < n; i++) dot += v[i] * qv[i];
      const sem = Math.max(0, dot);
      return { ...s, score: sem * SEMANTIC_WEIGHT + lex * LEXICAL_WEIGHT, semantic: +sem.toFixed(4) };
    });
    // 精确命中仍置顶：标识符/路径字面命中是确定性证据，不能被语义分淹没
    out.sort((a, b) => (b.exact || 0) - (a.exact || 0) || b.score - a.score);
    return { scored: out };
  } catch (err) {
    console.error(`[embedding] 语义融合失败，降级纯词袋：${err.message}`);
    return null;
  }
}
