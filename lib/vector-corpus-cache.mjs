// lib/vector-corpus-cache.mjs —— 语料统计的进程内缓存（检索热路径提速）
//
// 每次检索都重新解析全库 tokens 并重算词频表，实测 192 个文件约 100ms 且随库规模线性增长。
// 失效判据只有索引文件的 mtime + size：任何写入路径都会改 mtime，缓存自动作废。
// 有预计算词频（tf 列）时只 parse 不重新计数；老库没有该列就退回从 tokens 现算。
import { statSync } from "node:fs";
import { termFreq } from "./vector-text.mjs";
import { unpackTf, lenOf } from "./vector-codec.mjs";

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

// rows 是 SELECT path, kind, tokens, tf 的全量结果（kind 过滤时是子集）。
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
    // 优先用预计算词频：读出来直接是 Map，省掉逐词计数（df/avgdl 与查询无关，只算一次就够）
    let tf = unpackTf(r.tf);
    if (!tf) {
      // 老库没有 tf 列：退回现算。结果与预计算逐位一致，只是慢
      try { tf = termFreq(JSON.parse(r.tokens)); } catch (e) { continue; } // 坏行跳过，与旧行为一致
    }
    // dl 是写入时算好的词总数，与 lenOf(tf) 恒等；用它省掉一次 Map 遍历。
    // 只认正数：老库或半迁移的行没有 dl，必须退回逐项求和，否则 avgdl 会算错。
    const len = typeof r.dl === "number" && r.dl > 0 ? r.dl : lenOf(tf);
    N++;
    totalLen += len;
    for (const t of tf.keys()) df.set(t, (df.get(t) || 0) + 1);
    parsed.push({ path: r.path, kind: r.kind, tf, len });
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
