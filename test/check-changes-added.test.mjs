// test/check-changes-added.test.mjs —— G-A / G-B 回归测试
//
// 这两个是审计复核时发现的、第一轮修复漏掉的分支：
//
// G-A 纯新增文件不触发索引刷新
//     保护条件只看 changed/removed，漏了 added。
//     「新建模块/新建测试」是最常见的开发动作，所以比原 P0-1 更容易踩到。
//     症状与 P0-1 完全相同：快照记录了新文件、索引没有、下次检测「无变更」→ 永久丢失。
//
// G-B 快照损坏警告被提前 return 丢弃
//     损坏 → isFirst=true → 走首轮分支提前 return，而 snapshotCorrupt 的附加
//     写在这个 return 之后。修复代码写对了，但对调用方完全不可见，等于没修。
import { test } from "node:test";
import assert from "node:assert/strict";
import fs from "node:fs";
import os from "node:os";
import path from "node:path";

// 直接测 kb_check_changes 的处理器，需要拼出它依赖的 ctx
async function loadHandler() {
  const { ctx } = await import("../lib/tools/context.mjs");
  const mod = await import("../lib/tools/project.mjs");
  return { handler: mod.handle, ctx };
}

function makeProject() {
  const base = fs.mkdtempSync(path.join(os.tmpdir(), "ccadd-"));
  fs.mkdirSync(path.join(base, "src"), { recursive: true });
  fs.mkdirSync(path.join(base, "wiki", "memory"), { recursive: true });
  fs.writeFileSync(path.join(base, "src", "a.js"), "export const a = 1;");
  fs.writeFileSync(path.join(base, "wiki", "memory", "PROJECT.md"), "## 约定\n- x");
  return base;
}

test("G-A：纯新增文件必须触发索引刷新", async () => {
  const base = makeProject();
  try {
    const { handler, ctx } = await loadHandler();
    // 建基线
    await handler("kb_check_changes", { targetPath: base });
    // 新增一个文件
    fs.writeFileSync(path.join(base, "src", "b.js"), "export const b = 2;");
    const res = await handler("kb_check_changes", { targetPath: base });
    const out = JSON.parse(res.text);
    assert.deepEqual(out.added, ["src/b.js"], "应检测到新增");
    // 关键断言：新增必须触发索引刷新
    assert.equal(out.indexSynced, true,
      "纯新增文件也必须触发索引刷新——否则新文件永远进不了索引，快照却已记录 → 永久静默丢失");
  } finally { fs.rmSync(base, { recursive: true, force: true }); }
});

test("G-A：新增后索引里确实有这个文件（不只是标志位对）", async () => {
  const base = makeProject();
  try {
    const { handler, ctx } = await loadHandler();
    await handler("kb_check_changes", { targetPath: base });
    fs.writeFileSync(path.join(base, "src", "c.js"), "export const c = 3;");
    await handler("kb_check_changes", { targetPath: base });
    // 查索引库，确认 c.js 真的进去了
    const { DatabaseSync } = await import("node:sqlite");
    const dbPath = path.join(base, "wiki", "index", "vector", "v5", "index.db");
    assert.ok(fs.existsSync(dbPath), "索引库应已创建");
    const db = new DatabaseSync(dbPath, { readOnly: true });
    const rows = db.prepare("SELECT path FROM chunks WHERE path LIKE '%c.js%'").all();
    db.close();
    assert.ok(rows.length > 0, "新增的 c.js 必须真的写进索引，不能只有 indexSynced 标志");
  } finally { fs.rmSync(base, { recursive: true, force: true }); }
});

test("G-B：快照损坏必须报告，不能静默退化成首轮", async () => {
  const base = makeProject();
  try {
    const { handler, ctx } = await loadHandler();
    // 造一个损坏的快照
    const snapDir = path.join(base, "wiki", ".meta");
    fs.mkdirSync(snapDir, { recursive: true });
    fs.writeFileSync(path.join(snapDir, "file-snapshot.json"), "{ 这不是合法 JSON ");
    const res = await handler("kb_check_changes", { targetPath: base });
    const out = JSON.parse(res.text);
    // 损坏 → 退化成首轮建基线，但必须明确告诉调用方
    assert.equal(out.first, true, "损坏时应重建基线");
    assert.equal(out.snapshotCorrupt, true,
      "快照损坏必须报告——早期实现把警告附加在首轮 return 之后，对调用方完全不可见");
    assert.ok(out.warning && out.warning.includes("JSON"),
      "warning 应说明是 JSON 解析失败，实际：" + out.warning);
  } finally { fs.rmSync(base, { recursive: true, force: true }); }
});

test("G-B：快照不存在（真首轮）不应误报损坏", async () => {
  const base = makeProject();
  try {
    const { handler, ctx } = await loadHandler();
    const res = await handler("kb_check_changes", { targetPath: base });
    const out = JSON.parse(res.text);
    assert.equal(out.first, true);
    assert.equal(out.snapshotCorrupt, undefined,
      "文件不存在是正常首轮，不能误报成损坏");
  } finally { fs.rmSync(base, { recursive: true, force: true }); }
});
