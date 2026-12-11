// test/memory-weight.test.mjs —— 记忆权重分层的契约
//
// 守的是「降权重不等于去掉优先」这件事：PROJECT.md 曾取 3.0，PROJECT.md 一长大就把
// 知识卡片与源码顶到后面，MRR 从 0.767 掉到 0.658，及格线失守。降到 2.0 后恢复，
// 但必须钉住「记忆仍然优先于源码与全局记忆」，否则以后有人为了指标好看把它调到 0。
//
// 只断言相对次序，不断言具体分数：分数受语料长度影响，钉死分数会让测试变成
// 「改一句话就红」的摆设。
import { test } from "node:test";
import assert from "node:assert/strict";
import fs from "node:fs";
import os from "node:os";
import path from "node:path";
import { search, PROJECT_MEM_WEIGHT, GLOBAL_MEM_WEIGHT } from "../vector.js";
import { ensureFresh } from "../lib/vector-index.mjs";

function makeRepo() {
  const base = fs.mkdtempSync(path.join(os.tmpdir(), "memweight-"));
  const write = (rel, content) => {
    const abs = path.join(base, rel);
    fs.mkdirSync(path.dirname(abs), { recursive: true });
    fs.writeFileSync(abs, content);
  };
  // 同一句话同时出现在记忆、卡片、源码里：只有权重不同，排序应当由权重决定
  const line = "缓存预热策略统一在启动阶段执行，避免首个请求超时。";
  write("wiki/memory/PROJECT.md", "## 约定\n- **结论**：" + line + "\n");
  write(
    "wiki/knowledge/zh/模块/缓存.md",
    "---\nkind: card\nname: 缓存\ncategory: 模块概述\nscope: [\"src/**\"]\nsource_files: [\"src/cache.js\"]\n---\n\n" + line + "\n"
  );
  write("src/cache.js", "// " + line + "\nexport const warm = () => {};\n");
  return base;
}

test("权重常量取值：项目记忆 > 知识产物 > 源码 > 全局记忆", async () => {
  assert.ok(PROJECT_MEM_WEIGHT > 1, "项目记忆必须高于中性权重 1.0，否则「优先」不成立");
  assert.ok(
    PROJECT_MEM_WEIGHT <= 2.0,
    "项目记忆不得超过 2.0：3.0 时 PROJECT.md 一长大就会把卡片与源码顶到后面（实测 MRR 0.767→0.658）"
  );
  assert.ok(GLOBAL_MEM_WEIGHT < 1, "全局记忆必须低于中性权重 1.0，只作兜底");
});

test("同一内容同时存在于记忆、卡片、源码时，项目记忆排最前", async () => {
  const base = makeRepo();
  try {
    await ensureFresh(base, { force: true });
    const r = await search(base, "缓存预热策略", { topN: 5, semantic: false });
    const paths = (r.hits || []).map((h) => h.path);
    assert.ok(paths.length >= 2, "三类文档都含同一句话，至少要命中两条");
    assert.ok(
      paths[0].endsWith("wiki/memory/PROJECT.md"),
      `项目记忆应当排第一，实际顺序：${paths.join(" | ")}`
    );
    const memIdx = paths.findIndex((p) => p.endsWith("PROJECT.md"));
    const srcIdx = paths.findIndex((p) => p.endsWith("src/cache.js"));
    if (srcIdx >= 0) {
      assert.ok(memIdx < srcIdx, "项目记忆必须排在源码之前");
    }
  } finally {
    fs.rmSync(base, { recursive: true, force: true });
  }
});
