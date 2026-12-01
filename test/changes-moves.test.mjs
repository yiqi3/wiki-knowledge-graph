// test/changes-moves.test.mjs —— 移动检测（kb_check_changes 的 moved 字段）
//
// 判据是「内容 hash 相同的一删一增」：零新增数据结构（快照里已有 hash），
// 对非 git 目录同样有效（审计 §3.1 选择它而不是 git --name-status 的理由）。
//
// 这里钉死两类边界：
//   真移动要配上（含「先新增、再改名」——依赖新增时就把 hash 记进快照）
//   内容不同不得配对（宁可报成 added+removed，也不臆造配对）
import { test } from "node:test";
import assert from "node:assert/strict";
import fs from "node:fs";
import path from "node:path";
import { check, makeProject, writeCard } from "./_fixtures.mjs";

test("移动检测：改名一个文件 → moved 里出现配对（from/to/productsNeedUpdate）", async () => {
  const base = makeProject();
  try {
    writeCard(base, "核心", "A模块", ["src/a.js"]);
    await check(base);
    // 纯改名：内容一字不改，hash 相同
    fs.renameSync(path.join(base, "src", "a.js"), path.join(base, "src", "renamed.js"));
    const { out } = await check(base);
    assert.ok(Array.isArray(out.moved), "moved 字段必须存在");
    assert.equal(out.moved.length, 1, "改名必须被识别为移动，而不是 1 删 1 增");
    assert.equal(out.moved[0].from, "src/a.js");
    assert.equal(out.moved[0].to, "src/renamed.js");
    // 引用老路径的产物要一起告知（它们需要改 source_files）
    assert.deepEqual(out.moved[0].productsNeedUpdate, ["knowledge/zh/核心/A模块.md"]);
    // 向后兼容：removed/added 仍如实列出（不因配对而剔除）。
    // 只读这两个字段的既有调用方必须继续看到「老路径消失 / 新路径出现」这个事实，
    // 否则会漏掉本该做的知识清理——moved 是并行补充，不是替换。
    assert.deepEqual(out.removed, ["src/a.js"], "removed 仍如实列出老路径（向后兼容）");
    assert.deepEqual(out.added, ["src/renamed.js"], "added 仍如实列出新路径（向后兼容）");
  } finally { fs.rmSync(base, { recursive: true, force: true }); }
});

test("移动检测：删除 + 新增不同内容 → 不出现在 moved（宁可误报也不臆造配对）", async () => {
  const base = makeProject();
  try {
    await check(base);
    fs.rmSync(path.join(base, "src", "a.js"));
    fs.writeFileSync(path.join(base, "src", "totally-different.js"), "export const zzz = 999;\n");
    const { out } = await check(base);
    assert.deepEqual(out.moved, [], "内容不同的删除+新增不得配对成移动");
    assert.deepEqual(out.removed, ["src/a.js"]);
    assert.deepEqual(out.added, ["src/totally-different.js"]);
  } finally { fs.rmSync(base, { recursive: true, force: true }); }
});

test("移动检测：先新增、再改名，也能配对（新增时就把 hash 记进快照）", async () => {
  const base = makeProject();
  try {
    await check(base);
    // 第一次：纯新增（此时没有任何 removed）→ 快照里必须已带 hash
    fs.writeFileSync(path.join(base, "src", "later.js"), "export const later = 7;\n");
    await check(base);
    // 第二次：把刚新增的文件改名
    fs.renameSync(path.join(base, "src", "later.js"), path.join(base, "src", "later2.js"));
    const { out } = await check(base);
    assert.equal(out.moved.length, 1,
      "新增时就该记下 hash，否则「新加的文件」被改名时永远配不上对");
    assert.equal(out.moved[0].from, "src/later.js");
    assert.equal(out.moved[0].to, "src/later2.js");
  } finally { fs.rmSync(base, { recursive: true, force: true }); }
});

test("移动检测：detectMoves=false 时不配对，退回 added/removed", async () => {
  const base = makeProject();
  try {
    await check(base);
    fs.renameSync(path.join(base, "src", "a.js"), path.join(base, "src", "moved.js"));
    const { out } = await check(base, { detectMoves: false });
    assert.equal(out.moved, undefined, "detectMoves=false 时不做配对，也不产出 moved");
    assert.deepEqual(out.removed, ["src/a.js"]);
    assert.deepEqual(out.added, ["src/moved.js"]);
  } finally { fs.rmSync(base, { recursive: true, force: true }); }
});

test("移动检测：同内容多对多时按路径相似度配对，不凭空凑对", async () => {
  const base = makeProject();
  try {
    // 两个内容完全相同的文件（a.js 与新建的 dup.js 同内容）
    fs.writeFileSync(path.join(base, "src", "dup.js"), "export const a = 1;\n");
    await check(base);
    // 同时把两个同内容文件搬到新目录：配对结果必须是「同名前缀优先」
    fs.mkdirSync(path.join(base, "src", "lib"), { recursive: true });
    fs.renameSync(path.join(base, "src", "a.js"), path.join(base, "src", "lib", "a.js"));
    fs.renameSync(path.join(base, "src", "dup.js"), path.join(base, "src", "lib", "dup.js"));
    const { out } = await check(base);
    const pairs = out.moved.map((m) => m.from + "->" + m.to).sort();
    assert.deepEqual(pairs, ["src/a.js->src/lib/a.js", "src/dup.js->src/lib/dup.js"],
      "同内容多对多时，文件名相同的应优先配对");
  } finally { fs.rmSync(base, { recursive: true, force: true }); }
});
