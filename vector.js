// vector.js —— 本地混合检索：CJK 单字/二元组 + ASCII 词，TF-IDF 权重，余弦相似度
// 零外部依赖。索引存放于 <repo>/wiki/index/vector/v5/index.db
//
// 语义 embedding 可选增强（IMPROVEMENTS.md #6 骨架）：
//   本模块默认走哈希向量检索；embedding.js 提供可插拔探测，若本机存在可用
//   方案（本地 ONNX / transformers.js / OpenAI 兼容 API），这里只做「状态上报」：
//   - 不改变 chunks 表 schema（不加向量列、不动 INSERT/SELECT 列）
//   - 不改变打分主流程（哈希向量检索的正确性 / 兼容性零影响）
//   - 仅把 embedder 探测结果（enabled/name/dim）附在 ensureFresh / search 返回值里，
//     并在开启时打一行日志，供上层观测「已启用语义 embedding」/「降级保持哈希向量」
//   - 真 embedding 检索（向量列 + 余弦重排）需改 schema 与打分逻辑，属后续迭代，
//     本骨架刻意不做，避免破坏现有检索正确性（取舍详见 IMPROVEMENTS.md #6）
import fs from "fs/promises";
import { mkdirSync } from "node:fs";
import path from "path";
import fg from "fast-glob";
import { DatabaseSync } from "node:sqlite";
import { getEmbedder } from "./embedding.js";
import { getGlobalMemoryDir } from "./lib/paths.mjs";

export const VECTOR_DIR = path.join("wiki", "index", "vector", "v5");
export const VECTOR_DB = path.join(VECTOR_DIR, "index.db");

// 全局记忆（用户级）目录：仓库外统一存放，可用 WIKI_MEMORY_DIR 覆盖（与 server.mjs 的 kb_memory_* 同源，定义在 lib/paths.mjs）
export const GLOBAL_MEMORY_DIR = getGlobalMemoryDir();
// 记忆检索权重分层（仅影响记忆类文档，wiki/源码保持中性 ×1）：
//   项目记忆最高 —— 当前仓库的约定/结论优先命中
//   全局记忆最低 —— 跨项目通用偏好只作兜底，避免多项目内容打架挤占结果
export const PROJECT_MEM_WEIGHT = 3.0;
export const GLOBAL_MEM_WEIGHT = 0.2;

const TEXT_EXT = [
  "php", "js", "mjs", "cjs", "ts", "jsx", "tsx", "java", "py", "go",
  "md", "markdown", "yaml", "yml", "json", "sql", "html", "css", "vue", "xml", "txt",
];
// 含凭据、不应进索引的文件（按 basename 精确匹配）
const SENSITIVE_FILES = new Set([
  "config.yaml", "config.yml", "sub_url.txt", ".env", ".env.local", ".env.production",
  "enc.key", "id_rsa", "id_ed25519", ".htpasswd", "credentials.json", "secrets.json",
  "auth.json", "storage.json", "state.vscdb", "relay-device.json",
]);
// 按路径片段匹配（目录级敏感）
const SENSITIVE_PATH_PATTERNS = [
  /(^|\/)\.keys\//, /(^|\/)\.ssh\//, /(^|\/)runtime\//,
  /(^|\/)proxy\/config\.yaml$/, /(^|\/)proxy\/sub_url\.txt$/,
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
      // 敏感文件黑名单：这些文件含真实凭据（订阅 token、节点密码、加密主密钥等），
      // 绝不能进检索索引——索引库内容会被检索工具读出。与各项目 .gitignore 对齐，
      // 但需独立维护：索引器不读 .gitignore。
      const base = path.basename(f).toLowerCase();
      const norm = f.replace(/\\/g, '/').toLowerCase();
      if (SENSITIVE_FILES.has(base)) continue;
      if (SENSITIVE_PATH_PATTERNS.some((re) => re.test(norm))) continue;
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

// 保证索引与磁盘一致（增量更新）：仅读变更文件内容，删除已消失的条目
export async function ensureFresh(targetPath, { force = false } = {}) {
  // 语义 embedding 可选增强：仅探测并上报状态（见文件头注释的取舍），不影响索引写入
  const embedding = await embeddingStatus();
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
  return { ok: true, added, updated, removed, embedding };
}

// 检索：TF-IDF + 余弦。返回按得分排序的命中
//
// 性能优化（#13 性能边界）：词项预筛。
//   IDF 是全局量，打分公式与 top-K 依赖「全库」文档频率，因此仍需一次性读取全表统计 df；
//   但「余弦计算」只对与查询共享 ≥1 个词项/二元组的候选 chunk 进行——无共同词项的 chunk
//   内积必为 0（dot === 0），原实现也会在打分循环里被 continue 跳过、不可能进 top-K，
//   所以预筛不改变 top-K 结果：idf、归一化、记忆权重分层、kind 过滤全部保持不变，
//   只省去对无关 chunk 的 tf 遍历与范数/内积计算（大仓库下查询通常只命中少量 chunk，收益明显）。
//   查询词项过泛（如常见停用词）时候选会接近全库，退化为全量打分，正确性同样不受影响。
export async function search(targetPath, query, { topN = 5, kind = null } = {}) {
  // 语义 embedding 可选增强：仅探测并上报状态（见文件头注释的取舍），
  // 检索主流程仍是哈希向量，返回结构兼容 server.mjs 现有调用
  const embedding = await embeddingStatus();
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

  const qTf = termFreq(tokenize(query)); // 查询词项 → 词频
  const qSet = new Set(qTf.keys());       // 查询词项集合，用于候选预筛
  if (qSet.size === 0) { db.close(); return { ok: true, total: 0, hits: [] }; }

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
  if (N === 0) {
    db.close();
    return { ok: true, total: 0, hits: [] };
  }

  const idf = (t) => Math.log((N + 1) / ((df.get(t) || 0) + 1)) + 1;

  const qWeight = new Map();
  for (const [t, c] of qTf) qWeight.set(t, c * idf(t));
  const qNorm = Math.sqrt([...qWeight.values()].reduce((s, w) => s + w * w, 0));
  if (qNorm === 0) { db.close(); return { ok: true, total: 0, hits: [] }; }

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
  const hits = scored.slice(0, topN).map((h) => ({ path: h.path, kind: h.kind, score: +h.score.toFixed(4) }));
  db.close();
  return { ok: true, total: scored.length, hits, embedding };
}
