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
import { tokenize } from "./lib/vector-text.mjs";
import { collectFiles, skipReason, kindOfPath } from "./lib/vector-collect.mjs";
import { rankRows } from "./lib/vector-rank.mjs";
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
    // 走 stderr：检索可能发生在 stdio MCP 会话里，stdout 是 JSON-RPC 通道，不能写日志
    console.error(`[embedding] 检索增强已就绪：${e.name}（dim=${e.dim}），哈希向量检索保持为主流程`);
    return { enabled: true, provider: e.provider, name: e.name, dim: e.dim };
  } catch (err) {
    // 探测容错：任何异常都不得影响索引/检索主流程
    return { enabled: false, reason: `embedding 探测异常，已降级哈希向量：${err.message}` };
  }
}

// 增量模式的文件集：调用方点名要重建的文件（kb_index files:[...]）。
// 三个必须处理的分支，全部来自 collectFiles 的过滤口径（skipReason 是它的单一来源）：
//   路径本身不可索引（敏感文件/忽略目录/扩展名）→ 跳过并回报原因，绝不写库
//   文件已不存在（删除）→ 删掉对应 chunk，这正是「增量」该做的事
//   文件存在 → 按 rel 重新收集 kind/mtime，与全量模式同一条写入路径
async function collectNamedFiles(targetPath, names) {
  const out = [];
  const skipped = [];
  for (const raw of names) {
    const rel = String(raw || "").replace(/\\/g, "/").replace(/^\.\//, "");
    if (!rel) continue;
    const reason = skipReason(rel);
    if (reason) { skipped.push({ path: rel, reason }); continue; }
    const abs = path.isAbsolute(rel) ? rel : path.join(targetPath, rel);
    try {
      const st = await fs.stat(abs);
      if (!st.isFile()) { skipped.push({ path: rel, reason: "not_a_file" }); continue; }
      out.push({ rel, kind: kindOfPath(rel), abs, mtime: st.mtimeMs, size: st.size });
    } catch (e) {
      // 文件不存在 = 增量语义里的「删除」：交给下面的「已消失则删 chunk」分支处理
      out.push({ rel, kind: kindOfPath(rel), abs, mtime: null, gone: true });
    }
  }
  return { files: out, skipped };
}

// 保证索引与磁盘一致（增量更新）：仅读变更文件内容，删除已消失的条目。
// 这是索引维护的写路径，只有它使用 openDbForWrite（建表/去重/建唯一索引在此正当）。
//
// files（可选）：只重建这些文件的 chunk，其余 chunk 原样不动。
//   不传 = 全量（旧行为，向后兼容）。存储层本就幂等（path 唯一索引 + INSERT OR REPLACE），
//   缺的只是「入口只喂变更文件」——这正是 kb_check_changes 的 added/changed 列表。
export async function ensureFresh(targetPath, { force = false, files: named = null } = {}) {
  // 语义 embedding 可选增强：仅探测并上报状态（见文件头注释的取舍），不影响索引写入
  const embedding = await embeddingStatus();
  const dbPath = indexPath(targetPath);
  let db;
  try { db = openDbForWrite(dbPath); } catch (e) { return { ok: false, error: e.message }; }
  const incremental = Array.isArray(named);
  let files, skipped = [];
  if (incremental) {
    ({ files, skipped } = await collectNamedFiles(targetPath, named));
  } else {
    files = await collectFiles(targetPath);
  }
  // byRel 只用于「已消失则删」的判定：增量模式下它是「本次点名且仍存在」的集合，
  // 因此不会误删未被点名的 chunk——这正是增量模式能保护其余条目的关键。
  const byRel = new Map(files.filter((f) => !f.gone).map((f) => [f.rel, f]));
  const stored = db.prepare("SELECT id, path, mtime FROM chunks").all();
  const storedByPath = new Map(stored.map((r) => [r.path, r]));

  let added = 0, updated = 0, removed = 0;
  const upsert = db.prepare(
    "INSERT OR REPLACE INTO chunks(path, kind, mtime, tokens) VALUES(?, ?, ?, ?)"
  );
  const del = db.prepare("DELETE FROM chunks WHERE path = ?");

  const batch = [];
  for (const f of files) {
    if (f.gone) continue;
    const old = storedByPath.get(f.rel);
    // force 在增量模式下的语义：点名即重建（调用方明确要求重建这些文件）
    if (!force && !incremental && old && Math.abs(old.mtime - f.mtime) < 1) continue;
    let text;
    try { text = await fs.readFile(f.abs, "utf8"); } catch (e) { continue; }
    const tokens = tokenize(text.slice(0, 60000));
    batch.push([f.rel, f.kind, f.mtime, JSON.stringify(tokens)]);
    if (!old) added++; else updated++;
  }
  // 全量模式：索引里有、磁盘上没有 → 删除（原有的清理语义，不变）
  // 增量模式：只清理「被点名且确实已消失」的条目
  const goneSet = incremental ? new Set(files.filter((f) => f.gone).map((f) => f.rel)) : null;
  for (const [rel] of storedByPath) {
    const shouldDrop = incremental ? goneSet.has(rel) : !byRel.has(rel);
    if (shouldDrop) { del.run(rel); removed++; }
  }
  db.exec("BEGIN");
  for (const b of batch) upsert.run(...b);
  db.exec("COMMIT");
  db.close();
  const out = { ok: true, added, updated, removed, embedding };
  // 增量模式额外回报范围与跳过原因：调用方要知道「我点名的文件有几个真的重建了」
  if (incremental) {
    out.incremental = true;
    out.requested = named.length;
    out.skipped = skipped;
  }
  return out;
}

// 检索：默认 TF-IDF + 余弦，可用 algorithm 切换到 BM25 或 RRF 混合。返回按得分排序的命中。
//
// algorithm 的三种取值（打分实现见 lib/vector-rank.mjs 与 lib/vector-bm25.mjs）：
//   "tfidf"（默认）—— 现有实现，语义与改动前逐位一致，A/B 的基线
//   "bm25"         —— 长度归一化，针对审计 §4.3 的「余弦偏好短文档」（corr = 0.899）
//   "hybrid"       —— 两套各跑一遍再按排名做 RRF 融合，免疫两套分数的量纲差异
// 默认值保持 tfidf：既有调用方（lib/prepare/candidates-levels.mjs）不受影响。
//
// 只读打开（openDbReadOnly）：检索不得写库，无写权限环境也能正常降级查询。
// 打开失败返回结构化 error（index_unavailable / index_permission_denied /
// index_schema_mismatch），由上层给出「建索引 / 修权限 / 重建索引」的具体指引。
// 相关度下限：按 topN 截断是**错误**的做法，项目越大越糟。
//
// 问题：chunk 总数随项目使用时间线性增长，但 topN 固定。
// 项目用一年后 chunk 从 105 涨到 2000，topN=5 仍然取前 5 名，
// 其中会混进大量「词袋碰巧共享一个二元组」的低分命中（实测能低到 0.05），
// 而真正的强命中只有 1~2 条。agent 拿到 5 条里 3 条是噪声，
// 主观感受就是「项目用越久 AI 越笨」。
//
// 解法：低于阈值的不返回。这样**项目越大，返回反而越干净**（信噪比反向改善）。
//
// 阈值取「相对最强命中」的比例而非绝对值：不同查询的绝对分数差异极大
// （精确标识符 0.6+，模糊中文 0.1），固定绝对值必然一边误杀一边漏放。
// 0.15 = 保留至少相当于最强命中 15% 的条目。依据：实测无关命中落在最强值的
// 3%~8%，相关命中在 20% 以上，中间有空隙。
//
// 精确命中（exact>0）永不剔除：那是标识符/路径字面命中，是确定性证据，
// 分数低只说明该 chunk 短，不代表不相关。
const RELATIVE_SCORE_FLOOR = 0.15;

function applyScoreFloor(scored, topN) {
  if (!scored || scored.length === 0) return { kept: [], dropped: 0 };
  // 只在前 topN 范围内判断：下限的作用是清理「本来要返回的那几条」，不是重排全库
  const window = scored.slice(0, topN);
  const best = window[0]?.score || 0;
  if (best <= 0) return { kept: window, dropped: 0 };
  const floor = best * RELATIVE_SCORE_FLOOR;
  const kept = window.filter((h) => h.exact > 0 || h.score >= floor);
  return { kept, dropped: window.length - kept.length };
}

export async function search(targetPath, query, { topN = 5, kind = null, algorithm = "tfidf" } = {}) {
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

  const scored = rankRows(rows, query, algorithm, memWeight);
  if (!scored) return { ok: true, total: 0, hits: [] };
  // exact 必须透出：调用方（以及排查问题的人）要能看出「这条是标识符精确命中」
  // 还是「词袋碰巧相似」。不暴露的话，精确通道是否生效无法从返回结果判断。
  const filtered = applyScoreFloor(scored, topN);
  const hits = filtered.kept.slice(0, topN).map((h) => {
    const o = { path: h.path, kind: h.kind, score: +h.score.toFixed(4) };
    if (h.exact > 0) o.exact = h.exact;
    return o;
  });
  const out = { ok: true, total: scored.length, hits, embedding };
  // 被下限剔除的条数必须透出：否则调用方看到「只回 2 条」会以为库里只有 2 条。
  if (filtered.dropped > 0) out.droppedLowScore = filtered.dropped;
  return out;
}
