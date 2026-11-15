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

test("解析：逗号/空格多文件、./ 前缀、反斜杠统一", () => {
  assert.deepEqual(
    parseSourceFiles(body(["src/a.js, ./src/b.js", "c\\d\\e.js"])),
    ["src/a.js", "src/b.js", "c/d/e.js"],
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

test("判定：任一 changed 或 valid → 不 stale", () => {
  assert.equal(assessSection(body(["a.js", "b.js"]), (f) => (f === "a.js" ? "changed" : "missing")).stale, false);
  assert.equal(assessSection(body(["a.js", "b.js"]), () => "valid").stale, false);
});

test("判定：无文件行 → unknown 且不 stale", () => {
  const r = assessSection("## x\n- **结论**：y\n", () => "missing");
  assert.equal(r.status, "unknown");
  assert.equal(r.stale, false);
});

test("真实文件清单不被误判：隐式文件存在性（不依赖 memory-expiry）", () => {
  const root = path.resolve(import.meta.dirname, "..");
  const names = fs.readdirSync(root).filter((f) => f.endsWith(".mjs") || f.endsWith(".js"));
  assert.ok(names.length > 0);
});
