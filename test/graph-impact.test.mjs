// test/graph-impact.test.mjs —— 影响集一次成型：多跳、跳数、路径、环保护、向后兼容
//
// 守的缺陷：只有 depth 时，「改这个函数会影响哪些调用方」要人一层层手动叠 depth
// 再自己拼链路；这里钉住 mode=impact 一次给出完整集合且每个节点带跳数与路径。
import { test } from "node:test";
import assert from "node:assert/strict";
import fs from "node:fs";
import os from "node:os";
import path from "node:path";
import { buildGraph } from "../lib/graph/build.mjs";
import { queryGraph } from "../lib/graph/query.mjs";
import { clampHops, MAX_HOPS } from "../lib/graph/impact.mjs";
import { handle } from "../lib/tools/search.mjs";

function makeRepo(files) {
  const dir = fs.mkdtempSync(path.join(os.tmpdir(), "gimpact-"));
  for (const [rel, text] of Object.entries(files)) {
    const p = path.join(dir, rel);
    fs.mkdirSync(path.dirname(p), { recursive: true });
    fs.writeFileSync(p, text);
  }
  return dir;
}

// 三层调用链：main → handleLogin → login → checkPassword
const CHAIN = {
  "src/auth.js": [
    "export function checkPassword(u) {",
    "  return u.length > 3;",
    "}",
    "export function login(user) {",
    "  return checkPassword(user);",
    "}",
  ].join("\n") + "\n",
  "src/handler.js": "import { login } from \"./auth.js\";\nexport function handleLogin(req) {\n  return login(req.user);\n}\n",
  "src/app.js": "import { handleLogin } from \"./handler.js\";\nexport function main(req) {\n  return handleLogin(req);\n}\n",
};

test("mode=impact 一次给完整调用链，每层带跳数与路径", async () => {
  const dir = makeRepo(CHAIN);
  try {
    await buildGraph(dir);
    const q = await queryGraph(dir, { node: "checkPassword", kind: "function", mode: "impact" });
    assert.ok(q.ok, "查询应成功：" + JSON.stringify(q));
    assert.equal(q.mode, "impact");
    assert.equal(q.count, 3, "三层调用方都要一次给全，实际：" + JSON.stringify(q.nodes));
    const byHop = q.nodes.map((n) => [n.hop, n.name]);
    assert.deepEqual(byHop, [[1, "login"], [2, "handleLogin"], [3, "main"]], "跳数应逐层递增");
    const top = q.nodes.find((n) => n.name === "main");
    assert.match(top.path, /checkPassword .*←.*login .*←.*handleLogin .*←.*main/, "path 要看得出怎么连过去的，实际：" + top.path);
    assert.equal(top.file, "src/app.js", "受影响节点要带文件");
  } finally { fs.rmSync(dir, { recursive: true, force: true }); }
});

test("mode=dependents 是 impact 的别名，deps 走反方向", async () => {
  const dir = makeRepo(CHAIN);
  try {
    await buildGraph(dir);
    const a = await queryGraph(dir, { node: "checkPassword", kind: "function", mode: "dependents" });
    assert.equal(a.mode, "impact", "dependents 等价于 impact");
    assert.equal(a.count, 3);
    const b = await queryGraph(dir, { node: "main", kind: "function", mode: "deps" });
    assert.equal(b.mode, "deps");
    assert.deepEqual(b.nodes.map((n) => [n.hop, n.name]), [[1, "handleLogin"], [2, "login"], [3, "checkPassword"]],
      "deps 是它依赖谁，实际：" + JSON.stringify(b.nodes));
  } finally { fs.rmSync(dir, { recursive: true, force: true }); }
});

// 互相递归：alpha → beta → alpha。若不按 visited 剪枝，BFS 会在这条边上无限打转
test("环保护：alpha→beta→alpha 不会无限展开", async () => {
  const dir = makeRepo({
    "src/loop.js": [
      "export function alpha() {",
      "  return beta();",
      "}",
      "export function beta() {",
      "  return alpha();",
      "}",
    ].join("\n") + "\n",
  });
  try {
    await buildGraph(dir);
    const q = await queryGraph(dir, { node: "alpha", kind: "function", mode: "impact" });
    assert.ok(q.ok, JSON.stringify(q));
    assert.equal(q.count, 1, "只有 beta 一个节点，alpha 不能回填自己，实际：" + JSON.stringify(q.nodes));
    assert.deepEqual(q.nodes.map((n) => [n.hop, n.name]), [[1, "beta"]]);
    assert.equal(q.truncated, false);
  } finally { fs.rmSync(dir, { recursive: true, force: true }); }
});

test("maxHops 限跳，且夹在 1..MAX_HOPS 之间", async () => {
  const dir = makeRepo(CHAIN);
  try {
    await buildGraph(dir);
    const q = await queryGraph(dir, { node: "checkPassword", kind: "function", mode: "impact", maxHops: 2 });
    assert.equal(q.maxHops, 2);
    assert.equal(q.count, 2, "第 3 跳的 main 不该出现，实际：" + JSON.stringify(q.nodes));
    assert.ok(!q.nodes.some((n) => n.name === "main"));
    const capped = await queryGraph(dir, { node: "checkPassword", kind: "function", mode: "impact", maxHops: 999 });
    assert.equal(capped.maxHops, MAX_HOPS, "超过上限按上限算");
    assert.equal(clampHops(0), 5, "非法值回默认 5");
  } finally { fs.rmSync(dir, { recursive: true, force: true }); }
});

test("不传 mode 时行为不变：仍返回 depth 邻居 links，没有 nodes 字段", async () => {
  const dir = makeRepo(CHAIN);
  try {
    await buildGraph(dir);
    const q = await queryGraph(dir, { node: "checkPassword", kind: "function", depth: 1 });
    assert.ok(Array.isArray(q.links), "老调用方拿到的仍是 links：" + JSON.stringify(q));
    assert.equal(q.nodes, undefined, "不得混入新模式字段");
    assert.equal(q.mode, undefined);
    const caller = q.links.find((l) => l.type === "call" && l.dir === "in");
    assert.equal(caller.caller.name, "login", "原有的 caller 信息不能丢");
  } finally { fs.rmSync(dir, { recursive: true, force: true }); }
});

test("kb_graph_query 工具层透传 mode 与 maxHops", async () => {
  const dir = makeRepo(CHAIN);
  try {
    await buildGraph(dir);
    const res = await handle("kb_graph_query", { targetPath: dir, node: "checkPassword", kind: "function", mode: "impact", maxHops: 3 });
    assert.ok(res, "工具应返回结果");
    const out = JSON.parse(res.text);
    assert.equal(out.mode, "impact");
    assert.equal(out.maxHops, 3);
    assert.equal(out.count, 3, "参数要一路传到底层：" + res.text);
  } finally { fs.rmSync(dir, { recursive: true, force: true }); }
});
