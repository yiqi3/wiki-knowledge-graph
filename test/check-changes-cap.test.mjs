// test/check-changes-cap.test.mjs —— kb_check_changes 返回体的清单截断
//
// 守的是实测事故：api.yiqion.cn（1566 个源码文件、积压 1143 处变更）调用
// kb_check_changes 时返回体 45.8KB，其中 38.9KB 是文件名清单（85%），
// 真正可执行的「受影响产物」只有 2.4KB。项目越大、积压越久，返回体越膨胀，
// agent 读进上下文既慢又挤掉真正要看的字段。
//
// 三条硬约束：
//   ① total 与 *Total 必须是截断前的真实总数（不得冒充）；
//   ② changed/added/removed 必须仍是数组（旧调用方不能崩）；
//   ③ 截断必须显式告知，并给出取全量的办法。
import { test } from "node:test";
import assert from "node:assert/strict";
import fs from "node:fs";
import os from "node:os";
import path from "node:path";
import { check, makeProject, writeCard } from "./_fixtures.mjs";

test("大批量变更时清单被截断，但总数如实给出", async () => {
  const base = makeProject();
  try {
    writeCard(base, "核心", "A模块", ["src/a.js"]);
    await check(base); // 建基线
    // 造 120 个新增文件，远超 50 条的展示上限
    for (let i = 0; i < 120; i++) {
      fs.writeFileSync(path.join(base, "src", "n" + i + ".js"), "export const n" + i + " = 1;\n");
    }
    const { out } = await check(base);
    // 真实总数不能被截断后的长度冒充
    assert.equal(out.total, 120, "total 必须是真实总数");
    assert.equal(out.addedTotal, 120);
    // 展示被截断
    assert.equal(out.added.length, 50);
    assert.ok(Array.isArray(out.added), "added 必须仍是数组");
    // 截断事实必须显式告知
    assert.ok(out.truncated, "必须有 truncated 字段");
    assert.equal(out.truncated.added, 70);
    assert.match(out.truncatedNote, /scope/);
  } finally { fs.rmSync(base, { recursive: true, force: true }); }
});

test("变更量不大时不产生截断噪音（不破坏既有返回形状）", async () => {
  const base = makeProject();
  try {
    writeCard(base, "核心", "A模块", ["src/a.js"]);
    await check(base);
    fs.writeFileSync(path.join(base, "src", "a.js"), "export const a = 111;\n");
    const { out } = await check(base);
    assert.deepEqual(out.changed, ["src/a.js"]);
    assert.equal(out.changedTotal, 1);
    assert.equal(out.truncated, undefined, "没超上限就不该有 truncated");
    assert.equal(out.truncatedNote, undefined);
    // 旧字段一个不少（向后兼容是硬要求）
    for (const k of ["first", "total", "changed", "added", "removed", "affected", "indexSynced"]) {
      assert.ok(k in out, "旧字段 " + k + " 必须保留");
    }
  } finally { fs.rmSync(base, { recursive: true, force: true }); }
});

test("affected 也受上限约束，且截断信息不得混进源码映射", async () => {
  const base = makeProject();
  try {
    // 60 张卡片各引用一个源码 → affected.changed 会有 60 个条目
    for (let i = 0; i < 60; i++) {
      writeCard(base, "核心", "卡" + i, ["src/a.js"]);
      writeCard(base, "核心", "源" + i, ["src/f" + i + ".js"]);
      fs.writeFileSync(path.join(base, "src", "f" + i + ".js"), "export const f" + i + " = 1;\n");
    }
    await check(base);
    for (let i = 0; i < 60; i++) {
      fs.writeFileSync(path.join(base, "src", "f" + i + ".js"), "export const f" + i + " = 2;\n");
    }
    const { out } = await check(base);
    assert.equal(out.changedTotal, 60);
    assert.ok(Object.keys(out.affected.changed).length <= 50, "affected 也必须截断");
    // 关键：truncated 必须在顶层，不能被当成一个叫 truncated 的源码文件
    assert.equal(out.affected.changed.truncated, undefined);
    assert.ok(out.affected.truncated, "affected 的截断信息在顶层");
  } finally { fs.rmSync(base, { recursive: true, force: true }); }
});
