// test/context-budget.test.mjs —— 上下文预算回归测试
//
// 守的是用户实测反馈：「项目用得越久，AI 越笨」，且只在用本项目的仓库里出现。
//
// 根因不是模型退化，而是我们喂给模型的上下文**随使用时间单调膨胀且不回收**：
//   1. drift 提示每次检索都完整重复（实测 kb_search 返回 4951B，drift 占 2671B=54%，
//      真正检索结果只有 299B=6%）
//   2. 检索按 topN 硬截断，项目越大噪声命中越多（实测 topN=20 时得分低至 0.05）
//   3. 记忆目录只追加不淘汰，会话开场固定烧掉几千 token
//
// 三条各有对策，本文件逐条钉住，防止将来被「加个提示更友好」式的改动悄悄退回去。
import { test } from "node:test";
import assert from "node:assert/strict";
import fs from "node:fs";
import os from "node:os";
import path from "node:path";
import { detectDrift } from "../lib/prepare/drift.mjs";
import { readMemory } from "../lib/memory.mjs";

function makeProject({ withCard = false, sourceCount = 3 } = {}) {
  const base = fs.mkdtempSync(path.join(os.tmpdir(), "budget-"));
  for (let i = 0; i < sourceCount; i++) {
    const dir = path.join(base, "src", "m" + i);
    fs.mkdirSync(dir, { recursive: true });
    fs.writeFileSync(path.join(dir, "a.js"), "export const x = " + i);
  }
  if (withCard) {
    fs.mkdirSync(path.join(base, "wiki", "knowledge", "zh", "m0"), { recursive: true });
    fs.writeFileSync(
      path.join(base, "wiki", "knowledge", "zh", "m0", "卡.md"),
      "---\nkind: card\nname: 卡\ncategory: 业务逻辑\nscope: [src/m0/**]\nsource_files: [src/m0/a.js]\n---\n\n## 结论\n- **结论**：x\n",
    );
  }
  return base;
}

test("重复的漂移提示必须降级为精简版（防止每次检索都重复全文）", async () => {
  const base = makeProject();
  try {
    const first = await detectDrift(base);
    const second = await detectDrift(base);
    const third = await detectDrift(base);
    assert.equal(first.repeated, false, "首次应给全文");
    assert.equal(second.repeated, true, "第二次应识别为重复");
    assert.equal(third.repeated, true);
    // 关键：精简版必须显著更短，否则去重没有意义
    assert.ok(
      Buffer.byteLength(second.hint, "utf8") < Buffer.byteLength(first.hint, "utf8") / 2,
      `精简版应显著更短：${Buffer.byteLength(second.hint)} vs ${Buffer.byteLength(first.hint)}`,
    );
    // 精简版仍必须可执行：保留下一步动作
    assert.match(second.hint, /kb_write_card/);
  } finally {
    fs.rmSync(base, { recursive: true, force: true });
  }
});

test("漂移提示里列出的目录必须受上限约束（不得随项目规模线性膨胀）", async () => {
  // 造 30 个源码目录，模拟长期使用的项目
  const base = makeProject({ sourceCount: 30 });
  try {
    const d = await detectDrift(base);
    assert.equal(d.status, "not_initialized");
    // uncoveredDirs 是完整清单（给 kb_prepare 用），但 hint 里只能出现少数几个
    const listedInHint = (d.hint.match(/m\d+\//g) || []).length;
    assert.ok(listedInHint <= 3, `hint 中最多列 3 个目录，实际 ${listedInHint} 个`);
    // 全文长度必须可控：初版这里能到 600+ 字节且每次重复
    assert.ok(Buffer.byteLength(d.hint, "utf8") < 400, "提示全文应短于 400 字节");
  } finally {
    fs.rmSync(base, { recursive: true, force: true });
  }
});

test("记忆目录超过上限时只回头部，并如实报告隐藏条数", async () => {
  const base = fs.mkdtempSync(path.join(os.tmpdir(), "memcap-"));
  try {
    fs.mkdirSync(path.join(base, "wiki", "memory"), { recursive: true });
    // 造 30 条记忆，日期递增（最近的应排前面）
    const secs = [];
    for (let i = 0; i < 30; i++) {
      const day = String(i + 1).padStart(2, "0");
      secs.push(`## 主题${i}\n- **结论**：结论${i}\n- **更新**：2026-11-${day}\n`);
    }
    fs.writeFileSync(path.join(base, "wiki", "memory", "PROJECT.md"), secs.join("\n"));

    const r = await readMemory(base, { scope: "project" });
    assert.equal(r.ok, true);
    // 不能超过上限（防止会话开场烧掉几千 token）
    assert.ok(r.out.project.length <= 20, `目录最多 20 条，实际 ${r.out.project.length}`);
    // 但必须如实告知还有多少条，不能静默截断
    assert.ok(r.out.truncated?.project?.hidden > 0, "必须报告被隐藏的条数");
    assert.equal(r.out.truncated.project.total, 30);
    // 最近更新的排前面
    assert.match(r.out.project[0].topic, /主题29/);
  } finally {
    fs.rmSync(base, { recursive: true, force: true });
  }
});

test("记忆条数未超上限时不做截断，也不报告 truncated", async () => {
  const base = fs.mkdtempSync(path.join(os.tmpdir(), "memcap2-"));
  try {
    fs.mkdirSync(path.join(base, "wiki", "memory"), { recursive: true });
    fs.writeFileSync(path.join(base, "wiki", "memory", "PROJECT.md"), "## 唯一主题\n- **结论**：x\n");
    const r = await readMemory(base, { scope: "project" });
    assert.equal(r.out.project.length, 1);
    assert.equal(r.out.truncated, undefined, "未超限时不应出现 truncated 字段");
  } finally {
    fs.rmSync(base, { recursive: true, force: true });
  }
});
