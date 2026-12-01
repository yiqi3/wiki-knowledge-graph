// test/changes-traversal.test.mjs —— 影响分析的越界引用防护
//
// 产物内容（卡片/页面的 source_files、cite）是用户或 AI 写入的，属于**不可信输入**。
// 实测早期实现有两个问题：
//   ① possibly_stale 会用仓库外文件的 mtime 伪造「知识过期」结论
//   ② orphaned 的 missingSources 原样回显 ../../../../etc/passwd
//      —— 等于给了一条「读任意路径」的回显通道
//
// 正确行为：越界引用不参与任何判定，且**不回显原文**。
// 调用方只需要知道「有 N 条引用越界、不予采信」，不需要知道它指向哪。
import { test } from "node:test";
import assert from "node:assert/strict";
import fs from "node:fs";
import os from "node:os";
import path from "node:path";
import * as changes from "../lib/tools/changes.mjs";

function makeProjectWithEvilCard() {
  const base = fs.mkdtempSync(path.join(os.tmpdir(), "trav-"));
  fs.mkdirSync(path.join(base, "src"), { recursive: true });
  fs.mkdirSync(path.join(base, "wiki", "memory"), { recursive: true });
  fs.mkdirSync(path.join(base, "wiki", "knowledge", "zh", "恶意"), { recursive: true });
  fs.writeFileSync(path.join(base, "src", "a.js"), "x");
  // 恶意卡片：一条越界引用 + 一条不存在的仓库内引用
  fs.writeFileSync(path.join(base, "wiki", "knowledge", "zh", "恶意", "evil.md"), [
    "---", "name: evil", "category: 模块概述",
    "scope:", "  - 'src/**'",
    "source_files:", "  - ../../../../etc/passwd", "  - src/gone.js",
    "---", "正".repeat(150),
  ].join("\n"));
  return base;
}

test("越界引用不得被回显（/etc/passwd 之类）", async () => {
  const base = makeProjectWithEvilCard();
  try {
    await changes.handle("kb_check_changes", { targetPath: base });
    await new Promise((r) => setTimeout(r, 20));
    fs.writeFileSync(path.join(base, "src", "a.js"), "changed!");
    const res = await changes.handle("kb_check_changes", { targetPath: base, analyze: true });
    assert.ok(!res.text.includes("/etc/passwd"),
      "越界路径绝不能出现在返回里——产物是不可信输入，回显等于开放任意路径读取");
    assert.ok(!res.text.includes(".."), "相对越界片段也不应回显");
  } finally { fs.rmSync(base, { recursive: true, force: true }); }
});

test("越界引用不参与悬空判定，只报仓库内的缺失", async () => {
  // 直接测 orphanedOf 的判定语义：不改产物、不走变更检测，
  // 避免依赖「该卡片是否被本次变更命中」这类无关条件。
  const base = makeProjectWithEvilCard();
  try {
    const { analyzeImpact } = await import("../lib/impact.mjs");
    // affected 的形状：{ <source>: { <source>: [product...] } }
    // 产物从 affected 里推导，所以这里显式声明「evil.md 被 src/a.js 牵涉到」
    const r = await analyzeImpact({
      targetPath: base,
      changed: ["src/a.js"], added: [], removed: [],
      affected: { "src/a.js": { "src/a.js": ["knowledge/zh/恶意/evil.md"] } },
      srcMap: new Map([["src/a.js", new Set(["knowledge/zh/恶意/evil.md"])]]),
    });
    const item = (r.orphaned || []).find((o) => o.product.includes("evil"));
    assert.ok(item, "应报出该产物的悬空引用（src/gone.js 确实不存在）");
    assert.deepEqual(item.missingSources, ["src/gone.js"],
      "missingSources 只能含仓库内路径");
    assert.equal(item.outOfBoundRefs, 1,
      "越界引用应单独计数，供调用方知道「有引用不可采信」");
    assert.ok(!JSON.stringify(r).includes("passwd"), "越界路径不得出现在任何字段");
  } finally { fs.rmSync(base, { recursive: true, force: true }); }
});

test("越界引用不得用于伪造「知识过期」结论", async () => {
  const base = makeProjectWithEvilCard();
  try {
    await changes.handle("kb_check_changes", { targetPath: base });
    await new Promise((r) => setTimeout(r, 20));
    fs.writeFileSync(path.join(base, "src", "a.js"), "changed!");
    const res = await changes.handle("kb_check_changes", { targetPath: base, analyze: true });
    const out = JSON.parse(res.text);
    const stale = (out.analysis.possibly_stale || []).find((s) => s.product.includes("evil"));
    // src/a.js 变了但不在该卡片的 inside 引用里；/etc/passwd 越界不采信
    // 所以这条不应凭越界引用得出过期结论
    if (stale) {
      assert.ok(!JSON.stringify(stale.evidence).includes("passwd"),
        "证据里不能出现越界路径");
    }
  } finally { fs.rmSync(base, { recursive: true, force: true }); }
});
