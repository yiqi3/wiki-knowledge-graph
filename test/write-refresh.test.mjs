// test/write-refresh.test.mjs —— 写入后索引必须立刻可见 + 工具处理器不得引用未定义变量
//
// 两个都是「工具返回成功但实际没生效」或「一调用就抛错」级别的问题，
// 且都是真实调用才发现的（235 项测试当时全绿）。
//
// 问题 1：写入路径没传 force，撞上 pipeline.refresh 的 5 秒限频
//   pipeline.js 的 refresh 有 minIntervalMs=5000，限频内返回 { skipped: true } 且什么都不做。
//   写入工具此前全部调裸 autoRefresh → 连续两次写入（间隔 <5s）时第二次索引刷新被静默跳过：
//   工具返回成功，但新内容搜不到，也没有任何提示。
//   实测：两次 refresh 间隔 0ms → 第二次 skipped=true。
//
// 问题 2：kb_rollback 抛 ReferenceError: autoRefresh is not defined
//   admin.mjs 的 ctx 解构漏了 autoRefresh，但代码里在用它。
//   实测该工具此前完全不可用（kb_cleanup 因默认走 dryRun 分支而未被发现）。
import { test } from "node:test";
import assert from "node:assert/strict";
import fs from "node:fs";
import os from "node:os";
import path from "node:path";
import * as mem from "../lib/tools/memory.mjs";
import * as admin from "../lib/tools/admin.mjs";
import { search } from "../vector.js";
import { refresh } from "../pipeline.js";

function makeProject() {
  const base = fs.mkdtempSync(path.join(os.tmpdir(), "wr-"));
  fs.mkdirSync(path.join(base, "src"), { recursive: true });
  fs.mkdirSync(path.join(base, "wiki", "memory"), { recursive: true });
  fs.writeFileSync(path.join(base, "src", "a.js"), "export const a = 1;");
  fs.writeFileSync(path.join(base, "wiki", "memory", "PROJECT.md"),
    "## 已有\n- **结论**：x\n- **文件**：src/a.js\n- **更新**：2026-12-01");
  return base;
}

test("限频确实存在（先确认问题真实）", async () => {
  const base = makeProject();
  try {
    // 显式传大窗口（60s），不依赖机器速度。
    // 原实现用默认 5000ms，全量并发跑测时 CPU 争抢会让首次 refresh 耗时接近或超过
    // 5 秒，第二次调用时窗口已过 → 断言偶发失败。
    // 这条测试要验证的是「限频机制存在」，不是「5 秒这个数字」，
    // 所以窗口大小应显式指定，避免把测试绑死在机器性能上。
    const WINDOW = 60000;
    await refresh(base, { force: true, minIntervalMs: WINDOW });
    const second = await refresh(base, { minIntervalMs: WINDOW }); // 无 force，紧接上一次
    assert.equal(second.skipped, true,
      "限频窗口内无 force 的 refresh 应被跳过——这是问题 1 的根因");
  } finally { fs.rmSync(base, { recursive: true, force: true }); }
});

test("连续写入后每次都能立刻搜到（限频已被 refreshAfterWrite 绕过）", async () => {
  const base = makeProject();
  try {
    for (const topic of ["主题甲", "主题乙", "主题丙"]) {
      const w = await mem.handle("kb_memory_write", {
        targetPath: base, scope: "project", topic,
        conclusion: "结论" + topic, sources: ["src/a.js"],
      });
      assert.ok(!w.isError, "写入应成功：" + w.text);
      const s = await search(base, topic, { topN: 3, kind: "memory" });
      assert.ok(s.total > 0,
        topic + " 写入成功但立刻搜不到——写入路径必须保证索引立即可见（限频不能吞掉显式写入）");
    }
  } finally { fs.rmSync(base, { recursive: true, force: true }); }
});

test("kb_rollback 不抛 ReferenceError，且能真的恢复内容", async () => {
  const base = fs.mkdtempSync(path.join(os.tmpdir(), "rb-"));
  try {
    const K = path.join(base, "wiki", "knowledge", "zh");
    fs.mkdirSync(K, { recursive: true });
    const card = [
      "---", "kind: business_term", "name: 卡", "category: 术语",
      "scope:", "  - '**'", "source_files:", "  - x.go", "---",
      "# 卡", "x".repeat(250),
    ].join("\n");
    fs.writeFileSync(path.join(K, "a.md"), card);
    fs.writeFileSync(path.join(K, "a.md.bak"), "这是旧版本内容");

    // 早期实现在这里抛 ReferenceError: autoRefresh is not defined
    const r = await admin.handle("kb_rollback", { targetPath: base, relPath: "knowledge/zh/a.md" });
    assert.ok(!r.isError, "kb_rollback 不应失败：" + r.text);
    const content = fs.readFileSync(path.join(K, "a.md"), "utf8");
    assert.ok(content.includes("这是旧版本内容"), "内容必须真的被恢复");
  } finally { fs.rmSync(base, { recursive: true, force: true }); }
});

test("kb_cleanup 非 dryRun 分支也不抛 ReferenceError", async () => {
  const base = fs.mkdtempSync(path.join(os.tmpdir(), "cl-"));
  try {
    const K = path.join(base, "wiki", "knowledge", "zh");
    fs.mkdirSync(K, { recursive: true });
    // 空壳卡：source_files 全部不存在
    fs.writeFileSync(path.join(K, "shell.md"), [
      "---", "kind: business_term", "name: 空壳", "category: 术语",
      "scope:", "  - '**'", "source_files:", "  - nonexistent/xyz.go", "---",
      "# 空壳", "y".repeat(250),
    ].join("\n"));
    const r = await admin.handle("kb_cleanup", { targetPath: base, dryRun: false });
    assert.ok(!r.isError, "kb_cleanup 不应失败：" + r.text);
    const out = JSON.parse(r.text);
    assert.ok(Array.isArray(out.moved), "应返回归档清单");
  } finally { fs.rmSync(base, { recursive: true, force: true }); }
});
