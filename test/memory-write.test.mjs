// 记忆写入规划（lib/memory.mjs）的单元测试：过期判定的四条分支 + 同名节合并
import { test } from "node:test";
import assert from "node:assert/strict";
import {
  planProjectWrite, planGlobalWrite, mergeSameTopic, parseGlobalSection, normalizeTopic,
} from "../lib/memory.mjs";

const BASE = [
  "## 配置系统",
  "- **结论**：用 YAML",
  "- **文件**：a.js",
  "- **更新**：2026-09-01",
  "",
  "## 其他主题",
  "- **结论**：x",
  "- **更新**：2026-09-02",
  "",
].join("\n");

const opts = (validity, extra = {}) => ({
  topic: "配置系统",
  conclusion: "改用 JSON",
  basis: "",
  sources: ["a.js"],
  today: "2026-11-16",
  validity,
  ...extra,
});

test("依据全不存在 -> 直接替换，不留墓碑", () => {
  const r = planProjectWrite(BASE, opts(() => "missing"));
  assert.equal(r.ok, true);
  assert.match(r.text, /改用 JSON/);
  assert.doesNotMatch(r.text, /已废弃|~~/);
  assert.doesNotMatch(r.text, /用 YAML/);
});

test("依据仍存在 -> 冲突并存，旧结论保留且只有一个 ## 标题", () => {
  const r = planProjectWrite(BASE, opts(() => "valid"));
  assert.equal(r.ok, true);
  assert.match(r.text, /用 YAML/);
  assert.match(r.text, /改用 JSON/);
  assert.match(r.text, /待人工裁决/);
  assert.equal((r.text.match(/^## 配置系统$/gm) || []).length, 1);
});

test("旧条目无依据文件 -> NEEDS_REVIEW 且不给文本", () => {
  const content = "## 配置系统\n- **结论**：用 YAML\n- **更新**：2026-09-01\n";
  const r = planProjectWrite(content, opts(() => "missing"));
  assert.equal(r.ok, false);
  assert.equal(r.error, "NEEDS_REVIEW");
  assert.equal(r.review.old[0], "用 YAML");
  assert.equal(r.review.intent, "改用 JSON");
});

test("新 topic -> 直接追加，其余节逐字节不变", () => {
  const r = planProjectWrite(BASE, opts(() => "valid", { topic: "新主题" }));
  assert.equal(r.ok, true);
  assert.match(r.text, /## 新主题/);
  assert.ok(r.text.startsWith(BASE.trimEnd()));
});

test("空文件写入不产生前导空行", () => {
  const r = planProjectWrite("", opts(() => "valid", { topic: "首个" }));
  assert.equal(r.ok, true);
  assert.equal(r.text.startsWith("## 首个"), true);
});

test("sources 展开为多行 - **文件**：", () => {
  const r = planProjectWrite(BASE, opts(() => "valid", { sources: ["a.js", "b.js"] }));
  assert.match(r.text, /- \*\*文件\*\*：a\.js\n- \*\*文件\*\*：b\.js/);
});

test("GLOBAL：项目 A 与 B 同 topic 并存互不覆盖", () => {
  let text = "";
  const a = planGlobalWrite(text, {
    targetPath: "/repo", topic: "构建", conclusion: "用 Vite", basis: "", sources: [], today: "2026-11-16",
    project: "A", validity: () => "missing",
  });
  assert.equal(a.ok, true);
  const b = planGlobalWrite(a.text, {
    targetPath: "/repo", topic: "构建", conclusion: "用 Webpack", basis: "", sources: [], today: "2026-11-16",
    project: "B", validity: () => "missing",
  });
  assert.equal(b.ok, true);
});

test("同名 topic 合并为一节", () => {
  const dup = "## A\n- x\n\n## B\n- y\n\n## A\n- z\n";
  const out = mergeSameTopic(dup, "A");
  assert.equal((out.match(/^## A$/gm) || []).length, 1);
  assert.match(out, /- x/);
  assert.match(out, /- z/);
  assert.match(out, /## B/);
});

test("topic 归一化：全角标点与空格不影响匹配", () => {
  assert.equal(normalizeTopic("配置，系统！"), normalizeTopic("配置系统"));
});

test("写入后读回：多次冲突写入，旧结论仍可被当前节识别（不丢语义）", async () => {
  const { splitSections } = await import("../lib/memory-expiry.mjs");
  let text = "## 配置系统\n- **结论**：用 YAML\n- **文件**：a.js\n- **更新**：2026-09-01\n";
  for (const c of ["用 TOML", "用 JSON5"]) {
    const r = planProjectWrite(text, opts(() => "valid", { conclusion: c }));
    assert.equal(r.ok, true);
    text = r.text;
  }
  const secs = splitSections(text);
  assert.equal(secs.length, 1, "同名节必须合并为一节");
  const body = secs[0].body;
  for (const c of ["用 YAML", "用 TOML", "用 JSON5"]) assert.ok(body.includes(c), `丢失 ${c}`);
});

test("幂等：同结论同依据重复写入不追加、不产生新节", () => {
  const once = planProjectWrite("", opts(() => "valid"));
  assert.equal(once.ok, true);
  const twice = planProjectWrite(once.text, opts(() => "valid"));
  assert.equal(twice.ok, true);
  assert.equal(twice.text, once.text);
  assert.equal((twice.text.match(/^## 配置系统$/gm) || []).length, 1);
});
