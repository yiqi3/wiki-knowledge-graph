// 临时用例（跑完即删）：lib/memory-expiry.mjs 四种判定分支
import { test } from "node:test";
import assert from "node:assert/strict";
import fs from "node:fs";
import path from "node:path";
import os from "node:os";
import {
  parseSourceFiles, parseConclusions, assessSection,
} from "../lib/memory-expiry.mjs";

const body = (files) =>
  "## 话题\n- **结论**：结论A\n" +
  files.map((f) => "- **文件**：" + f).join("\n") +
  "\n- **更新**：2026-11-16\n";

test("解析：路径内空格不被截断、./ 前缀去除、反斜杠归一化", () => {
  assert.deepEqual(
    parseSourceFiles(body(["my dir/a b.js", "./src/c.js", "src\\d\\e.js"])).map((x) => x.path),
    ["my dir/a b.js", "src/c.js", "src/d/e.js"],
  );
});

test("解析：无文件行返回空数组", () => {
  assert.deepEqual(parseSourceFiles("## x\n- **结论**：y\n"), []);
});

test("解析：结论与要点都收", () => {
  assert.deepEqual(parseConclusions("## x\n- **结论**：A\n- **要点**：B\n"), ["A", "B"]);
});

test("判定：全部 missing → missing-all / stale", () => {
  const r = assessSection(body(["a.js", "b.js"]), () => "missing");
  assert.equal(r.status, "missing-all");
  assert.equal(r.stale, true);
});

test("判定：部分缺失 → partial 且不 stale（缺失不等于过期）", () => {
  const r = assessSection(body(["a.js", "b.js"]), (f) => (f === "a.js" ? "partial" : "missing"));
  assert.equal(r.status, "partial");
  assert.equal(r.stale, false);
});

test("判定：全部仍存在 → partial 且不 stale", () => {
  const r = assessSection(body(["a.js", "b.js"]), () => "valid");
  assert.equal(r.status, "partial");
  assert.equal(r.stale, false);
});

test("判定：无文件行 → unknown 且不 stale（不可判不得覆盖）", () => {
  const r = assessSection("## x\n- **结论**：y\n", () => "missing");
  assert.equal(r.status, "unknown");
  assert.equal(r.stale, false);
});
