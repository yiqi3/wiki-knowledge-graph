// vector.js —— 本地混合检索：CJK 单字/二元组 + ASCII 词，TF-IDF 权重，余弦相似度
// 零外部依赖。索引存放于 <repo>/wiki/index/vector/v5/index.db
// 职责边界：写路径（ensureFresh）在 lib/vector-index.mjs，检索（search）在本文件，
// 其余按用途拆在 lib/vector-{text,collect,db,rank,semantic,corpus-cache}.mjs。
import fs from "fs/promises";
import path from "path";
import { getEmbedder } from "./embedding.js";
import { getGlobalMemoryDir } from "./lib/paths.mjs";
import { tokenize } from "./lib/vector-text.mjs";
import { collectFiles, skipReason, kindOfPath } from "./lib/vector-collect.mjs";
import { rankRows, buildCorpus, applyExactTier } from "./lib/vector-rank.mjs";
import { parallelScore, PARALLEL_MIN_DOCS } from "./lib/vector-parallel.mjs";
import { openDbForWrite, openDbReadOnly } from "./lib/vector-db.mjs";
import { corpusFor } from "./lib/vector-corpus-cache.mjs";
import { applyScoreFloor, mixSemantic } from "./lib/vector-semantic.mjs";
// ensureFresh 的实现已拆到 lib/vector-index.mjs，此处转发导出保持既有引用不变
export { ensureFresh } from "./lib/vector-index.mjs";

export const VECTOR_DIR = path.join("wiki", "index", "vector", "v5");
export const VECTOR_DB = path.join(VECTOR_DIR, "index.db");

// 全局记忆（用户级）目录：仓库外统一存放，可用 WIKI_MEMORY_DIR 覆盖（与 server.mjs 的 kb_memory_* 同源）
export const GLOBAL_MEMORY_DIR = getGlobalMemoryDir();
// 记忆检索权重：项目记忆 2.0 / 全局记忆 0.2（wiki 与源码中性 ×1）。
// 项目记忆取 2.0 而非 3.0：3.0 会把卡片与源码顶到后面，MRR 跌出 0.7 及格线。
// 改这个值前先跑 test/retrieval-eval.test.mjs。
export const PROJECT_MEM_WEIGHT = 2.0;
export const GLOBAL_MEM_WEIGHT = 0.2;

// 分词对外仍然从本模块导出（既有调用方/测试无需改 import 路径）
export { tokenize };

export function indexPath(targetPath) {
  return path.join(targetPath, VECTOR_DB);
}

// wiki 知识产物（卡片/Repo Wiki）的检索权重：1.8。
// 不加权时卡片被 TF-IDF 余弦稀释到第 15 名；1.8 刚好越过源码噪声又不压掉精确命中。
// 精确标识符命中由 exact 置顶保护，不受此权重影响。
const WIKI_PRODUCT_WEIGHT = 1.8;

function memWeight(rel) {
  if (rel.endsWith("PROJECT.md")) return PROJECT_MEM_WEIGHT;
  if (rel.endsWith("GLOBAL.md")) return GLOBAL_MEM_WEIGHT;
  // 知识卡片与 Repo Wiki 页面：人工提炼的结论，优先于原始源码
  if (rel.startsWith("wiki/knowledge/") || rel.startsWith("wiki/zh/content/") || rel.startsWith("wiki/en/content/")) {
    return WIKI_PRODUCT_WEIGHT;
  }
  return 1;
}

// 语义 embedding 状态探测（可选增强，不参与检索打分）：
//   调用 getEmbedder() 时探测失败/无方案 → enabled=false，主流程完全不受影响；
//   有方案 → 只记录维度与来源，供返回值与日志观测。getEmbedder 内部有进程级
//   缓存，多次调用开销≈0，不会拖慢检索。
// 就绪日志只在 embedder 首次加载成功时打一次：每次检索都打会让日志看起来像反复初始化。
let readyLogged = false;
async function embeddingStatus() {
  try {
    const e = await getEmbedder();
    if (!e) return { enabled: false, reason: "未检测到可用 embedding，保持哈希向量检索" };
    if (!readyLogged) {
      // 走 stderr：检索可能发生在 stdio MCP 会话里，stdout 是 JSON-RPC 通道，不能写日志
      console.error(`[embedding] 检索增强已就绪：${e.name}（dim=${e.dim}），哈希向量检索保持为主流程`);
      readyLogged = true;
    }
    return { enabled: true, provider: e.provider, name: e.name, dim: e.dim };
  } catch (err) {
    // 探测容错：任何异常都不得影响索引/检索主流程
    return { enabled: false, reason: `embedding 探测异常，已降级哈希向量：${err.message}` };
  }
}

// 增量模式（kb_index files:[...]）的三个分支：不可索引 → 跳过并回报原因；
// 文件已消失 → 删 chunk；文件存在 → 与全量同一条写入路径。过滤口径见 skipReason。

// 检索：默认 TF-IDF + 余弦，algorithm 可切 bm25（长度归一化）或 hybrid（RRF 融合）。
// 只读打开，检索不得写库；打开失败返回结构化 error 由上层给修复指引。
// 顺序铁律：先 applyScoreFloor 过滤，再 mixSemantic 重排——反过来会让语义分
// 把不相关条目放进来（实测回归见 lib/vector-semantic.mjs 文件头）。

export async function search(targetPath, query, { topN = 5, kind = null, algorithm = "tfidf", semantic = true } = {}) {
  const embedding = await embeddingStatus();
  const opened = openDbReadOnly(indexPath(targetPath));
  if (!opened.ok) return opened;
  const db = opened.db;

  // vec 列占数据量一半以上，但只有最后进结果的那几条真正用到它。
  // 因此读库时不带 vec，等存活集确定后按 path 单条取——见下面的语义分支。
  // 老库可能没有 vec 列（迁移失败）：探测失败即视为无语义，检索降级为纯词袋。
  let rows, hasVec = false, hasTf = false;
  try {
    try { db.prepare("SELECT vec FROM chunks LIMIT 1"); hasVec = true; } catch (inner) { hasVec = false; }
    try { db.prepare("SELECT tf FROM chunks LIMIT 1"); hasTf = true; } catch (inner) { hasTf = false; }
    // tf/dl 是预计算产物：老库没有这两列时只读 tokens，检索端退回现算（不得因此报错）
    const cols = "path, kind, tokens" + (hasTf ? ", tf, dl" : "");
    rows = kind
      ? db.prepare(`SELECT ${cols} FROM chunks WHERE kind = ?`).all(kind)
      : db.prepare(`SELECT ${cols} FROM chunks`).all();
  } catch (e) {
    db.close();
    return { ok: false, error: { code: "index_schema_mismatch", message: "索引结构不匹配，请运行 kb_index 重建" } };
  }

  // 语料统计（词频表/IDF/平均长度）只随索引文件变化，按库文件 + kind 缓存复用，
  // 避免每次检索都重新解析全库 tokens（实测 192 个文件约 100ms，且随库规模线性增长）。
  const stats = corpusFor(indexPath(targetPath), kind, rows);
  // 大库（候选数超阈值）走线程池打分，小库直接单线程——小库省下的还不够跨线程复制成本。
  // 并行失败一律回退单线程：并行是优化，不是必需。
  let fullScored = null;
  const corpus = buildCorpus(rows, query, stats);
  if (corpus && corpus.cands.length >= PARALLEL_MIN_DOCS && algorithm === "tfidf") {
    const par = await parallelScore(corpus, corpus.cands);
    if (par) fullScored = applyExactTier(par.map((h) => ({ ...h, score: h.score * memWeight(h.path) })), corpus);
  }
  if (!fullScored) fullScored = rankRows(rows, query, algorithm, memWeight, stats);
  if (!fullScored) { try { db.close(); } catch (e) { /* 忽略 */ } return { ok: true, total: 0, hits: [] }; }
  let scored = fullScored;

  // ⚠ 顺序很重要：先按词袋做下限过滤，再在存活条目里用语义分重排。
  // 反过来会让语义分把不相关条目放进来（实测回归 test/prepare-relevance 应 0 条变 1 条）。
  // 词袋负责相关性判定，语义只负责召回内排序，不拥有否决权。
  const preFiltered = applyScoreFloor(scored, topN).kept;
  let semanticUsed = false;
  let semanticSkipped = null;
  if (semantic && embedding && embedding.enabled && hasVec) {
    // 只取存活集这几条的向量：全表 vec 占数据量一半以上，但只有它们会被用到。
    // 句柄在这里才关，因为要按 path 回查；取完立刻关，避免长查询占住文件。
    let vecRows = preFiltered;
    try {
      const stmt = db.prepare("SELECT path, vec FROM chunks WHERE path = ?");
      vecRows = preFiltered.map((h) => {
        try { return { path: h.path, vec: stmt.get(h.path)?.vec }; } catch (e) { return { path: h.path }; }
      });
    } catch (e) { vecRows = []; }
    // 向量不齐（索引只补了一部分）→ mixSemantic 会整次放弃，原因必须透出：
    // 否则调用方只看到「结果变差」，看不出是索引没补齐。
    if (vecRows.some((r) => !r.vec)) semanticSkipped = "vectors_incomplete";
    const mixed = await mixSemantic(preFiltered, vecRows, query, kind);
    if (mixed) { scored = mixed.scored; semanticUsed = true; }
    else scored = preFiltered;
  } else {
    scored = preFiltered;
  }
  // 句柄必须在这里关：上面按 path 取向量时还要用。
  // 早退路径（无结果）在调用前已各自关闭，不会泄漏。
  try { db.close(); } catch (e) { /* 已关闭或已失效，忽略 */ }
  // ⚠ 这里不能再调 applyScoreFloor：语义融合后分数抬到 0.6 量级，
  // 用新最高分再算一次阈值会把已通过的条目二次剔除（实测 3 条存活剪成 1 条）。
  const hits = scored.slice(0, topN).map((h) => {
    // exact 与 semantic 都必须透出：调用方（以及排查问题的人）要能看出
    // 「这条是标识符精确命中」「这条是同义词语义命中」还是「词袋碰巧相似」。
    // 不透出的话，语义通道是否真的起作用无法从返回结果判断。
    const o = { path: h.path, kind: h.kind, score: +h.score.toFixed(4) };
    if (h.exact > 0) o.exact = h.exact;
    if (h.semantic !== undefined) o.semantic = h.semantic;
    return o;
  });
  const out = { ok: true, total: scored.length, hits, embedding };
  if (semanticUsed) out.semantic = true;
  if (semanticSkipped) out.semanticSkipped = semanticSkipped;
  // 被下限剔除的条数必须透出：否则调用方看到「只回 2 条」会以为库里只有 2 条。
  // 复用上面那次排序结果：重跑一遍 rankRows 会让单次检索的计算量翻倍。
  const preDropped = applyScoreFloor(fullScored, topN).dropped;
  if (preDropped > 0) out.droppedLowScore = preDropped;
  return out;
}
