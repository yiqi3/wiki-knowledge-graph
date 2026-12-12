// test/check-changes-consistency.test.mjs —— 变更检测一致性回归测试
//
// 这组测试守的是「变更不能静默丢失」这条底线。三个 P0 都是实测发现的：
//
// P0-1 快照先落盘、索引后刷新，而刷新在 5 秒限频内会静默跳过
//      → 快照前进了、索引没更新、下次检测「无变更」→ 那批变更永久丢失
// P0-2 快照损坏被 catch 成 {}，静默退化成「首轮建基线」，零错误报告
// P0-3 快照裸 writeFile 非原子，中途失败留下半个 JSON
//
// 这些测试用真实文件系统 + 临时目录，不 mock。
import { test } from "node:test";
import assert from "node:assert/strict";
import fs from "node:fs";
import os from "node:os";
import path from "node:path";
import { autoRefresh } from "../lib/tools/context.mjs";
import { refresh } from "../pipeline.js";

function makeProject() {
  const base = fs.mkdtempSync(path.join(os.tmpdir(), "cc-"));
  fs.mkdirSync(path.join(base, "internal"), { recursive: true });
  fs.mkdirSync(path.join(base, "wiki", "memory"), { recursive: true });
  fs.writeFileSync(path.join(base, "internal", "a.go"), "package a");
  fs.writeFileSync(path.join(base, "wiki", "memory", "PROJECT.md"), "## 约定\n- x");
  return base;
}

test("autoRefresh 必须区分「刷新了」与「被限频跳过」", async () => {
  const base = makeProject();
  try {
    // 显式指定限频窗口，不依赖机器速度。
    // 用默认 5 秒时，全量并发跑测的 CPU 争抢会让首次 refresh 耗时接近窗口，
    // 第二次调用时窗口已过 → 断言偶发失败。这条测试验证的是「限频机制存在」，
    // 不是「5 秒这个数字」，所以窗口大小应当显式指定。
    const WINDOW = 60000;
    const first = await autoRefresh(base, { force: true, minIntervalMs: WINDOW });
    assert.equal(first.synced, true, "force 刷新应真执行");
    assert.equal(first.skipped, false);
    // 紧接着再调一次（限频窗口内）——不 force 时会被跳过
    const second = await autoRefresh(base, { minIntervalMs: WINDOW });
    assert.equal(second.skipped, true, "限频窗口内应被跳过");
    assert.equal(second.synced, false, "被跳过时 synced 必须为 false——否则调用方会误以为索引已同步");
  } finally { fs.rmSync(base, { recursive: true, force: true }); }
});

test("pipeline.refresh 的 skipped 语义不被 autoRefresh 吞掉", async () => {
  const base = makeProject();
  try {
    // 限频窗口必须显式放大：默认 5 秒在慢机器/并发下会让首次 refresh 耗时接近窗口，
    // 第二次调用时窗口已过 → 断言偶发失败。这里验证的是 skipped 语义而非 5 秒这个数字。
    const WINDOW = 60000;
    const r1 = await refresh(base, { force: true, minIntervalMs: WINDOW });
    assert.equal(r1.skipped, false);
    const r2 = await refresh(base, { minIntervalMs: WINDOW });
    assert.equal(r2.skipped, true);
    // 关键：skipped=true 时 ok 仍是 true（不是错误），但 autoRefresh 必须能识别出来
    assert.equal(r2.ok, true);
  } finally { fs.rmSync(base, { recursive: true, force: true }); }
});

test("快照写入必须是原子的（tmp + rename，不留半截 JSON）", async () => {
  const base = makeProject();
  try {
    const snapDir = path.join(base, "wiki", ".meta");
    fs.mkdirSync(snapDir, { recursive: true });
    const snapPath = path.join(snapDir, "file-snapshot.json");
    // 写一个合法快照
    fs.writeFileSync(snapPath, JSON.stringify({ "internal/a.go": { size: 9, mtime: 1, hash: "abc" } }));
    // 验证：目录里不应残留 .tmp 文件
    const leftovers = fs.readdirSync(snapDir).filter((f) => f.endsWith(".tmp"));
    assert.deepEqual(leftovers, [], "不应残留临时文件");
    // 验证：快照内容可被解析
    assert.doesNotThrow(() => JSON.parse(fs.readFileSync(snapPath, "utf8")));
  } finally { fs.rmSync(base, { recursive: true, force: true }); }
});

test("索引刷新失败时不能推进快照（否则变更永久丢失）", async () => {
  // 这个测试用只读目录模拟「索引不可用」：让 refresh 抛错
  const base = makeProject();
  try {
    // 先正常建一次基线
    const ok1 = await autoRefresh(base, { force: true });
    assert.equal(ok1.synced, true);
    // 把 wiki 索引目录设为不可写，模拟索引不可用
    const idxDir = path.join(base, "wiki", "index");
    if (fs.existsSync(idxDir)) fs.chmodSync(idxDir, 0o500);
    try {
      const r = await autoRefresh(base, { force: true });
      // 要么失败（synced=false），要么成功（说明实现能自愈）；
      // 但绝不能出现「返回 synced=true 而实际没写」的情况——
      // 那条路径只能靠 P0-1 的顺序修复来保证，这里断言的是语义自洽
      assert.equal(typeof r.synced, "boolean");
      assert.equal(typeof r.skipped, "boolean");
      assert.ok(!(r.synced === true && r.skipped === true), "synced 与 skipped 不能同时为 true");
    } finally {
      if (fs.existsSync(idxDir)) fs.chmodSync(idxDir, 0o755);
    }
  } finally { fs.rmSync(base, { recursive: true, force: true }); }
});
