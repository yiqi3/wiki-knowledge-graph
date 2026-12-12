// test/retrieval-eval.test.mjs —— 检索质量评测（hitRate / MRR）
//
// 这是本项目的「可验证性」基础设施。此前所有检索改动都靠「跑几个查询看看」判断，
// 没有量化指标 → 改好改坏靠主观、无法回归、无法向使用者证明。
//
// 两个指标：
//   hitRate —— 期望文件出现在 topK 里的查询占比（召回）
//   MRR     —— 平均倒数排名，期望文件排第 1 得 1.0，第 2 得 0.5…（排序质量）
//
// 断言策略：只断言 hard:true 的查询必须命中。hard:false 的用于观察趋势，
// 不做硬断言——否则基准会变成「为了通过而调低标准」的摆设。
//
// 另外把当前分数打印出来，方便改动前后对比（不通过时也能看到具体数值）。
//
// 基准数据在 test/fixtures/eval-queries.json，字段含义：
//   query  —— 检索语句（刻意用同义词，因为这是词袋弱项、语义强项）
//   expect —— 期望命中的文件路径（命中任一即可）
//   why    —— 该条为什么应该命中（防止后人瞎改基准）
//   hard   —— 是否必须命中；false 表示「理想但当前做不到」，只统计不失败
import { test } from "node:test";
import assert from "node:assert/strict";
import fs from "node:fs";
import path from "node:path";
import { fileURLToPath } from "node:url";
import { search } from "../vector.js";
import { ensureFresh } from "../lib/vector-index.mjs";

const HERE = path.dirname(fileURLToPath(import.meta.url));
const REPO = path.resolve(HERE, "..");
const TOPK = 5;

// 索引必须先建：wiki/index/ 是派生产物，不进版本库，新 clone 下来是空的。
// 不建索引时 search 返回 0 条，评测会得出 hitRate=0% 的假结论——
// 这不是检索坏了，是没索引。放在评测前显式建一次，让「clone → npm test」可直接跑通。
let indexed = null;
async function ensureIndexed() {
  if (!indexed) indexed = ensureFresh(REPO, { force: true });
  return indexed;
}

// 基线是在「词袋 + 语义」这套配置下测出来的。本机没有可用 embedding 时，
// 测的是另一套配置，报红会被误读成检索退化 → 明确跳过并说明原因。
// 但「有 embedding 却只补了一部分向量」是索引缺陷，必须报错（见下面 vectorPending 断言）：
// 部分向量会让语义融合不公平，表现为 hitRate 掉到 0.1（test/semantic-partial-vec.test.mjs 有回归）。
async function requireSemantic(t) {
  const idx = await ensureIndexed();
  if (!idx?.embedding?.enabled) {
    t.skip(`无可用 embedding（${idx?.embedding?.reason || "未知原因"}），hitRate/MRR 基线只在语义可用时成立`);
    return null;
  }
  return idx;
}

function loadQueries() {
  const raw = fs.readFileSync(path.join(HERE, "fixtures", "eval-queries.json"), "utf8");
  return JSON.parse(raw);
}

// 命中判定：期望路径与返回路径按后缀匹配。
// 用后缀而非全等，是因为索引里存的是相对路径，而基准里可能写更短的形式。
function matches(hitPath, expectPath) {
  const a = String(hitPath).replace(/^\/+/, "");
  const b = String(expectPath).replace(/^\/+/, "");
  return a === b || a.endsWith("/" + b) || b.endsWith("/" + a);
}

async function evalOnce(queries, opts) {
  await ensureIndexed();
  let hits = 0, rrSum = 0;
  const details = [];
  for (const q of queries) {
    const r = await search(REPO, q.query, { topN: TOPK, ...opts });
    const paths = (r.hits || []).map((h) => h.path);
    const rank = paths.findIndex((p) => q.expect.some((e) => matches(p, e))) + 1;
    if (rank > 0) { hits++; rrSum += 1 / rank; }
    details.push({ query: q.query, hard: q.hard, rank, top: paths[0] || null });
  }
  return {
    hitRate: hits / queries.length,
    mrr: rrSum / queries.length,
    details,
  };
}

test("检索质量基线：hard 查询必须命中（hitRate / MRR 报告）", async (t) => {
  const idx = await requireSemantic(t);
  if (!idx) return;
  // 索引向量没补齐时先报索引问题：否则会被当成检索退化去调权重，方向完全错
  assert.equal(idx.vectorPending || 0, 0,
    `索引有 ${idx.vectorPending} 条没补上向量，语义融合会不公平，请先修好向量化再评检索质量`);
  const queries = loadQueries();
  const hard = queries.filter((q) => q.hard);
  const res = await evalOnce(hard, {});

  // 打印明细：失败时能直接看出是哪条没命中、命中了什么
  const missed = res.details.filter((d) => d.rank === 0);
  console.log(`\n[评测] hard 查询 ${hard.length} 条  hitRate=${(res.hitRate * 100).toFixed(1)}%  MRR=${res.mrr.toFixed(3)}`);
  for (const d of res.details) {
    console.log(`  ${d.rank > 0 ? "✓ #" + d.rank : "✗   "}  ${d.query}  →  ${d.top || "(无结果)"}`);
  }

  // 基线守卫，不是「必须全中」。
  //
  // 当前实测基线：hitRate 80%（10 条 hard 中 8 条命中）、MRR 0.600。
  // 已知未命中的 2 条：
  //   「记忆太多放不下怎么办」→ 期望 lib/memory.mjs（实际命中 wiki/memory/PROJECT.md）
  //   「如何避免知识过期」  → 期望 lib/memory-expiry.mjs（实际命中 drift-hint.mjs）
  // 根因是语义分偏低、区分度不足（bge-small 的固有局限）。
  //
  // 这里断言「不得低于基线」而不是「必须 100%」：
  // 后者会逼着后人为了通过而放宽基准（把 expect 改宽），基准就成了摆设。
  // 真实做法是：先钉住基线防退化，再靠 rerank 等改进去提升它。
  //
  // 基线演进（都有实测记录，别凭印象改）：
  //   建库前 80% / 0.625 → 建库并给知识产物加权后 90% / 0.708（当时未复核，实际 0.658）
  //   → 清掉索引脏条目后一度到 0.767 → 项目记忆涨大后掉回 0.658
  //   → 项目记忆权重 3.0 降到 2.0 后恢复 0.767，基线从此定在 0.7。
  // 基线只允许上调，不允许为了通过而下调——下调等于承认退化。
  // 注意：命中率与排序质量是两件事。曾出现「hitRate 90% 达标、MRR 不达标」，
  // 只盯命中率会漏掉排序退化。
  const BASELINE_HIT_RATE = 0.9;
  const BASELINE_MRR = 0.7;
  assert.ok(res.hitRate >= BASELINE_HIT_RATE,
    `hitRate 不得低于基线 ${BASELINE_HIT_RATE}，实际 ${res.hitRate.toFixed(2)}`
      + `；未命中：${missed.map((m) => m.query).join(" / ")}`);
  assert.ok(res.mrr >= BASELINE_MRR,
    `MRR 不得低于基线 ${BASELINE_MRR}，实际 ${res.mrr.toFixed(3)}`);
});

test("语义通道必须真的改变至少一部分结果（防止语义形同虚设）", async (t) => {
  // 这条守的是实测过的缺陷：语义融合跑了但结果不变，说明融合没生效。
  // 不是要求「改变越多越好」——只要求「不是 0」。
  const idx = await requireSemantic(t);
  if (!idx) return;
  const queries = loadQueries();
  let changed = 0;
  for (const q of queries) {
    const a = await search(REPO, q.query, { topN: TOPK, semantic: true });
    const b = await search(REPO, q.query, { topN: TOPK, semantic: false });
    const ap = (a.hits || []).map((h) => h.path).join("|");
    const bp = (b.hits || []).map((h) => h.path).join("|");
    if (ap !== bp) changed++;
  }
  console.log(`\n[评测] 语义改变排序的查询：${changed}/${queries.length}`);
  assert.ok(changed > 0,
    "语义通道没有改变任何查询的结果——说明融合没真正生效（曾经踩过这个坑）");
});
