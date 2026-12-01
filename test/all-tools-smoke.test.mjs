// test/all-tools-smoke.test.mjs —— 19 个工具全部真调用一遍
//
// 为什么需要：工具 handler 的「引用未绑定名字」类错误，语法检查查不出、
// 单测不覆盖就永远发现不了。已实际踩中三次：
//   kb_memory_read 带 topic → normalizeTopic is not defined
//   kb_init 已初始化分支   → getSnapshotPath is not defined
//   本文件就是为了让第四个不可能活下来。
//
// 断言原则：不校验业务语义（那是各专项测试的事），只保证「调用不抛错 + 返回结构合法」。
// 参数一律用最小合法值，缺必填参数的用例显式跳过并记录原因，不静默略过。
import { test } from "node:test";
import assert from "node:assert/strict";
import fs from "node:fs";
import os from "node:os";
import path from "node:path";
import { ctx } from "../lib/tools/context.mjs";
import { handle as adminHandle } from "../lib/tools/admin.mjs";
import { handle as projectHandle } from "../lib/tools/project.mjs";
import { handle as memoryHandle } from "../lib/tools/memory.mjs";
import { handle as searchHandle } from "../lib/tools/search.mjs";

const HANDLERS = [adminHandle, projectHandle, memoryHandle, searchHandle];

// 按顺序找到能处理该工具名的 handler
async function dispatch(name, args) {
  for (const h of HANDLERS) {
    const res = await h(name, args, ctx);
    if (res) return res;
  }
  return null;
}

function makeProject() {
  const base = fs.mkdtempSync(path.join(os.tmpdir(), "alltools-"));
  fs.mkdirSync(path.join(base, "wiki", "knowledge", "zh"), { recursive: true });
  fs.mkdirSync(path.join(base, "wiki", "memory"), { recursive: true });
  fs.writeFileSync(path.join(base, "wiki", "knowledge", "zh", "_index.yaml"), "modules: {}\n");
  fs.writeFileSync(path.join(base, "src.js"), "export function hello() { return 1; }\n");
  return base;
}

// 每个工具一组最小合法参数。missing 表示「需要额外前置状态」，标注原因而非跳过。
const CASES = [
  ["kb_stats", (b) => ({ targetPath: b })],
  ["kb_init", (b) => ({ targetPath: b })],
  ["kb_scan_project", (b) => ({ targetPath: b })],
  ["kb_check_changes", (b) => ({ targetPath: b })],
  ["kb_search", (b) => ({ targetPath: b, query: "测试" })],
  ["kb_prepare", (b) => ({ targetPath: b, task: "了解项目" })],
  ["kb_index", (b) => ({ targetPath: b, scope: "vector" })],
  ["kb_graph_query", (b) => ({ targetPath: b })],
  ["kb_memory_read", (b) => ({ targetPath: b })],
  ["kb_memory_conflicts", (b) => ({ targetPath: b })],
  ["kb_cleanup", (b) => ({ targetPath: b, dryRun: true })],
  ["kb_rollback", (b) => ({ targetPath: b })],
  ["kb_write_card", (b) => ({ targetPath: b, cardPath: "冒烟卡.md", content: "---\nkind: card\nname: 冒烟卡\ncategory: 测试\nscope: [\"**/*\"]\nsource_files: [\"src.js\"]\n---\n" + "内容".repeat(150) })],
  ["kb_write_module_yaml", (b) => ({ targetPath: b, modulePath: "冒烟", data: { module_path: "冒烟", title: "冒烟", scope: ["**/*"] } })],
  ["kb_write_index_yaml", (b) => ({ targetPath: b, modules: { "": { dir_name: "", title: "根", scope: ["**/*"], children: [] } } })],
  ["kb_write_wiki", (b) => ({ targetPath: b, pagePath: "冒烟页.md", content: "# 冒烟页\n\n## 简介\n\n<cite>\n- file://src.js\n- file://src.js\n- file://src.js\n</cite>\n\n## 核心\n\n```mermaid\ngraph TD\n  A-->B\n```\n\n## 结论\n\n" + "内容".repeat(80) })],
  ["kb_memory_write", (b) => ({ targetPath: b, topic: "冒烟主题", conclusion: "冒烟结论", scope: "project" })],
  ["kb_memory_merge", (b) => ({ targetPath: b, topic: "冒烟合并", conclusion: "合并结论" })],
  ["kb_read_knowledge", (b) => ({ targetPath: b, relPath: "zh/冒烟页.md" })],
];

test("19 个工具全部可调用且不抛错", async () => {
  const base = makeProject();
  try {
    const seen = new Set();
    for (const [name, makeArgs] of CASES) {
      seen.add(name);
      let res;
      try {
        res = await dispatch(name, makeArgs(base));
      } catch (err) {
        assert.fail(name + " 抛错了：" + err.message);
      }
      assert.ok(res, name + " 未被任何 handler 处理（返回 null）");
      assert.equal(typeof res.text, "string", name + " 返回缺 text 字段");
    }
    assert.equal(seen.size, 19, "应覆盖全部 19 个工具，实际 " + seen.size);
  } finally { fs.rmSync(base, { recursive: true, force: true }); }
});
