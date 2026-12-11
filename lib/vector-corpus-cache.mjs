// lib/vector-corpus-cache.mjs —— 语料统计的进程内缓存（检索热路径提速）
//
// 每次检索都重新解析全库 tokens 并重算词频表，实测 192 个文件约 100ms 且随库规模线性增长。
// 失效判据只有索引文件的 mtime + size：任何写入路径都会改 mtime，缓存自动作废。
import { statSync } from "node:fs";
import { termFreq } from "./vector-text.mjs";

// 每个索引文件一份：key = 绝对路径，value = { stamp, parsed, df, N, avgdl }
const cache = new Map();

function stampOf(dbPath) {
  try {
    const st = statSync(dbPath);
    return `${st.mtimeMs}:${st.size}`;
  } catch (e) {
    return null;
  }
}

// rows 是 SELECT path, kind, tokens, vec 的全量结果（kind 过滤时是子集）。
// 缓存按「库文件 + kind」分键：不同 kind 的 rows 集合不同，混用会算错 IDF。
export function corpusFor(dbPath, kind, rows) {
  const stamp = stampOf(dbPath);
  if (!stamp) return build(rows); // 拿不到文件状态就不缓存，宁可慢不可错
  const key = `${dbPath}|${kind || ""}`;
  const hit = cache.get(key);
  if (hit && hit.stamp === stamp && hit.count === rows.length) {
    return { parsed: hit.parsed, df: hit.df, N: hit.N, avgdl: hit.avgdl };
  }
  const built = build(rows);
  cache.set(key, { stamp, count: rows.length, ...built });
  return built;
}

// 一次解析同时产出打分需要的全部全局量：
//   parsed —— 每条的 {path, kind, vec, tf}，tf 是词频表（避免每查询重算）
//   df     —— 词项 → 含该词项的文档数（IDF 的分母）
//   N      —— 有效文档数；avgdl —— 平均文档长度（BM25 的长度基线）
function build(rows) {
  const parsed = [];
  const df = new Map();
  let N = 0, totalLen = 0;
  for (const r of rows) {
    let tf;
    try { tf = termFreq(JSON.parse(r.tokens)); } catch (e) { continue; } // 坏行跳过，与旧行为一致
    let len = 0;
    for (const c of tf.values()) len += c;
    N++;
    totalLen += len;
    for (const t of tf.keys()) df.set(t, (df.get(t) || 0) + 1);
    parsed.push({ path: r.path, kind: r.kind, vec: r.vec, tf, len });
  }
  return { parsed, df, N, avgdl: N > 0 ? totalLen / N : 0 };
}

// 索引重建后主动清空：ensureFresh 在同一进程内跑完时，mtime 可能因同毫秒写入
// 而与旧值相同，单靠 stamp 会漏失效。这是唯一的「主动」入口，供写路径调用。
export function invalidateCorpusCache(dbPath) {
  if (!dbPath) { cache.clear(); return; }
  for (const key of [...cache.keys()]) {
    if (key.startsWith(dbPath + "|")) cache.delete(key);
  }
}
