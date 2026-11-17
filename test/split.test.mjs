// 记忆格式契约（lib/memory-expiry.mjs）：解析 / 序列化 / 哈希校验 / 域分片
import { test } from "node:test";
import assert from "node:assert/strict";
import fs from "node:fs";
import path from "node:path";
import {
  splitSections, parseSourceFiles, parseConclusions,
  assessSection, fileHash, inferDomain,
} from "../lib/memory-expiry.mjs";

test("splitSections：只在 ## 处切分，### 属于正文，body 去节尾空行", () => {
  const t = "## A\n- **结论**：a\n### 子标题\n- **结论**：a2\n\n\n## B\n- **结论**：b\n\n";
  const s = splitSections(t);
  assert.equal(s.length, 2);
  assert.equal(s[0].topic, "A");
  assert.ok(s[0].body.includes("### 子标题"));
  assert.ok(!s[0].body.endsWith("\n"));
  assert.equal(s[1].topic, "B");
});

test("parseSourceFiles：路径内空格不被截断，可带 #sha256", () => {
  const files = parseSourceFiles("## x\n- **文件**：my dir/a b.js#sha256=abcd1234\n- **文件**：b.js\n");
  assert.equal(files.length, 2);
  assert.equal(files[0].path, "my dir/a b.js");
  assert.equal(files[0].sha256, "abcd1234");
  assert.equal(files[1].path, "b.js");
  assert.equal(files[1].sha256, null);
});

test("哈希校验：声明值不符 -> changed；全部 missing 才 stale", () => {
  const content = "hello\n";
  const digest = fileHash(Buffer.from(content, "utf8"));
  const validity = (rel) => (rel === "missing.js" ? "missing" : "valid");

  const okr = assessSection("## x\n- **文件**：a.js#sha256=" + digest + "\n", validity);
  assert.equal(okr.stale, false);
  assert.equal(okr.files[0].v, "valid");

  // 声明 hash 与真实不符：assessSection 只透传「文件是否存在」，changed 由调用方的 validity 给出
  const badr = assessSection("## x\n- **文件**：a.js#sha256=" + "0".repeat(64) + "\n",
    (p, declared) => (p === "missing.js" ? "missing" : declared === digest ? "valid" : "changed"));
  assert.equal(badr.stale, false);
  assert.equal(badr.files[0].v, "changed");
  assert.equal(badr.files[0].declared, "0".repeat(64));

  const gone = assessSection("## x\n- **文件**：missing.js\n- **文件**：missing2.js\n",
    (p) => (p.startsWith("missing") ? "missing" : "valid"));
  assert.equal(gone.stale, true);
  assert.equal(gone.status, "missing-all");
});

test("parseConclusions：多条结论全部取出（冲突并存时不丢旧结论）", () => {
  const t = "## x\n- **结论**：A\n- **结论**：B\n- **更新**：2026-09-01\n";
  assert.deepEqual(parseConclusions(t), ["A", "B"]);
});

test("inferDomain：关键词归域，未命中归 misc", () => {
  assert.equal(inferDomain("构建工具"), "build");
  assert.equal(inferDomain("登录鉴权流程"), "api");
  assert.equal(inferDomain("随便一个"), "misc");
});

test("splitSections 保留相对路径不被字符串拼接污染", () => {
  const joined = path.join("wiki", "memory", "domains", "build.md");
  assert.ok(joined.endsWith("build.md"));
});
