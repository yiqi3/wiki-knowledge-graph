// test/search-scope.test.mjs —— kb_search 的 scope 契约与「检索不刷新索引」回归
//
// 这组测试守的是两个**曾经写在文档里但与实现不符**的事实，不是新行为：
//   1. scope=knowledge 与 scope=wiki 完全等价（索引里知识卡片与 Repo Wiki 页面同属
//      kind=wiki，见 lib/vector-collect.mjs 的 kindOfPath）。schema 声明了 5 个值、
//      实际只有 3 种行为，这条测试把「别名」钉死，避免以后有人以为它是独立范围又去"修"。
//   2. kb_search 只读索引，**不会**自动刷新。schema 曾写「写入与搜索会自动增量刷新」，
//      实测：新增文件不刷新直接搜 → total=0；刷新后再搜 → total=1。
// 第 2 条必须靠行为钉：改回自动刷新会让只读查询变成可能写库，
// 无写权限环境（见 test/readonly.test.mjs）会直接失败。
import { test } from "node:test";
import assert from "node:assert/strict";
import fs from "node:fs";
import os from "node:os";
import path from "node:path";
import { ensureFresh } from "../vector.js";
import * as toolSearch from "../lib/tools/search.mjs";
import { SEARCH_TOOLS } from "../lib/tools/schema-search.mjs";

// 造一个四类语料齐全的仓库：Repo Wiki 页面 / 知识卡片 / 项目记忆 / 源码
function makeRepo() {
  const base = fs.mkdtempSync(path.join(os.tmpdir(), "scope-"));
  const write = (rel, content) => {
    const abs = path.join(base, rel);
    fs.mkdirSync(path.dirname(abs), { recursive: true });
    fs.writeFileSync(abs, content);
  };
  write("wiki/zh/content/架构/路由.md", "# 路由\n路由系统把请求分发给处理器。\n");
  write(
    "wiki/knowledge/zh/模块/检索.md",
    "---\nkind: card\nname: 检索\n---\n\n# 检索\n检索卡片讲向量检索与打分。\n"
  );
  write("wiki/memory/PROJECT.md", "## 约定\n- 检索优先。\n");
  write("src/router.js", "export function route(x){ return x; }\n");
  return base;
}

async function searchScope(base, scope, query = "检索 路由") {
  const res = await toolSearch.handle("kb_search", {
    targetPath: base,
    query,
    topN: 10,
    scope,
  });
  return JSON.parse(res.text);
}

test("scope=knowledge 与 scope=wiki 完全等价（别名，不是独立范围）", async () => {
  const base = makeRepo();
  try {
    await ensureFresh(base, { force: true });
    const wiki = await searchScope(base, "wiki");
    const knowledge = await searchScope(base, "knowledge");
    assert.equal(knowledge.total, wiki.total, "两种 scope 的命中总数必须一致");
    // 逐条比对 path+kind+score：只比 total 会漏掉「条数相同但内容不同」的情况
    assert.deepEqual(
      knowledge.hits.map((h) => [h.path, h.kind, h.score]),
      wiki.hits.map((h) => [h.path, h.kind, h.score]),
      "knowledge 必须与 wiki 返回逐条相同的命中（path/kind/score 全等）"
    );
    // 顺带钉住「wiki 不是 all」：wiki 不能把记忆也带出来
    assert.ok(
      wiki.hits.every((h) => h.kind === "wiki"),
      "scope=wiki 只能返回 kind=wiki 的条目"
    );
  } finally {
    fs.rmSync(base, { recursive: true, force: true });
  }
});

test("scope=memory / source 各自只返回对应 kind", async () => {
  const base = makeRepo();
  try {
    await ensureFresh(base, { force: true });
    const memory = await searchScope(base, "memory");
    const source = await searchScope(base, "source");
    assert.ok(memory.total > 0, "记忆应当被检索到");
    assert.ok(memory.hits.every((h) => h.kind === "memory"), "scope=memory 只能返回 kind=memory");
    assert.ok(source.hits.every((h) => h.kind === "source"), "scope=source 只能返回 kind=source");
  } finally {
    fs.rmSync(base, { recursive: true, force: true });
  }
});

test("kb_search 不刷新索引：新增文件不刷新直接搜必须 0 命中", async () => {
  const base = makeRepo();
  try {
    await ensureFresh(base, { force: true });
    // 建完索引后再新增一个从未进过索引的文件。
    // 查询词必须落在新文件里（zetaUnicorn），否则「0 命中」是 query 不匹配造成的假阳性。
    fs.writeFileSync(path.join(base, "brandnew.js"), "export function zetaUnicorn(){ return 42; }\n");
    const before = await searchScope(base, "source", "zetaUnicorn");
    assert.equal(before.total, 0, "kb_search 不该看到未进索引的新文件 —— 若命中说明检索偷偷刷新了索引");

    // 显式刷新后必须能搜到（证明上面 0 命中是「没刷新」，不是「搜不到」）
    await ensureFresh(base, { force: true });
    const after = await searchScope(base, "source", "zetaUnicorn");
    assert.ok(
      after.hits.some((h) => h.path === "brandnew.js"),
      "刷新索引后必须能搜到新文件，否则这条测试守的不是「刷新」而是「检索坏了」"
    );
  } finally {
    fs.rmSync(base, { recursive: true, force: true });
  }
});

test("kb_search / kb_index 的 schema 描述不再声称「搜索会自动刷新」", () => {
  const byName = (n) => SEARCH_TOOLS.find((t) => t.name === n);
  const search = byName("kb_search");
  const index = byName("kb_index");
  assert.ok(search && index, "两个工具的声明必须存在");
  // 旧描述是「写入与搜索会自动增量刷新」——「搜索」与「刷新」同现即视为回归
  assert.doesNotMatch(
    index.description,
    /搜索会自动增量刷新|搜索会自动刷新/,
    "kb_index 描述不得再声称搜索会自动刷新"
  );
  assert.match(search.description, /不会自动刷新/, "kb_search 描述必须显式说明它不刷新索引");
  // scope 别名必须写在描述里，否则调用方无法从 schema 得知 knowledge 与 wiki 等价
  assert.match(search.description, /knowledge 是 scope=wiki 的别名/, "kb_search 描述必须声明 scope 别名");
  const scopeProp = search.inputSchema.properties.scope;
  assert.ok(scopeProp.enum.includes("knowledge"), "knowledge 作为别名必须保留在枚举里（不删值）");
  assert.match(scopeProp.description, /别名/, "scope 参数描述必须注明别名");
});
