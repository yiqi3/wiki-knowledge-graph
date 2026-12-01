// vector.js —— 本地混合检索：CJK 单字/二元组 + ASCII 词，TF-IDF 权重，余弦相似度
// 零外部依赖。索引存放于 <repo>/wiki/index/vector/v5/index.db
//
// 职责边界（按用途拆分，各自的实现见 lib/ 下的模块）：
//   索引维护（写）—— ensureFresh：建表/去重/建唯一索引 + 增量更新，走 openDbForWrite
//   检索（只读）  —— search：绝不执行任何 DDL/DML，走 openDbReadOnly
//   文本处理      —— lib/vector-text.mjs（分词/词频）
//   文件收集      —— lib/vector-collect.mjs（扫哪些文件、跳过敏感文件）
//   库打开策略    —— lib/vector-db.mjs（写/只读两种打开方式与结构化错误）
//
// 语义 embedding 可选增强（IMPROVEMENTS.md #6 骨架）：本模块默认走哈希向量检索，
// embedding.js 提供可插拔探测；这里只做「状态上报」，不改变 chunks 表 schema、
// 不改变打分主流程，仅把探测结果（enabled/name/dim）附在返回值里。
import fs from "fs/promises";
import path from "path";
import { getEmbedder } from "./embedding.js";
import { getGlobalMemoryDir } from "./lib/paths.mjs";
import { tokenize, termFreq } from "./lib/vector-text.mjs";
import { collectFiles } from "./lib/vector-collect.mjs";
import { openDbForWrite, openDbReadOnly } from "./lib/vector-db.mjs";

export const VECTOR_DIR = path.join("wiki", "index", "vector", "v5");
export const VECTOR_DB = path.join(VECTOR_DIR, "index.db");

// 全局记忆（用户级）目录：仓库外统一存放，可用 WIKI_MEMORY_DIR 覆盖（与 server.mjs 的 kb_memory_* 同源）
export const GLOBAL_MEMORY_DIR = getGlobalMemoryDir();
// 记忆检索权重分层（仅影响记忆类文档，wiki/源码保持中性 ×1）：
//   项目记忆最高 —— 当前仓库的约定/结论优先命中
//   全局记忆最低 —— 跨项目通用偏好只作兜底，避免多项目内容打架挤占结果
export const PROJECT_MEM_WEIGHT = 3.0;
export const GLOBAL_MEM_WEIGHT = 0.2;

// 分词对外仍然从本模块导出（既有调用方/测试无需改 import 路径）
export { tokenize };

export function indexPath(targetPath) {
  return path.join(targetPath, VECTOR_DB);
}

// 记忆来源权重：PROJECT.md（项目级）最高、GLOBAL.md（用户级）最低，其余中性
function memWeight(rel) {
  if (rel.endsWith("PROJECT.md")) return PROJECT_MEM_WEIGHT;
  if (rel.endsWith("GLOBAL.md")) return GLOBAL_MEM_WEIGHT;
  return 1;
}

// 语义 embedding 状态探测（可选增强，不参与检索打分）：
//   调用 getEmbedder() 时探测失败/无方案 → enabled=false，主流程完全不受影响；
//   有方案 → 只记录维度与来源，供返回值与日志观测。getEmbedder 内部有进程级
//   缓存，多次调用开销≈0，不会拖慢检索。
async function embeddingStatus() {
  try {
    const e = await getEmbedder();
    if (!e) return { enabled: false, reason: "未检测到可用 embedding，保持哈希向量检索" };
    console.log(`[embedding] 检索增强已就绪：${e.name}（dim=${e.dim}），哈希向量检索保持为主流程`);
    return { enabled: true, provider: e.provider, name: e.name, dim: e.dim };
  } catch (err) {
    // 探测容错：任何异常都不得影响索引/检索主流程
    return { enabled: false, reason: `embedding 探测异常，已降级哈希向量：${err.message}` };
  }
}

// 保证索引与磁盘一致（增量更新）：仅读变更文件内容，删除已消失的条目。
// 这是索引维护的写路径，只有它使用 openDbForWrite（建表/去重/建唯一索引在此正当）。
export async function ensureFresh(targetPath, { force = false } = {}) {
  // 语义 embedding 可选增强：仅探测并上报状态（见文件头注释的取舍），不影响索引写入
  const embedding = await embeddingStatus();
  const dbPath = indexPath(targetPath);
  let db;
  try { db = openDbForWrite(dbPath); } catch (e) { return { ok: false, error: e.message }; }
  const files = await collectFiles(targetPath);
  const byRel = new Map(files.map((f) => [f.rel, f]));
  const stored = db.prepare("SELECT id, path, mtime FROM chunks").all();
  const storedByPath = new Map(stored.map((r) => [r.path, r]));

  let added = 0, updated = 0, removed = 0;
  const upsert = db.prepare(
    "INSERT OR REPLACE INTO chunks(path, kind, mtime, tokens) VALUES(?, ?, ?, ?)"
  );
  const del = db.prepare("DELETE FROM chunks WHERE path = ?");

  const batch = [];
  for (const f of files) {
    const old = storedByPath.get(f.rel);
    if (!force && old && Math.abs(old.mtime - f.mtime) < 1) continue;
    let text;
    try { text = await fs.readFile(f.abs, "utf8"); } catch (e) { continue; }
    const tokens = tokenize(text.slice(0, 60000));
    batch.push([f.rel, f.kind, f.mtime, JSON.stringify(tokens)]);
    if (!old) added++; else updated++;
  }
  for (const [rel] of storedByPath) {
    if (!byRel.has(rel)) { del.run(rel); removed++; }
  }
  db.exec("BEGIN");
  for (const b of batch) upsert.run(...b);
  db.exec("COMMIT");
  db.close();
  return { ok: true, added, updated, removed, embedding };
}

// 打分：TF-IDF + 余弦，返回全量 scored（调用方再切 topN）。查询无有效词项或库为空 → null
//
// 性能优化（#13 性能边界）：词项预筛。
//   IDF 是全局量，打分公式与 top-K 依赖「全库」文档频率，因此仍需一次性读取全表统计 df；
//   但「余弦计算」只对与查询共享 ≥1 个词项/二元组的候选 chunk 进行——无共同词项的 chunk
//   内积必为 0（dot === 0），原实现也会在打分循环里被 continue 跳过、不可能进 top-K，
//   所以预筛不改变 top-K 结果：idf、归一化、记忆权重分层、kind 过滤全部保持不变。
//   查询词项过泛（如常见停用词）时候选会接近全库，退化为全量打分，正确性同样不受影响。
function rankRows(rows, query) {
  const qTf = termFreq(tokenize(query)); // 查询词项 → 词频
  const qSet = new Set(qTf.keys());       // 查询词项集合，用于候选预筛
  if (qSet.size === 0) return null;

  // 第一遍（全库）：统计词项文档频率 df（idf 依据，必须全量，打分语义才能与原实现一致）；
  // 同时按「与查询共享 ≥1 词项」预筛候选 chunk，仅保留候选的 tf 供第二遍做余弦计算。
  const cands = [];  // 候选：{path, kind, tf}
  const df = new Map();
  let N = 0;         // 有效文档数（parse 成功的行数，对应原实现 docs.length，供 idf 的 N）
  for (const r of rows) {
    let toks;
    try { toks = JSON.parse(r.tokens); } catch (e) { continue; }
    const tf = termFreq(toks);
    N++;
    for (const t of tf.keys()) df.set(t, (df.get(t) || 0) + 1);
    // 预筛：查询任一词项出现在本文档 → 进入候选（无共享词项则内积必为 0，直接跳过余弦）
    let shared = false;
    for (const t of qSet) { if (tf.has(t)) { shared = true; break; } }
    if (shared) cands.push({ path: r.path, kind: r.kind, tf });
  }
  if (N === 0) return null;

  const idf = (t) => Math.log((N + 1) / ((df.get(t) || 0) + 1)) + 1;

  const qWeight = new Map();
  for (const [t, c] of qTf) qWeight.set(t, c * idf(t));
  const qNorm = Math.sqrt([...qWeight.values()].reduce((s, w) => s + w * w, 0));
  if (qNorm === 0) return null;

  // 第二遍（仅候选）：余弦打分。候选集合外的 chunk 得分为 0，不会进入结果，语义与原全表实现一致。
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
    scored.push({ path: d.path, kind: d.kind, score: (dot / (Math.sqrt(dNorm2) * qNorm)) * memWeight(d.path) });
  }
  scored.sort((a, b) => b.score - a.score);
  return scored;
}

// 检索：TF-IDF + 余弦。返回按得分排序的命中。
// 只读打开（openDbReadOnly）：检索不得写库，无写权限环境也能正常降级查询。
// 打开失败返回结构化 error（index_unavailable / index_permission_denied /
// index_schema_mismatch），由上层给出「建索引 / 修权限 / 重建索引」的具体指引。
export async function search(targetPath, query, { topN = 5, kind = null } = {}) {
  const embedding = await embeddingStatus();
  const opened = openDbReadOnly(indexPath(targetPath));
  if (!opened.ok) return opened;
  const db = opened.db;

  let rows;
  try {
    rows = kind
      ? db.prepare("SELECT path, kind, tokens FROM chunks WHERE kind = ?").all(kind)
      : db.prepare("SELECT path, kind, tokens FROM chunks").all();
  } catch (e) {
    return { ok: false, error: { code: "index_schema_mismatch", message: "索引结构不匹配，请运行 kb_index 重建" } };
  } finally {
    // rows 已全量读入内存，立即释放只读句柄（避免长查询期间占住文件）
    db.close();
  }

  const scored = rankRows(rows, query);
  if (!scored) return { ok: true, total: 0, hits: [] };
  const hits = scored.slice(0, topN).map((h) => ({ path: h.path, kind: h.kind, score: +h.score.toFixed(4) }));
  return { ok: true, total: scored.length, hits, embedding };
}
