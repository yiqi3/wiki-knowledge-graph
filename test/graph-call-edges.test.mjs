// test/graph-call-edges.test.mjs —— 调用边的起点必须是「调用点所在的函数」，不是文件
//
// 守的缺陷：call 边的 src 早先是文件节点，图谱只能答「哪个文件第几行调了它」，
// 答不出「哪个函数调的」；而检索最需要的恰是函数名。
import { test } from "node:test";
import assert from "node:assert/strict";
import fs from "node:fs";
import os from "node:os";
import path from "node:path";
import { buildGraph } from "../lib/graph/build.mjs";
import { queryGraph } from "../lib/graph/query.mjs";
import { linkSearchHits } from "../lib/search-graph.mjs";

function makeRepo(files) {
  const dir = fs.mkdtempSync(path.join(os.tmpdir(), "gcall-"));
  for (const [rel, text] of Object.entries(files)) {
    const p = path.join(dir, rel);
    fs.mkdirSync(path.dirname(p), { recursive: true });
    fs.writeFileSync(p, text);
  }
  return dir;
}

// 只看「指向 dst 的 call 边」：查询起点是被调方时，这些边就是「谁调用了它」
async function callersOf(dir, name) {
  const q = await queryGraph(dir, { node: name, kind: "function", depth: 1 });
  assert.ok(q.ok, "查询应成功：" + JSON.stringify(q));
  return q.links.filter((l) => l.type === "call" && l.dir === "in").map((l) => l.caller);
}

test("call 边的调用方是函数节点，带函数名 + 文件 + 调用行", async () => {
  const dir = makeRepo({
    "src/auth.js": [
      "export function checkPassword(u) {",
      "  return u.length > 3;",
      "}",
      "export function login(user) {",
      "  return checkPassword(user);",
      "}",
    ].join("\n") + "\n",
  });
  try {
    await buildGraph(dir);
    const callers = await callersOf(dir, "checkPassword");
    assert.equal(callers.length, 1, "checkPassword 应有一处调用，实际：" + JSON.stringify(callers));
    assert.deepEqual(callers[0], { kind: "function", name: "login", file: "src/auth.js" });
    const q = await queryGraph(dir, { node: "checkPassword", kind: "function", depth: 1 });
    const edge = q.links.find((l) => l.type === "call");
    assert.equal(edge.line, 5, "行号是调用处（第 5 行），不是定义处");
  } finally { fs.rmSync(dir, { recursive: true, force: true }); }
});

test("顶层语句里的调用退回文件节点，不能被丢掉", async () => {
  const dir = makeRepo({
    "src/a.js": "export function helper() { return 1; }\nhelper();\n",
  });
  try {
    await buildGraph(dir);
    const callers = await callersOf(dir, "helper");
    assert.equal(callers.length, 1, "顶层调用也要留一条边，实际：" + JSON.stringify(callers));
    assert.equal(callers[0].kind, "file", "没有所在函数时 src 是文件节点");
    assert.equal(callers[0].file, "src/a.js");
  } finally { fs.rmSync(dir, { recursive: true, force: true }); }
});

test("同名函数跨文件不串台：调用方必须是自己文件里那个函数", async () => {
  const dir = makeRepo({
    "src/a.js": "export function run() {\n  return target();\n}\n",
    "src/b.js": "export function run() {\n  return 2;\n}\n",
    "src/t.js": "export function target() {\n  return 3;\n}\n",
  });
  try {
    await buildGraph(dir);
    const callers = await callersOf(dir, "target");
    assert.equal(callers.length, 1, "只应有一处调用，实际：" + JSON.stringify(callers));
    assert.equal(callers[0].file, "src/a.js", "调用方应是 a.js 里的 run，不是 b.js 的同名函数");
  } finally { fs.rmSync(dir, { recursive: true, force: true }); }
});

test("检索联动的 callersByTarget 里带调用函数名", async () => {
  const dir = makeRepo({
    "src/auth.js": "export function login(user) {\n  return checkPassword(user);\n}\n" +
      "export function checkPassword(u) {\n  return u.length > 3;\n}\n",
    "src/handler.js": "export function handleLogin(req) {\n  return login(req.user);\n}\n",
  });
  try {
    await buildGraph(dir);
    const r = await linkSearchHits(dir, "login", ["src/auth.js"], {});
    const callers = r.callersByTarget["login"] || [];
    const fromHandler = callers.find((c) => c.file === "src/handler.js");
    assert.ok(fromHandler, "handler.js 里应有对 login 的调用，实际：" + JSON.stringify(r.callersByTarget));
    assert.equal(fromHandler.fn, "handleLogin", "要给出调用方函数名");
    assert.equal(fromHandler.line, 2, "行号是调用处");
  } finally { fs.rmSync(dir, { recursive: true, force: true }); }
});

test("嵌套函数里的调用归给最内层函数", async () => {
  const dir = makeRepo({
    "src/n.js": [
      "export function outer() {",
      "  const inner = () => deep();",
      "  return inner();",
      "}",
      "export function deep() {",
      "  return 1;",
      "}",
    ].join("\n") + "\n",
  });
  try {
    await buildGraph(dir);
    const callers = await callersOf(dir, "deep");
    assert.equal(callers.length, 1, "实际：" + JSON.stringify(callers));
    assert.equal(callers[0].name, "inner", "调用发生在 inner 的函数体里，应记为 inner");
  } finally { fs.rmSync(dir, { recursive: true, force: true }); }
});
