// vector.js —— 本地混合检索：CJK 单字/二元组 + ASCII 词，TF-IDF 权重，余弦相似度
// 零外部依赖。索引存放于 <repo>/wiki/index/vector/v5/index.db（对齐 Quest 目录结构）
import fs from "fs/promises";
import { mkdirSync } from "node:fs";
import path from "path";
import fg from "fast-glob";
import { DatabaseSync } from "node:sqlite";

export const VECTOR_DIR = path.join("wiki", "index", "vector", "v5");
export const VECTOR_DB = path.join(VECTOR_DIR, "index.db");

// 全局记忆（用户级）目录：仓库外统一存放，可用 WIKI_MEMORY_DIR 覆盖（与 index.js 的 kb_memory_* 同源）
export const GLOBAL_MEMORY_DIR = process.env.WIKI_MEMORY_DIR || "/root/wiki-memory";
// 记忆检索权重分层（仅影响记忆类文档，wiki/源码保持中性 ×1）：
//   项目记忆最高 —— 当前仓库的约定/结论优先命中
//   全局记忆最低 —— 跨项目通用偏好只作兜底，避免多项目内容打架挤占结果
export const PROJECT_MEM_WEIGHT = 3.0;
export const GLOBAL_MEM_WEIGHT = 0.2;

const TEXT_EXT = [
  "php", "js", "mjs", "cjs", "ts", "jsx", "tsx", "java", "py", "go",
  "md", "markdown", "yaml", "yml", "json", "sql", "html", "css", "vue", "xml", "txt",
];
const IGNORE = [
  "node_modules", ".git", ".svn", "dist", "build", "vendor", ".idea", ".vscode",
  ".opencode", ".mimocode", ".reasonix", ".claude", "wiki",
  "storage", "cache", "uploads", "tmp", "temp", "logs", "coverage",
];

function fnv1a(str) {
  let h = 0x811c9dc5;
  for (let i = 0; i < str.length; i++) {
    h ^= str.charCodeAt(i);
    h = Math.imul(h, 0x01000193);
  }
  return h >>> 0;
}

// 分词：CJK 段按单字+二元组，ASCII 段按单词（下划线保留）
export function tokenize(text) {
  const norm = text.toLowerCase();
  const tokens = [];
  const cjkSegs = norm.match(/[\u4e00-\u9fff]+/g) || [];
  for (const seg of cjkSegs) {
    for (const ch of seg) tokens.push(ch);
    for (let i = 0; i < seg.length - 1; i++) tokens.push(seg.slice(i, i + 2));
  }
  const words = norm.match(/[a-z0-9_]{2,}/g) || [];
  tokens.push(...words);
  return tokens;
}

function termFreq(tokens) {
  const tf = new Map();
  for (const t of tokens) tf.set(t, (tf.get(t) || 0) + 1);
  return tf;
}

export function indexPath(targetPath) {
  return path.join(targetPath, VECTOR_DB);
}

function openDb(dbPath) {
  mkdirSync(path.dirname(dbPath), { recursive: true });
  const db = new DatabaseSync(dbPath);
  db.exec(`
    CREATE TABLE IF NOT EXISTS chunks(
      id INTEGER PRIMARY KEY,
      path TEXT NOT NULL,
      kind TEXT NOT NULL,
      mtime REAL NOT NULL,
      tokens TEXT NOT NULL
    );
    CREATE INDEX IF NOT EXISTS idx_chunks_path ON chunks(path);
  `);
  // path 必须唯一：INSERT OR REPLACE 才能幂等（否则 kb_index 双 force 会产生同 path 多行）
  db.exec("DELETE FROM chunks WHERE id NOT IN (SELECT MIN(id) FROM chunks GROUP BY path)");
  db.exec("CREATE UNIQUE INDEX IF NOT EXISTS idx_chunks_path_uniq ON chunks(path)");
  return db;
}

// 收集要索引的文件（含内容）: wiki/卡片 + 项目记忆 + 全局记忆 + 源码
async function collectFiles(targetPath) {
  const rows = [];
  const add = async (dir, kind, extraIgnore = []) => {
    const absDir = path.isAbsolute(dir) ? dir : path.join(targetPath, dir);
    let files;
    try {
      files = await fg(["**/*", "**/.*"], {
        cwd: absDir,
        onlyFiles: true,
        dot: true,
        unique: true,
        ignore: IGNORE.map((d) => `**/${d}/**`).concat(extraIgnore),
      });
    } catch (e) { return; }
    for (const f of files) {
      const ext = path.extname(f).slice(1).toLowerCase();
      if (!TEXT_EXT.includes(ext)) continue;
      const abs = path.join(absDir, f);
      try {
        const st = await fs.stat(abs);
        if (st.size > 2 * 1024 * 1024) continue;
        // rel 作去重键/展示：仓库内文件用相对路径，全局记忆用绝对路径（全机器唯一）
        const rel = path.isAbsolute(dir) ? abs : path.join(dir, f);
        rows.push({ rel, kind, abs, mtime: st.mtimeMs, size: st.size });
      } catch (e) { /* 忽略 */ }
    }
  };
  // wiki 内容（排除 memory/index/.meta：memory 由下方独立入口索引，避免同一记忆被索引两份）
  await add(path.join("wiki"), "wiki", ["**/memory/**", "**/index/**", "**/.meta/**"]);
  // 项目记忆 <repo>/wiki/memory
  await add(path.join("wiki", "memory"), "memory");
  // 全局记忆（用户级，仓库外；目录不存在时静默跳过）
  await add(GLOBAL_MEMORY_DIR, "memory");
  await add(".", "source");
  return rows;
}

// 记忆来源权重：PROJECT.md（项目级）最高、GLOBAL.md（用户级）最低，其余中性
function memWeight(rel) {
  if (rel.endsWith("PROJECT.md")) return PROJECT_MEM_WEIGHT;
  if (rel.endsWith("GLOBAL.md")) return GLOBAL_MEM_WEIGHT;
  return 1;
}

// 保证索引与磁盘一致（增量更新）：仅读变更文件内容，删除已消失的条目
export async function ensureFresh(targetPath, { force = false } = {}) {
  const dbPath = indexPath(targetPath);
  let db;
  try { db = openDb(dbPath); } catch (e) { return { ok: false, error: e.message }; }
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
  return { ok: true, added, updated, removed };
}

// 检索：TF-IDF + 余弦。返回按得分排序的命中
export async function search(targetPath, query, { topN = 5, kind = null } = {}) {
  const dbPath = indexPath(targetPath);
  let db;
  try { db = openDb(dbPath); } catch (e) { return { ok: false, error: e.message }; }
  let rows;
  try {
    rows = kind
      ? db.prepare("SELECT path, kind, tokens FROM chunks WHERE kind = ?").all(kind)
      : db.prepare("SELECT path, kind, tokens FROM chunks").all();
  } catch (e) {
    db.close();
    return { ok: false, error: "索引为空，请先写入知识库或运行 kb_index" };
  }

  const docs = [];
  const df = new Map();
  for (const r of rows) {
    let toks;
    try { toks = JSON.parse(r.tokens); } catch (e) { continue; }
    const tf = termFreq(toks);
    docs.push({ path: r.path, kind: r.kind, tf });
    for (const t of tf.keys()) df.set(t, (df.get(t) || 0) + 1);
  }
  if (docs.length === 0) {
    db.close();
    return { ok: true, total: 0, hits: [] };
  }

  const N = docs.length;
  const idf = (t) => Math.log((N + 1) / ((df.get(t) || 0) + 1)) + 1;

  const qTokens = tokenize(query);
  const qTf = termFreq(qTokens);
  const qWeight = new Map();
  for (const [t, c] of qTf) qWeight.set(t, c * idf(t));
  const qNorm = Math.sqrt([...qWeight.values()].reduce((s, w) => s + w * w, 0));
  if (qNorm === 0) { db.close(); return { ok: true, total: 0, hits: [] }; }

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
    // 记忆权重分层：项目记忆 ×3 / 全局记忆 ×0.2，wiki/源码 ×1
    scored.push({ path: d.path, kind: d.kind, score: (dot / (Math.sqrt(dNorm2) * qNorm)) * memWeight(d.path) });
  }
  scored.sort((a, b) => b.score - a.score);
  const hits = scored.slice(0, topN).map((h) => ({ path: h.path, kind: h.kind, score: +h.score.toFixed(4) }));
  db.close();
  return { ok: true, total: scored.length, hits };
}
