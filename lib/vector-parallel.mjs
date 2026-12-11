// lib/vector-parallel.mjs —— 大库排序的多线程池（小库自动走单线程）
//
// 实测（本机 16 核）：排序是纯 CPU 计算，只用 1 个核。按文档分片交给 N 个线程后
//   195 条 1.7 倍 / 585 条 3.3 倍 / 1950 条 3.6 倍 / 4800 条 4.3 倍
// 但跨线程要复制数据（4800 条约 389ms），小库省下的还不够复制成本，
// 因此设阈值：低于阈值一律单线程，行为与优化前逐位一致。
//
// 分片不能直接调用 rankRows：IDF/avgdl 是全局量，各片自己算会得到不同分母。
// 所以主线程先算好全库统计，worker 只做「按给定统计打分」这一段。
import { Worker } from "node:worker_threads";
import path from "node:path";

// 阈值依据：实测 585 条时并行已净赚 3 倍，而 195 条只有 1.7 倍且复制成本占比高。
// 取 400 作为分界，给复制成本留余量。
export const PARALLEL_MIN_DOCS = 400;

// 线程数上限：超过 8 个后收益不再增长（分片本身有开销），且 MCP 服务要留核给别的事。
const MAX_WORKERS = 8;

const pool = new Map(); // key = 模块地址，value = { workers, busy }

function workerSource() {
  // worker 内部只做「给定统计 + 一批文档 → 分数」的纯计算，不碰数据库、不做 IO
  return `
import {parentPort, workerData} from 'node:worker_threads';
const {scoreWithCorpus} = await import(workerData.mod);
parentPort.on('message', (m) => {
  try { parentPort.postMessage({ok: true, scored: scoreWithCorpus(m.corpus, m.docs)}); }
  catch (e) { parentPort.postMessage({ok: false, error: String(e && e.message || e)}); }
});
`;
}

async function getPool(moduleUrl, size) {
  const key = moduleUrl;
  let entry = pool.get(key);
  if (!entry) {
    entry = { workers: [], busy: [] };
    pool.set(key, entry);
  }
  while (entry.workers.length < size) {
    const w = new Worker(new URL("data:text/javascript," + encodeURIComponent(workerSource())), {
      type: "module",
      workerData: { mod: moduleUrl },
    });
    entry.workers.push(w);
    entry.busy.push(false);
  }
  return entry;
}

// 分片打分：把 docs 切给 N 个线程，各自用同一份全局统计算分，主线程合并排序。
// 任一线程出错就整体回退（返回 null），调用方走单线程路径——并行是优化，不是必需。
export async function parallelScore(corpus, docs) {
  const size = Math.min(MAX_WORKERS, Math.max(1, docs.length));
  if (size <= 1) return null;
  const moduleUrl = new URL("./vector-rank.mjs", import.meta.url).href;
  let entry;
  try { entry = await getPool(moduleUrl, size); } catch (e) { return null; }

  const slice = Math.ceil(docs.length / size);
  const chunks = [];
  for (let i = 0; i < size; i++) chunks.push(docs.slice(i * slice, (i + 1) * slice));

  try {
    const parts = await Promise.all(chunks.map((part, i) => runOne(entry, i, corpus, part)));
    const flat = [];
    for (const p of parts) if (p) flat.push(...p);
    flat.sort((a, b) => b.score - a.score);
    return flat;
  } catch (e) {
    return null;
  }
}

function runOne(entry, idx, corpus, docs) {
  return new Promise((resolve, reject) => {
    const w = entry.workers[idx];
    if (!w) return resolve(null);
    const onMsg = (m) => {
      w.off("message", onMsg);
      w.off("error", onErr);
      if (m && m.ok) resolve(m.scored);
      else reject(new Error(m && m.error || "worker 打分失败"));
    };
    const onErr = (e) => { w.off("message", onMsg); reject(e); };
    w.on("message", onMsg);
    w.on("error", onErr);
    // corpus 里的 parsed 是 Map 化的词频，structuredClone 支持 Map；只传需要的字段
    w.postMessage({ corpus: slimCorpus(corpus), docs });
  });
}

// 只传打分真正需要的字段：cands 已在主线程筛好，worker 不需要 df 以外的原始行。
function slimCorpus(corpus) {
  return { N: corpus.N, avgdl: corpus.avgdl, qTf: [...corpus.qTf], df: [...corpus.df] };
}

export function closePool() {
  for (const entry of pool.values()) for (const w of entry.workers) w.terminate();
  pool.clear();
}
