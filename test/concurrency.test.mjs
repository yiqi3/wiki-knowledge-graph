// test/concurrency.test.mjs —— 有上限的并发执行
//
// 守的是两件事：
//   ① 并发必须真的并行（否则优化没意义）；
//   ② 并发数必须有上限（否则上万个文件同时打开会撞 EMFILE / OOM）。
import { test } from "node:test";
import assert from "node:assert/strict";
import { mapPool, FS_CONCURRENCY, heavyGate } from "../lib/concurrency.mjs";

test("mapPool：结果顺序与输入顺序一致（不因并发而乱序）", async () => {
  const items = Array.from({ length: 50 }, (_, i) => i);
  // 故意让后面的任务先完成：顺序错乱时这个测试会失败
  const out = await mapPool(items, 8, async (n) => {
    await new Promise((r) => setTimeout(r, (50 - n) % 7));
    return n * 2;
  });
  assert.deepEqual(out, items.map((n) => n * 2));
});

test("mapPool：并发数不超过上限", async () => {
  let running = 0;
  let peak = 0;
  const items = Array.from({ length: 100 }, (_, i) => i);
  await mapPool(items, 8, async () => {
    running += 1;
    peak = Math.max(peak, running);
    await new Promise((r) => setTimeout(r, 1));
    running -= 1;
  });
  assert.ok(peak <= 8, "峰值并发不得超过上限 8，实际 " + peak);
  assert.ok(peak > 1, "必须真的并行，实际峰值 " + peak);
});

test("mapPool：任务数少于上限时按任务数开 worker，不空转", async () => {
  let peak = 0;
  let running = 0;
  await mapPool([1, 2, 3], 32, async () => {
    running += 1;
    peak = Math.max(peak, running);
    await new Promise((r) => setTimeout(r, 1));
    running -= 1;
  });
  assert.equal(peak, 3, "3 个任务最多同时跑 3 个");
});

test("mapPool：空数组直接返回空结果，不抛错", async () => {
  assert.deepEqual(await mapPool([], 8, async () => 1), []);
  assert.deepEqual(await mapPool(null, 8, async () => 1), []);
});

test("mapPool：单个任务抛错会向上传播（不静默吞掉）", async () => {
  await assert.rejects(
    () => mapPool([1, 2, 3], 2, async (n) => {
      if (n === 2) throw new Error("boom");
      return n;
    }),
    /boom/,
  );
});

test("FS_CONCURRENCY：默认并发数在合理区间（够快又不撞文件句柄上限）", () => {
  assert.ok(FS_CONCURRENCY >= 8, "太低则并发没意义");
  assert.ok(FS_CONCURRENCY <= 128, "太高则上万个文件会撞 EMFILE");
});

test("heavyGate：同一项目同时只跑一个重活（后来的排队等待）", async () => {
  const gate = heavyGate("/tmp/gate-test-" + process.pid);
  let running = 0;
  let peak = 0;
  const run = (n) => gate(async () => {
    running += 1;
    peak = Math.max(peak, running);
    await new Promise((r) => setTimeout(r, 5));
    running -= 1;
    return n;
  });
  const out = await Promise.all([run(1), run(2), run(3)]);
  assert.deepEqual(out, [1, 2, 3], "排队不丢活、结果顺序与提交顺序一致");
  assert.equal(peak, 1, "峰值并发必须是 1，实际 " + peak);
});

test("heavyGate：前一个任务抛错不会堵死后面的等待者", async () => {
  const gate = heavyGate("/tmp/gate-err-" + process.pid);
  const first = gate(async () => { throw new Error("boom"); });
  const second = gate(async () => "ok");
  await assert.rejects(() => first, /boom/);
  assert.equal(await second, "ok");
});
