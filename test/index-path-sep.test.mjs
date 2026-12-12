// test/index-path-sep.test.mjs —— 索引行的 path 必须统一成正斜杠（跨平台）
//
// Windows 上全量入口（path.join）产出反斜杠、增量入口产出正斜杠，
// 而 path 是 chunks 表的唯一键：两边不一致时按正斜杠点名删除匹配不到反斜杠行，
// 旧 chunk 永远删不掉（verify 因此全报不一致）。Linux 上 path.join 本就产出 "/"，
// 所以这里直接喂反斜杠输入，不靠平台差异来暴露。
import { test } from "node:test";
import assert from "node:assert/strict";
import { normIndexKey } from "../lib/source-set.mjs";
import { collectFiles } from "../lib/vector-collect.mjs";
import { makeRow } from "../lib/vector-store.mjs";

test("normIndexKey：反斜杠统一为正斜杠，且去掉 ./ 前缀", () => {
  assert.equal(normIndexKey("src\\a.js"), "src/a.js");
  assert.equal(normIndexKey(".\\src\\a.js"), "src/a.js");
  assert.equal(normIndexKey("./src/a.js"), "src/a.js");
  assert.equal(normIndexKey("src/a.js"), "src/a.js", "已是正斜杠时保持原样");
  assert.equal(normIndexKey(""), "");
});

test("makeRow：写入前兜底归一化，任意入口都落成同一把键", () => {
  const win = makeRow("src\\a.js", "source", 1, "[]", new Map(), 0);
  const posix = makeRow("src/a.js", "source", 1, "[]", new Map(), 0);
  assert.equal(win[0], "src/a.js");
  assert.equal(win[0], posix[0], "两种写法必须落成同一行键");
});

test("卡片 source_files 与页面 cite 引用：反斜杠写法归一化后能匹配到源码", async () => {
  const { normRef, matchSource } = await import("../lib/products.mjs");
  assert.equal(normRef("lib\\vector-store.mjs"), "lib/vector-store.mjs");
  assert.equal(normRef("./lib/vector-store.mjs"), "lib/vector-store.mjs");
  // Windows 上手写反斜杠的引用，必须能与正斜杠的变更文件列表匹配上
  assert.equal(matchSource("lib\\vector-store.mjs", "lib/vector-store.mjs"), true);
  assert.equal(matchSource("lib\\vector-store.mjs", "lib/vector-index.mjs"), false);
});

test("记忆里的「文件」行：反斜杠写法归一化", async () => {
  const { parseSourceFiles } = await import("../lib/memory-expiry.mjs");
  const body = "- **文件**：lib\\vector-store.mjs#sha256=" + "a".repeat(64) + "\n";
  const out = parseSourceFiles(body);
  assert.equal(out[0].path, "lib/vector-store.mjs");
});

test("collectFiles：仓库内相对路径不含反斜杠", async () => {
  const fs = await import("node:fs");
  const os = await import("node:os");
  const path = await import("node:path");
  const base = fs.mkdtempSync(path.join(os.tmpdir(), "sep-"));
  fs.mkdirSync(path.join(base, "src"), { recursive: true });
  fs.writeFileSync(path.join(base, "src", "a.js"), "export const alpha = 1;\n");
  const rows = await collectFiles(base);
  const rel = rows.map((r) => r.rel);
  assert.ok(rel.includes("src/a.js"), "应为正斜杠形式：" + JSON.stringify(rel));
  assert.ok(rel.every((p) => !p.includes("\\")), "相对路径不得含反斜杠：" + JSON.stringify(rel));
});
