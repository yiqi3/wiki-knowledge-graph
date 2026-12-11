// test/vector-parallel.test.mjs —— 并行打分的正确性（比速度重要）
//
// 并行是优化不是必需：它必须与单线程给出**逐位一致**的排序，否则宁可不用。
// 断言用「结果相同」而不是「更快」——耗时断言在慢机器上必然误报。
import { test } from "node:test";
import assert from "node:assert/strict";
import { buildCorpus, rankRows, applyExactTier } from "../lib/vector-rank.mjs";
import { parallelScore, PARALLEL_MIN_DOCS, closePool } from "../lib/vector-parallel.mjs";
import { tokenize } from "../lib/vector-text.mjs";

function makeRows(n) {
  const rows = [];
  for (let i = 0; i < n; i++) {
    // 每条都必须含查询词，否则进不了候选集，测不到并行分支
    const text = `第${i}号文档 登录 设计 索引 检索 路径 安全 记忆 知识库 漂移` + (i % 7 === 0 ? " 认证 会话" : "");
    rows.push({ path: "src/f" + i + ".js", kind: "source", tokens: JSON.stringify(tokenize(text)) });
  }
  return rows;
}

test("并行与单线程的前 10 名完全一致（含分数）", async () => {
  const rows = makeRows(PARALLEL_MIN_DOCS + 60);
  const corpus = buildCorpus(rows, "登录设计");
  assert.ok(corpus.cands.length >= PARALLEL_MIN_DOCS, "样本必须超过并行阈值，否则测不到并行路径");

  const single = rankRows(rows, "登录设计", "tfidf", null);
  const par = applyExactTier(await parallelScore(corpus, corpus.cands), corpus);
  assert.ok(par, "并行必须返回结果（返回 null 表示回退单线程，本测试就没意义了）");

  const top = (arr) => arr.slice(0, 10).map((h) => [h.path, +h.score.toFixed(6)]);
  assert.deepEqual(top(par), top(single), "并行排序的前 10 名（含分数）必须与单线程一致");
});

test("候选数低于阈值时不启用并行（小库不该付线程开销）", async () => {
  const rows = makeRows(20);
  const corpus = buildCorpus(rows, "登录设计");
  assert.ok(corpus.cands.length < PARALLEL_MIN_DOCS);
  // 调用方（search）按这个判据决定走不走并行；这里钉死判据本身
  assert.equal(typeof PARALLEL_MIN_DOCS, "number");
  assert.ok(PARALLEL_MIN_DOCS > 0);
});

test("并行结果为空时调用方能安全回退", async () => {
  // 空候选集：并行不该抛错，返回空数组即可
  const out = await parallelScore({ N: 0, avgdl: 0, qTf: [], df: [] }, []);
  assert.ok(out === null || Array.isArray(out), "空输入必须安全返回，不得抛错");
  closePool();
});
