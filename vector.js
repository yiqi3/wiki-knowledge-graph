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
import { applyScoreFloor, mixSemantic } from "./lib/vector-semantic.mjs";
// ensureFresh 的实现已拆到 lib/vector-index.mjs，此处转发导出保持既有引用不变
export { ensureFresh } from "./lib/vector-index.mjs";

export const VECTOR_DIR = path.join("wiki", "index", "vector", "v5");
export const VECTOR_DB = path.join(VECTOR_DIR, "index.db");

// 全局记忆（用户级）目录：仓库外统一存放，可用 WIKI_MEMORY_DIR 覆盖（与 server.mjs 的 kb_memory_* 同源）
export const GLOBAL_MEMORY_DIR = getGlobalMemoryDir();
// 记忆检索权重分层（仅影响记忆类文档，wiki/源码保持中性 ×1）：
//   项目记忆最高 —— 当前仓库的约定/结论优先命中
//   全局记忆最低 —— 跨项目通用偏好只作兜底，避免多项目内容打架挤占结果
// 项目记忆取 2.0 不是 3.0：3.0 时 PROJECT.md 稍一长大就会把知识卡片与源码顶到后面
// （实测 MRR 0.767 → 0.658，及格线 0.7 失守）。2.0 仍高于卡片权重 1.8 与源码 1.0，
// 「记忆优先」的结论不变，只是不再一票压死。改动前请先跑 test/retrieval-eval.test.mjs。
export const PROJECT_MEM_WEIGHT = 2.0;
export const GLOBAL_MEM_WEIGHT = 0.2;

// 分词对外仍然从本模块导出（既有调用方/测试无需改 import 路径）
export { tokenize };

export function indexPath(targetPath) {
  return path.join(targetPath, VECTOR_DB);
}

// 记忆来源权重：PROJECT.md（项目级）最高、GLOBAL.md（用户级）最低，其余中性
// wiki 知识产物的检索权重。
//
// 为什么必须加权：知识卡片是**人工提炼的高密度结论**，源码是原始实现。
// 问「怎么让检索结果更准」时，卡片里的设计说明比 vector.js 的代码更直接回答问题。
// 但实测未加权时卡片排第 15（分数 0.046），因为卡片文本更长、被 TF-IDF 余弦稀释。
//
// 1.8 的依据：实测该场景卡片需从 0.046 提到约 0.09 才能进前三，
// 而 1.8 倍是「刚好越过源码噪声、又不至于让卡片压掉精确代码命中」的平衡点。
// 精确标识符命中仍由 exact 置顶保护，不受此权重影响。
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
// 索引维护（写路径）已拆到 lib/vector-index.mjs：ensureFresh 及其依赖的
// collectNamedFiles / 语义向量入库都在那里。本文件只保留检索（只读）编排。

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
// 语义增强与相关度下限的具体实现见 lib/vector-semantic.mjs：
//   applyScoreFloor —— 相对相关度下限（项目越大返回越干净）
//   mixSemantic     —— 语义余弦融合（解决同义词搜不到）
//   fingerprint     —— 索引期的语义指纹提取
// 顺序铁律：先 applyScoreFloor 过滤，再 mixSemantic 重排——反过来会让
// 语义分把不相关条目放进来（见该文件头注释的实测回归）。

export async function search(targetPath, query, { topN = 5, kind = null, algorithm = "tfidf", semantic = true } = {}) {
  const embedding = await embeddingStatus();
  const opened = openDbReadOnly(indexPath(targetPath));
  if (!opened.ok) return opened;
  const db = opened.db;

  let rows;
  try {
    // 必须选出 vec：语义融合要用它算余弦。漏掉这一列时 mixSemantic 找不到任何向量，
    // 会静默返回 null → semantic:false，看起来像「语义没启用」，极难排查。
    // 老库可能没有 vec 列（迁移失败），此时回退到原查询。
    try {
      rows = kind
        ? db.prepare("SELECT path, kind, tokens, vec FROM chunks WHERE kind = ?").all(kind)
        : db.prepare("SELECT path, kind, tokens, vec FROM chunks").all();
    } catch (inner) {
      rows = kind
        ? db.prepare("SELECT path, kind, tokens FROM chunks WHERE kind = ?").all(kind)
        : db.prepare("SELECT path, kind, tokens FROM chunks").all();
    }
  } catch (e) {
    return { ok: false, error: { code: "index_schema_mismatch", message: "索引结构不匹配，请运行 kb_index 重建" } };
  } finally {
    // rows 已全量读入内存，立即释放只读句柄（避免长查询期间占住文件）
    db.close();
  }

  let scored = rankRows(rows, query, algorithm, memWeight);
  if (!scored) return { ok: true, total: 0, hits: [] };

  // ⚠ 顺序很重要：先按词袋做下限过滤，再在**存活条目**里用语义分重排。
  //
  // 为什么不能反过来：bge 模型对长文档的余弦天然偏高（不相关文档也能到 0.4+），
  // 如果先用语义融合再过滤，「量子计算模块怎么实现的」这种完全不相关的查询
  // 会因为某文档语义分偏高而通过阈值——实测回归 test/prepare-relevance（应 0 条变 1 条）。
  //
  // 正确设计：词袋负责「相关性判定」（哪些条目能进结果），语义负责「召回内排序」
  // （把同义词命中的往前推）。语义不拥有否决权，也不拥有独立召回首权。
  const preFiltered = applyScoreFloor(scored, topN).kept;
  let semanticUsed = false;
  if (semantic && embedding && embedding.enabled) {
    const mixed = await mixSemantic(preFiltered, rows, query, kind);
    if (mixed) { scored = mixed.scored; semanticUsed = true; }
    else scored = preFiltered;
  } else {
    scored = preFiltered;
  }
  // ⚠ 这里**不能**再调一次 applyScoreFloor。
  // 上面已经过滤过了；语义融合后分数整体抬到 0.6 量级，若用新最高分再算一次阈值，
  // 会把原本通过词袋过滤的条目二次剔除（实测：3 条存活被剪成 1 条，
  // 且 semantic 字段全丢，表现为「语义好像没生效」）。
  // 下限只负责「词袋相关性判定」这一次，之后只做排序。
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
  // 被下限剔除的条数必须透出：否则调用方看到「只回 2 条」会以为库里只有 2 条。
  const preDropped = applyScoreFloor(rankRows(rows, query, algorithm, memWeight) || [], topN).dropped;
  if (preDropped > 0) out.droppedLowScore = preDropped;
  return out;
}