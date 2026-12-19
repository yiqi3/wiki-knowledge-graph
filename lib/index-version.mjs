// lib/index-version.mjs —— 索引的「标准版本」与建索引状态：库里记下来，下次据此决定怎么补
//
// 为什么需要版本：代码改了（分词规则、抽取规则、指纹算法、过滤口径），旧索引是旧标准下的产物，
// 但没有任何机制发现这件事——检索结果会无声地按过期标准返回。
//
// 「按新标准复核」不等于「删除重建」：向量是最贵的一步（每个文件一次推理），
// 标准变了通常只是分类/抽取规则变了，向量本身仍然有效。
// 所以这里的语义是「标记出需要复核」，由各索引自己决定怎么以最小代价补齐。
import { DatabaseSync } from "node:sqlite";

// 改动下面任一处就把对应版本 +1，旧库会在下次建索引时自动按新标准复核：
//   VECTOR_INDEX_VERSION：分词规则、指纹算法、忽略口径（vector-text / vector-collect）
//   GRAPH_EXTRACTOR_VERSION：实体与关系抽取规则（lib/graph/extract/*）
// 2 → 3：向量存储从 JSON 文本改为 float32 BLOB，并新增预计算词频列 tf/dl
export const VECTOR_INDEX_VERSION = 3;
// 2 → 3：新增「谁调用了谁」的关系（lib/graph/extract/js.mjs 的 extractCalls）
// 3 → 4：边带行号（回答「在第几行调用」），需要重算
// 4 → 5：call 边的 src 从文件节点改成「调用点所在的函数」节点（回答「哪个函数调的」）
export const GRAPH_EXTRACTOR_VERSION = 5;

// meta 表（key/value）：版本号与「上次建索引停在哪个提交」都存这里
export function ensureMetaTable(db) {
  db.exec("CREATE TABLE IF NOT EXISTS meta(key TEXT PRIMARY KEY, value TEXT NOT NULL)");
}

// 读原始字符串值；没有记录或表不存在都返回 null（= 老库，从未记过）
export function readMeta(db, key) {
  try {
    const row = db.prepare("SELECT value FROM meta WHERE key = ?").get(key);
    return row ? row.value : null;
  } catch (e) {
    return null;
  }
}

export function writeMeta(db, key, value) {
  ensureMetaTable(db);
  db.prepare("INSERT OR REPLACE INTO meta(key, value) VALUES(?, ?)").run(key, String(value));
}

// 是否需要按新标准复核。previous === null 表示老库（没记过版本）：
// 需要复核，但**不需要**丢弃已有数据。
export function checkVersion(db, key, current) {
  const raw = readMeta(db, key);
  const previous = raw === null ? null : Number(raw);
  return { needsRefresh: previous !== current, previous, current };
}

// 只读读取（检索/统计路径用，绝不建表）
export function readMetaReadOnly(dbPath, key) {
  try {
    const db = new DatabaseSync(dbPath, { readOnly: true });
    try { return readMeta(db, key); } finally { db.close(); }
  } catch (e) {
    return null;
  }
}
