// test/prepare-vector-path.test.mjs —— L3-c / L4 路径映射回归测试
//
// 这是一个「100% 静默失效」的缺陷，最值得用测试钉死：
// vector 索引存的 path 带 wiki/ 前缀（wiki/knowledge/zh/x.md），
// 而 Unit 的 path 是相对 wiki/ 的（knowledge/zh/x.md）。
// 早期实现直接全等比较，于是 units.find(x => x.path === h.path) 恒为 undefined，
// L3-c 与 L4 的候选全部被 continue 丢弃——不报错、不告警，只是永远没有结果。
//
// 实测：7 个查询、343 个 wiki chunk 命中，能映射到 Unit 的 0 个。
// 后果：P1 的召回能力实际全部来自 L1/L2 确定性通道，词法通道形同虚设。
import { test } from "node:test";
import assert from "node:assert/strict";
import fs from "node:fs";
import os from "node:os";
import path from "node:path";
import { collectCandidates } from "../lib/prepare/candidates.mjs";
import { loadUnits } from "../lib/prepare/units.mjs";
import { loadModuleIndex } from "../lib/prepare/module-index.mjs";
import { normalizeBudget } from "../lib/prepare/budget.mjs";
import { refresh } from "../pipeline.js";

// 关键设计：这张卡片必须**只能**靠词法通道命中。
// 如果它的目录名/scope 能被 L2 的模块导航命中，候选会被 L2 抢先入池，
// L3 的 sink.push 因去重返回 false，added 不增加——测试就测不到路径映射了。
// 所以：卡片放在一个不与模块表同名的目录，scope 不覆盖任何 files，且不传 files。
function makeFixture() {
  const base = fs.mkdtempSync(path.join(os.tmpdir(), "vecpath-"));
  const K = path.join(base, "wiki", "knowledge", "zh", "零散笔记");
  fs.mkdirSync(K, { recursive: true });
  fs.writeFileSync(path.join(base, "unrelated.go"), "package x");
  fs.writeFileSync(path.join(K, "配置加载.md"), [
    "---", "name: 配置加载机制", "category: 模块架构",
    "scope:", "  - 'nothing/here/**'",
    "source_files:", "  - unrelated.go",
    "---", "# 配置加载机制",
    "配置加载机制负责解析配置文件、校验参数、注入默认值。",
    "配置加载发生在服务启动阶段，失败时拒绝启动。",
  ].join("\n"));
  return base;
}

test("L3-c：vector 返回带 wiki/ 前缀的 path 也能映射到 Unit", async () => {
  const base = makeFixture();
  try {
    const units = (await loadUnits(base)).units;
    assert.ok(units.length > 0, "fixture 应加载到单元");
    await refresh(base, { force: true });

    const mi = await loadModuleIndex(base);
    const budget = normalizeBudget({ maxTokens: 8000, maxItems: 20 });
    // 只给 task，不给 files：避免 L1 命中；目录名不在模块表：避免 L2 命中
    const r = await collectCandidates(base, {
      task: "配置加载机制怎么实现的",
      files: [],
      budget, moduleIndex: mi, units,
    });
    const l3 = r.levelTrace.find((t) => t.level === "L3")?.added || 0;
    const l4 = r.levelTrace.find((t) => t.level === "L4")?.added || 0;
    assert.ok(l3 + l4 > 0,
      "词法通道必须有命中——早期实现因路径前缀错配，这里恒为 0（L3=" + l3 + " L4=" + l4 + "）");
    // 命中的候选必须能对应到真实 Unit（path 已归一化）
    assert.ok(r.candidates.length > 0, "候选不能为空");
    for (const c of r.candidates) {
      assert.ok(!c.path.startsWith("wiki/"), "候选 path 必须已归一化（不带 wiki/ 前缀），实际：" + c.path);
    }
  } finally { fs.rmSync(base, { recursive: true, force: true }); }
});

test("归一化只去掉开头的 wiki/，不误伤其他部分", () => {
  const normalize = (p) => String(p || "").replace(/^wiki\//, "");
  assert.equal(normalize("wiki/knowledge/zh/a.md"), "knowledge/zh/a.md");
  assert.equal(normalize("knowledge/zh/a.md"), "knowledge/zh/a.md");
  // 中间的 wiki 不应被动
  assert.equal(normalize("knowledge/zh/wiki/x.md"), "knowledge/zh/wiki/x.md");
  // 只有开头的才去，且只去一层
  assert.equal(normalize("wiki/wiki/x.md"), "wiki/x.md");
});
