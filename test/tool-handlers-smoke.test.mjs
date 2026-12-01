// test/tool-handlers-smoke.test.mjs —— 工具处理器冒烟测试
//
// 为什么需要：多个 handler 长期零测试覆盖，导致「一调用就抛 ReferenceError」
// 这类低级错误能活很久。已实际踩中两次：
//   kb_memory_read 带 topic → normalizeTopic is not defined
//   kb_init 在「知识库已存在」分支 → getSnapshotPath is not defined
// 两次根因相同：引用了未在本模块作用域建立绑定的名字（重导出不建立绑定 /
// 未从 ctx 解构）。这类错误语法检查发现不了，只有真调用才暴露。
import { test } from "node:test";
import assert from "node:assert/strict";
import fs from "node:fs";
import os from "node:os";
import path from "node:path";
import { handle } from "../lib/tools/admin.mjs";
import { ctx } from "../lib/tools/context.mjs";

// 造一个「知识库已存在」的最小项目：_index.yaml 存在即视为已初始化
function makeInitializedProject() {
  const base = fs.mkdtempSync(path.join(os.tmpdir(), "smoke-"));
  const kd = path.join(base, "wiki", "knowledge", "zh");
  fs.mkdirSync(kd, { recursive: true });
  fs.writeFileSync(path.join(kd, "_index.yaml"), "modules: {}\n");
  return base;
}

test("kb_init 在「知识库已存在」分支不得抛错", async () => {
  const base = makeInitializedProject();
  try {
    const res = await handle("kb_init", { targetPath: base }, ctx);
    assert.ok(res, "kb_init 应返回结果而非 null");
    const out = JSON.parse(res.text);
    assert.equal(out.status, "initialized", "已存在 _index.yaml 应报 initialized");
  } finally { fs.rmSync(base, { recursive: true, force: true }); }
});

test("kb_init 在「知识库不存在」分支返回 not_initialized 与下一步", async () => {
  const base = fs.mkdtempSync(path.join(os.tmpdir(), "smoke-empty-"));
  try {
    const res = await handle("kb_init", { targetPath: base }, ctx);
    const out = JSON.parse(res.text);
    assert.equal(out.status, "not_initialized");
    assert.ok(Array.isArray(out.next_steps) && out.next_steps.length > 0,
      "必须给出下一步，不能只说「没初始化」");
  } finally { fs.rmSync(base, { recursive: true, force: true }); }
});

test("kb_stats 不得抛错（引用未绑定名字的同类风险）", async () => {
  const base = fs.mkdtempSync(path.join(os.tmpdir(), "smoke-stats-"));
  try {
    const res = await handle("kb_stats", { targetPath: base }, ctx);
    assert.ok(res, "kb_stats 应返回结果");
    const out = JSON.parse(res.text);
    assert.equal(out.ok, true);
  } finally { fs.rmSync(base, { recursive: true, force: true }); }
});
