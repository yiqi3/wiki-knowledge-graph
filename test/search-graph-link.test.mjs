// test/search-graph-link.test.mjs —— 检索结果与图谱联动：给出接口/函数 + 行号 + 谁在调用
//
// 守的缺陷：检索只返回文件路径和分数，回答「登录出问题」还得人自己翻文件。
// 图谱里节点和调用边都带行号，这些信息本来就有，只是没接到检索结果上。
import { test } from "node:test";
import assert from "node:assert/strict";
import fs from "node:fs";
import os from "node:os";
import path from "node:path";
import { buildGraph } from "../lib/graph/build.mjs";
import { linkSearchHits } from "../lib/search-graph.mjs";
import { handle } from "../lib/tools/search.mjs";

function makeRepo() {
  const base = fs.mkdtempSync(path.join(os.tmpdir(), "link-"));
  fs.mkdirSync(path.join(base, "src"), { recursive: true });
  fs.writeFileSync(path.join(base, "src", "auth.js"),
    "export function login(user) {\n  return checkPassword(user);\n}\n" +
    "export function checkPassword(u) {\n  return u.length > 3;\n}\n");
  fs.writeFileSync(path.join(base, "src", "handler.js"),
    "import { login } from './auth.js';\n" +
    "export function handleLogin(req) {\n  return login(req.user);\n}\n");
  return base;
}

test("联动能指出定义在哪一行", async () => {
  const base = makeRepo();
  try {
    await buildGraph(base);
    const r = await linkSearchHits(base, "login", ["src/auth.js"], {});
    assert.ok(r, "图谱存在时必须有联动结果");
    const hit = r.named.find((n) => n.name === "login");
    assert.ok(hit, "应找到 login 实体，实际：" + JSON.stringify(r.named));
    assert.equal(hit.file, "src/auth.js");
    assert.equal(hit.line, 1, "定义在第 1 行");
  } finally { fs.rmSync(base, { recursive: true, force: true }); }
});

test("联动能回答「谁在调用它」，且行号是调用处不是定义处", async () => {
  const base = makeRepo();
  try {
    await buildGraph(base);
    const r = await linkSearchHits(base, "login", ["src/auth.js"], {});
    const callers = r.callersByTarget["login"] || [];
    assert.ok(callers.length >= 1, "login 应被调用，实际：" + JSON.stringify(r.callersByTarget));
    const fromHandler = callers.find((c) => c.file === "src/handler.js");
    assert.ok(fromHandler, "handler.js 里应有对 login 的调用");
    assert.equal(fromHandler.line, 3, "调用发生在第 3 行（定义处是 auth.js 第 1 行）");
  } finally { fs.rmSync(base, { recursive: true, force: true }); }
});

test("命中文件里定义的实体按行号列出（不止一个函数）", async () => {
  const base = makeRepo();
  try {
    await buildGraph(base);
    const r = await linkSearchHits(base, "认证", ["src/auth.js"], {});
    const defs = r.byFile["src/auth.js"] || [];
    assert.ok(defs.length >= 2, "该文件里两个函数都应列出，实际：" + JSON.stringify(defs));
    assert.ok(defs.every((d) => d.line > 0), "每条定义都要带行号");
  } finally { fs.rmSync(base, { recursive: true, force: true }); }
});

test("图谱不存在时联动返回 null，检索本身照常可用", async () => {
  const base = makeRepo();
  try {
    // 刻意不建图谱
    const r = await linkSearchHits(base, "login", ["src/auth.js"], {});
    assert.equal(r, null, "没有图谱时联动必须返回 null，而不是抛错或给空壳");
  } finally { fs.rmSync(base, { recursive: true, force: true }); }
});

test("kb_search 结果里带上联动，且不破坏原有字段", async () => {
  const base = makeRepo();
  try {
    await buildGraph(base);
    // 先建向量索引，kb_search 只读索引不建
    const { ensureFresh } = await import("../lib/vector-index.mjs");
    await ensureFresh(base, { force: true });

    const res = await handle("kb_search", { targetPath: base, query: "login", topN: 3 });
    assert.equal(res.isError, false, "检索不应失败：" + res.text);
    const o = JSON.parse(res.text);
    assert.ok(Array.isArray(o.hits), "原有 hits 字段必须保留");
    assert.ok(o.hits.length > 0, "应命中 src/auth.js");
    assert.ok(o.linked, "结果里应带联动块");
    assert.ok(o.linked.named.some((n) => n.name === "login"), "联动里应包含 login");
  } finally { fs.rmSync(base, { recursive: true, force: true }); }
});
