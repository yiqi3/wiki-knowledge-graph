// test/semantic-partial-vec.test.mjs —— 向量不齐时不得做「部分融合」
//
// 守的是一次真实事故（2026-12-12）：索引里只有一小部分条目有向量（向量化在中途失败），
// 语义融合却照常运行 → 有向量的条目拿到 0.6 语义分，没向量的上限只有 0.4×词袋分，
// top5 被那几条有向量的占满，期望文件全被挤出去。
// 现象：hitRate 从 0.9 掉到 0.1；而「语义确实改变了排序」那条测试照样通过，
// 于是看起来像检索质量退化，实际是索引没补齐。
// 正确行为：向量不齐就整次不融合（降级纯词袋），并把原因报给调用方。
import { test } from "node:test";
import assert from "node:assert/strict";
import fs from "node:fs";
import os from "node:os";
import path from "node:path";
import { DatabaseSync } from "node:sqlite";
import { ensureFresh } from "../lib/vector-index.mjs";
import { search, indexPath } from "../vector.js";
import { getEmbedder } from "../embedding.js";

// 两个文件共享一个标记词，保证查询时它们同时进入候选窗口——
// 否则「只有一条候选」时向量天然齐全，测不出部分融合。
const SRC_A = "export function alphaFn() { return 1; }\n// 配置加载 与 校验 commonMarker\n";
const SRC_B = "export const betaToken = 2;\n// 定时任务 调度 队列 commonMarker\n";

function makeRepo() {
  const base = fs.mkdtempSync(path.join(os.tmpdir(), "partial-vec-"));
  fs.mkdirSync(path.join(base, "src"), { recursive: true });
  fs.writeFileSync(path.join(base, "src", "a.js"), SRC_A);
  fs.writeFileSync(path.join(base, "src", "b.js"), SRC_B);
  return base;
}

// 模拟「向量化跑到一半失败」：把某条记录的向量抹掉，其余保持有向量
function dropVec(base, rel) {
  const db = new DatabaseSync(indexPath(base));
  try { db.prepare("UPDATE chunks SET vec = NULL WHERE path = ?").run(rel); } finally { db.close(); }
}

test("向量齐时语义参与排序；向量不齐时整次降级为纯词袋并报出原因", async (t) => {
  // 语义是可选增强：本机没有可用模型时这条测试无从谈起，跳过而不是失败
  if (!(await getEmbedder())) {
    t.skip("本机无可用 embedding，跳过（语义是可选增强，不影响词袋检索）");
    return;
  }
  const base = makeRepo();
  const idx = await ensureFresh(base, { force: true });
  assert.equal(idx.vectorPending || 0, 0, "建索引后向量必须补齐，否则后续断言前提不成立");

  const q = "commonMarker 配置 调度";
  const full = await search(base, q, { topN: 5 });
  assert.equal(full.hits.length, 2, "两条候选都要在窗口内，才能验证部分融合");
  assert.equal(full.semantic, true, "向量齐时语义通道必须真的参与排序");
  assert.equal(full.semanticSkipped, undefined, "向量齐时不该报降级");

  // 抹掉其中一条的向量：现在是「部分向量」状态
  dropVec(base, "src/b.js");
  const partial = await search(base, q, { topN: 5 });
  assert.equal(partial.semantic, undefined,
    "向量不齐时不得报告语义生效——部分融合会把缺向量的条目系统性挤出前几名");
  assert.equal(partial.semanticSkipped, "vectors_incomplete",
    "必须说明降级原因是向量不齐，否则调用方只会看到结果变差");
  assert.equal(partial.hits.length, 2, "降级为纯词袋后候选不得凭空消失");
});

// 守的是「一次失败永久留洞」：重建时文件没变就被跳过，跳过条件若不看「有没有向量」，
// 缺向量的行再也不会回到补算队列，缺口永远补不上（实测 hitRate 永久停在 0.1）。
test("文件没变但缺向量：下次建索引必须自动补上，不用人工全量强制重建", async (t) => {
  if (!(await getEmbedder())) {
    t.skip("本机无可用 embedding，跳过");
    return;
  }
  const base = makeRepo();
  await ensureFresh(base, { force: true });
  // 模拟「上次向量化失败留下的洞」：文件内容与 mtime 都不动，只抹掉向量
  dropVec(base, "src/b.js");
  const before = await search(base, "commonMarker 配置 调度", { topN: 5 });
  assert.equal(before.semanticSkipped, "vectors_incomplete", "抹掉后应处于降级状态");

  // 什么都不改，直接再建一次索引：必须把洞补上
  const again = await ensureFresh(base);
  assert.equal(again.vectorPending, undefined, "重建后不得仍有缺向量的条目");
  assert.ok(again.vectorized >= 1, "缺向量的条目应被重新计算，而不是按「文件没变」跳过");
  const after = await search(base, "commonMarker 配置 调度", { topN: 5 });
  assert.equal(after.semantic, true, "补齐后语义通道应恢复参与排序");
  assert.equal(after.semanticSkipped, undefined, "补齐后不该再报降级");
});

test("ensureFresh 必须报出没补上向量的条数", async (t) => {
  if (!(await getEmbedder())) {
    t.skip("本机无可用 embedding，跳过");
    return;
  }
  const base = makeRepo();
  const idx = await ensureFresh(base, { force: true });
  // 补齐时不得出现这个字段（出现即代表有条目没向量）
  assert.equal(idx.vectorPending, undefined, "向量齐全时不应报 vectorPending");
  assert.ok(idx.vectorized > 0 || idx.vectorReused > 0, "要么新算了向量，要么复用了旧向量");
});
