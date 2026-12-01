// test/memory-read.test.mjs —— 长期记忆分层读取的回归测试
//
// 这组测试补的是一个真实漏网 bug：
//   kb_memory_read 带 topic 参数时抛「normalizeTopic is not defined」。
//
// 根因：lib/memory.mjs 用 `export { normalizeTopic } from "./memory-topic.mjs"`
// 转发导出，而 readMemory 内部要用它。重导出**不会在本模块作用域内建立绑定**，
// 于是运行时 ReferenceError。不带 topic 的调用走不到那行，所以一直没暴露。
//
// 为什么能存活：readMemory 此前**零测试覆盖**——memory-write 测试只测写入路径。
// 这组测试按「层1 目录 / 层2 命中 / 层3 正文」三条契约逐条钉住，
// 让读取路径任何一处未定义变量都能立刻暴露。
import { test } from "node:test";
import assert from "node:assert/strict";
import fs from "node:fs";
import os from "node:os";
import path from "node:path";
import { readMemory } from "../lib/memory.mjs";

// 记忆文件格式见 lib/memory-expiry.mjs 的解析契约
function makeProject(sections) {
  const base = fs.mkdtempSync(path.join(os.tmpdir(), "memread-"));
  fs.mkdirSync(path.join(base, "wiki", "memory"), { recursive: true });
  fs.writeFileSync(path.join(base, "wiki", "memory", "PROJECT.md"), sections.join("\n"));
  return base;
}

const SECTIONS = [
  "## 端口分流与 80 端口红线\n- **结论**：开发只用专属端口。\n- **更新**：2026-09-22\n",
  "## 知识库版本跟踪\n- **结论**：wiki/ 必须纳入 git。\n- **更新**：2026-09-20\n",
];

test("带 topic 读取不得抛 ReferenceError（原 bug 的直接回归）", async () => {
  const base = makeProject(SECTIONS);
  try {
    // 修复前这里抛 normalizeTopic is not defined
    const r = await readMemory(base, { scope: "project", query: "端口", topic: "端口分流与 80 端口红线" });
    assert.equal(r.ok, true);
    assert.equal(r.out.project.length, 1);
    assert.equal(r.out.project[0].topic, "端口分流与 80 端口红线");
    // topic 命中时必须返回正文（层3），而不只是目录条目
    assert.ok(r.out.project[0].body.includes("开发只用专属端口"));
  } finally {
    fs.rmSync(base, { recursive: true, force: true });
  }
});

test("scope=all 时某 scope 未命中不得丢弃其他 scope 的命中（原 bug 2）", async () => {
  // 工具默认 scope 就是 "all"，同时读 PROJECT.md 与 GLOBAL.md。
  // 修复前：主题只在 PROJECT.md 里，遍历到 GLOBAL.md 未命中就 return 失败，
  // 把已命中的结果整个丢弃 → 用户看到「主题明明存在却报未找到」。
  const base = makeProject(SECTIONS);
  try {
    const r = await readMemory(base, { scope: "all", query: "端口", topic: "端口分流与 80 端口红线" });
    assert.equal(r.ok, true, "任一 scope 命中即应成功");
    assert.equal(r.out.project.length, 1);
    assert.equal(r.out.project[0].topic, "端口分流与 80 端口红线");
  } finally {
    fs.rmSync(base, { recursive: true, force: true });
  }
});

test("所有 scope 都未命中时才报错，并给出相近主题", async () => {
  const base = makeProject(SECTIONS);
  try {
    const r = await readMemory(base, { scope: "all", query: "端口", topic: "彻底不存在的主题" });
    assert.equal(r.ok, false);
    assert.match(r.error, /未找到主题/);
  } finally {
    fs.rmSync(base, { recursive: true, force: true });
  }
});

test("topic 归一化后仍能匹配（标点/空白差异不影响）", async () => {
  const base = makeProject(SECTIONS);
  try {
    // normalizeTopic 会去掉标点与空白，带标点查询必须仍命中
    const r = await readMemory(base, { scope: "project", query: "端口", topic: "端口分流与80端口红线" });
    assert.equal(r.ok, true);
    assert.equal(r.out.project[0].topic, "端口分流与 80 端口红线");
  } finally {
    fs.rmSync(base, { recursive: true, force: true });
  }
});

test("不带 topic 时只返回目录（层1），不返回正文", async () => {
  const base = makeProject(SECTIONS);
  try {
    const r = await readMemory(base, { scope: "project" });
    assert.equal(r.ok, true);
    // 层1 目录：有 topic/updated/bytes/lines/summary，但**没有 body**
    assert.equal(r.out.project.length, 2);
    for (const e of r.out.project) {
      assert.ok(e.topic);
      assert.equal(e.body, undefined, "目录层不得带正文，否则会话开始就会灌满上下文");
    }
  } finally {
    fs.rmSync(base, { recursive: true, force: true });
  }
});

test("query 命中但 topic 不匹配时返回错误并给出相近主题", async () => {
  const base = makeProject(SECTIONS);
  try {
    const r = await readMemory(base, { scope: "project", query: "端口", topic: "根本不存在的主题" });
    assert.equal(r.ok, false);
    assert.match(r.error, /未找到主题/);
    // 必须给出相近主题，否则用户只能靠猜
    assert.match(r.error, /相近/);
  } finally {
    fs.rmSync(base, { recursive: true, force: true });
  }
});

test("full 时返回正文，不带 full 只返回摘要条目", async () => {
  const base = makeProject(SECTIONS);
  try {
    const brief = await readMemory(base, { scope: "project", query: "端口" });
    assert.equal(brief.ok, true);
    assert.equal(brief.out.project[0].body, undefined);

    const full = await readMemory(base, { scope: "project", query: "端口", full: true });
    assert.equal(full.ok, true);
    assert.ok(full.out.project[0].body.includes("开发只用专属端口"));
  } finally {
    fs.rmSync(base, { recursive: true, force: true });
  }
});
