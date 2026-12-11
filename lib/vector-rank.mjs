// lib/vector-rank.mjs —— 检索排序层：语料统计 + 三种算法（tfidf / bm25 / hybrid）的调度
//
// 为什么单独拆：vector.js 已 184 行，把 BM25 与 RRF 塞进去会破 240 行死线。
// 拆的边界是「从 rows 到排序结果」这一整段纯计算：本文件不打开数据库、不做 IO，
// 只认识 {path, kind, tokens} 三元组，因此单测可以构造假 rows 直接验算公式。
// 检索热路径可传入预解析的语料统计（stats）跳过重复解析，见 lib/vector-corpus-cache.mjs。
//
// 三种算法共享同一份语料统计（buildCorpus），保证 A/B 的唯一变量是排序函数本身：
//   tfidf  —— 现有实现，原样保留作为基线（审计 §7.2「保留」决策），不得删改语义
//   bm25   —— lib/vector-bm25.mjs 的公式，解决余弦对短文档的系统性偏置（§4.3）
//   hybrid —— 两套各跑一遍，再用 RRF 按排名融合（§6.6）
import { tokenize, termFreq } from "./vector-text.mjs";
import { bm25Scores, rrfFuse } from "./vector-bm25.mjs";
import { extractIdentifiers, exactScore } from "./vector-exact.mjs";

export const ALGORITHMS = ["tfidf", "bm25", "hybrid"];

// 算法参数归一化：未知值回落 tfidf。
// 不抛错是刻意的——search 是既有公开 API，多传一个字段不该让调用方整个检索失败；
// 默认值 tfidf 同时保证「不传 algorithm」与改动前行为逐位一致。
export function normalizeAlgorithm(algorithm) {
  return ALGORITHMS.includes(algorithm) ? algorithm : "tfidf";
}

// 语料统计：一次全表扫描产出三套算法共用的统计量。
//
// 性能边界（#13）：IDF 与 avgdl 都是全局量，必须全量扫；
// 但「打分」只对与查询共享 ≥1 个词项的候选进行——无共同词项的文档内积必为 0，
// 原实现在打分循环里也会 continue 跳过、不可能进 top-K，所以预筛不改变结果。
// 查询词项过泛时候选接近全库，退化为全量打分，正确性不受影响。
//
// 返回 null 的两种情况与原 rankRows 完全一致：查询无有效词项、库内无有效文档。
// stats（可选）：预解析好的全库统计，来自 lib/vector-corpus-cache.mjs。
// 传入时跳过「重新 parse 全库 tokens + 重算词频表」这段，只做候选筛选与精确匹配。
// 不传则原地计算——单测与一次性调用仍走这条，行为与优化前逐位一致。
export function buildCorpus(rows, query, stats = null) {
  const qTf = termFreq(tokenize(query)); // 查询词项 → 词频
  const qSet = new Set(qTf.keys());      // 查询词项集合，用于候选预筛
  // 精确标识符（路径/文件名/符号/配置项）与词袋是两套信号，必须分开。
  // 关键：即便 qSet 为空（如 LOAD_SERVER_CFG 被 tokenize 成 load_server_cfg，
  // 而源码里是 LoadServerCfg，词项完全不相交），只要查询里有标识符就必须继续，
  // 否则这类查询会直接返回 null——实测 total=0 的根因就在这里。
  const ids = extractIdentifiers(query);
  if (qSet.size === 0 && ids.length === 0) return null;

  const parsed = stats ? stats.parsed : parseRows(rows);
  const df = stats ? stats.df : docFreq(parsed);
  const N = stats ? stats.N : parsed.length;
  const avgdl = stats ? stats.avgdl : averageLen(parsed);
  if (N === 0) return null;

  const cands = []; // 候选：{path, kind, tf, len}，len 是文档 token 总数（BM25 的 dl）
  for (const d of parsed) {
    let shared = false;
    for (const t of qSet) { if (d.tf.has(t)) { shared = true; break; } }
    // 精确标识符命中也必须进候选：词项不相交但路径/符号匹配的情况
    // （LOAD_SERVER_CFG vs LoadServerCfg）只能靠这条路捞回来。
    const exact = ids.length > 0 ? exactScore(query, d.path, d.text) : 0;
    if (shared || exact > 0) cands.push({ path: d.path, kind: d.kind, tf: d.tf, len: d.len, exact });
  }
  return { qTf, qSet, ids, N, df, cands, avgdl };
}

// 逐行解析 tokens → 词频表。text 保留原始词项串，供精确匹配用
// （exactScore 要在正文词项里找标识符，不能只看路径）。
function parseRows(rows) {
  const out = [];
  for (const r of rows) {
    let toks;
    try { toks = JSON.parse(r.tokens); } catch (e) { continue; }
    const tf = termFreq(toks);
    let len = 0;
    for (const c of tf.values()) len += c;
    out.push({ path: r.path, kind: r.kind, tf, len, text: toks.join(" ") });
  }
  return out;
}

function docFreq(parsed) {
  const df = new Map();
  for (const d of parsed) for (const t of d.tf.keys()) df.set(t, (df.get(t) || 0) + 1);
  return df;
}

function averageLen(parsed) {
  if (parsed.length === 0) return 0;
  let total = 0;
  for (const d of parsed) total += d.len;
  return total / parsed.length;
}

// TF-IDF + 余弦（现有实现，语义一字未改，仅把语料统计挪到 buildCorpus）
// 返回值 null 的语义与原实现一致：查询权重全零 → 无有效检索。
export function rankTfidf(corpus, weight = null) {
  const { qTf, N, df, cands } = corpus;
  const idf = (t) => Math.log((N + 1) / ((df.get(t) || 0) + 1)) + 1;

  const qWeight = new Map();
  for (const [t, c] of qTf) qWeight.set(t, c * idf(t));
  const qNorm = Math.sqrt([...qWeight.values()].reduce((s, w) => s + w * w, 0));
  if (qNorm === 0) return null;

  const scored = [];
  for (const d of cands) {
    let dot = 0, dNorm2 = 0;
    for (const [t, c] of d.tf) {
      const w = c * idf(t);
      dNorm2 += w * w;
      const qw = qWeight.get(t);
      if (qw) dot += w * qw;
    }
    if (dNorm2 === 0 || dot === 0) continue;
    // 记忆权重分层：项目记忆 ×3 / 全局记忆 ×0.2，wiki/源码 ×1
    const cos = dot / (Math.sqrt(dNorm2) * qNorm);
    scored.push({ path: d.path, kind: d.kind, score: weight ? cos * weight(d.path) : cos });
  }
  scored.sort((a, b) => b.score - a.score);
  return scored;
}

// BM25：委托给 lib/vector-bm25.mjs（公式与参数说明见该文件）
export function rankBm25(corpus, weight = null) {
  return bm25Scores(corpus, corpus.qTf, { weight });
}

// 混合：两套各跑一遍，RRF 按排名融合。
// 注意融合后 score 是 RRF 分（约 1/61 量级），不再是余弦——这是 RRF 的固有性质：
// 它只用排名，天然免疫「余弦 [0,1] vs BM25 无界 vs 记忆 ×3 越界」的量纲冲突。
export function rankHybrid(corpus, weight = null) {
  const a = rankTfidf(corpus, weight) || [];
  const b = rankBm25(corpus, weight) || [];
  return rrfFuse(a, b);
}

// 精确匹配置顶：词袋分数只作同档内的次序，标识符命中优先。
//
// 为什么必须置顶而不是加权：实测 internal/filemgr/path.go 在纯 TF-IDF 下排 36/97，
// 而「搜路径/函数名/配置项」是代码场景最高频的查询——加权幅度不够就救不回来，
// 幅度过大又会把词袋结果全压掉。用「确定性命中优先、词袋分作次序」这个两段式，
// 语义清楚且不需要调参。
export function applyExactTier(scored, corpus) {
  if (!scored) return scored;
  const exactOf = new Map();
  for (const c of corpus.cands) if (c.exact > 0) exactOf.set(c.path, c.exact);
  if (exactOf.size === 0) return scored;
  return scored
    .map((s) => ({ ...s, exact: exactOf.get(s.path) || 0 }))
    .sort((a, b) => b.exact - a.exact || b.score - a.score);
}

// 并行分片用：给定「已算好的全局统计」和一批候选，只做打分。
// 不能直接复用 rankRows——IDF/avgdl 是全局量，各片自己算会得到不同分母，
// 合并后排序就错了。因此统计由主线程算一次，worker 只负责打分这一段。
export function scoreWithCorpus(corpus, docs) {
  const N = corpus.N;
  const df = new Map(corpus.df);
  const qTf = new Map(corpus.qTf);
  const idf = (t) => Math.log((N + 1) / ((df.get(t) || 0) + 1)) + 1;
  const qWeight = new Map();
  for (const [t, c] of qTf) qWeight.set(t, c * idf(t));
  const qNorm = Math.sqrt([...qWeight.values()].reduce((s, w) => s + w * w, 0));
  if (qNorm === 0) return [];
  const scored = [];
  for (const d of docs) {
    let dot = 0, dNorm2 = 0;
    for (const [t, c] of d.tf) {
      const w = c * idf(t);
      dNorm2 += w * w;
      const qw = qWeight.get(t);
      if (qw) dot += w * qw;
    }
    if (dNorm2 === 0 || dot === 0) continue;
    scored.push({ path: d.path, kind: d.kind, score: dot / (Math.sqrt(dNorm2) * qNorm) });
  }
  return scored;
}

// 统一入口：rows + 查询 → 按算法排序的全量 scored（调用方再切 topN）
export function rankRows(rows, query, algorithm = "tfidf", weight = null, stats = null) {
  const corpus = buildCorpus(rows, query, stats);
  if (!corpus) return null;
  const algo = normalizeAlgorithm(algorithm);
  let scored;
  if (algo === "bm25") scored = rankBm25(corpus, weight);
  else if (algo === "hybrid") scored = rankHybrid(corpus, weight);
  else scored = rankTfidf(corpus, weight);
  // 精确匹配在三种算法之上统一置顶，保证「换排序算法」不会改变
  // 「搜准确路径一定找得到」这个基本契约。
  return applyExactTier(scored, corpus);
}
