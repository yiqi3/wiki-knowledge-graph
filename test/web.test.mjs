// test/web.test.mjs —— Web UI 拆分后的回归测试
//
// 守三件事：
//   1. 「覆盖率分母要不要 wiki/」这个差异是**有意的**：Web UI 放开 wiki/ 一起算进分母，
//      kb_cleanup 的空壳判定不放开。两边共用 collectSourceFiles，靠 unignore 参数区分，
//      必须钉住「不传参数时行为与从前一致」，否则一改就会把 wiki/ 漏进别的统计。
//   2. renderHtml 是纯函数，喂假数据即可断言；重点是图谱 JSON 里的 </script> 必须被转义，
//      否则内联 JSON 会提前闭合 script 标签（页面直接白屏）。
//   3. truncateGraph 大图截断：边只保留两端都留下的，避免出现指向已删节点的悬空边。
import { test } from "node:test";
import assert from "node:assert/strict";
import fs from "node:fs";
import os from "node:os";
import path from "node:path";
import { ignoreGlobs } from "../lib/ignore.mjs";
import { collectSourceFiles } from "../lib/products.mjs";
import { esc, renderHtml } from "../lib/web/render.mjs";
import { truncateGraph } from "../lib/web/data.mjs";

// 造一个最小仓库：wiki/ 下有产物，src/ 下是源码
function makeRepo() {
  const dir = fs.mkdtempSync(path.join(os.tmpdir(), "web-"));
  const write = (rel) => {
    const p = path.join(dir, rel);
    fs.mkdirSync(path.dirname(p), { recursive: true });
    fs.writeFileSync(p, "x");
  };
  write("src/a.mjs");
  write("src/nested/b.mjs");
  write("wiki/memory/PROJECT.md");
  write("node_modules/pkg/index.js");
  write("dist/out.js");
  return dir;
}

test("ignoreGlobs：不传 unignore 时与旧行为完全一致（wiki 在忽略名单里）", () => {
  const globs = ignoreGlobs(["**/.git/**"]);
  assert.ok(globs.includes("**/wiki/**"), "默认必须忽略 wiki/");
  assert.ok(globs.includes("**/node_modules/**"));
  assert.equal(globs[globs.length - 1], "**/.git/**", "extra 追加在末尾");
});

test("ignoreGlobs：unignore 只剔除点名目录，其余忽略规则照旧", () => {
  const globs = ignoreGlobs(["**/.git/**"], ["wiki"]);
  assert.ok(!globs.includes("**/wiki/**"), "wiki 被放开");
  assert.ok(globs.includes("**/node_modules/**"), "别的目录不受影响");
  assert.ok(globs.includes("**/dist/**"));
  // 原常量不能被就地改写（否则放开一次会污染全进程后续调用）
  assert.ok(ignoreGlobs().includes("**/wiki/**"), "传过 unignore 后默认行为必须复原");
});

test("collectSourceFiles：默认排除 wiki/，unignore 后把 wiki/ 计入", async () => {
  const dir = makeRepo();
  try {
    const base = await collectSourceFiles(dir);
    assert.ok(base.includes("src/a.mjs"));
    assert.ok(!base.some((f) => f.startsWith("wiki/")), "默认不扫 wiki/");
    assert.ok(!base.some((f) => f.startsWith("node_modules/")));

    const withWiki = await collectSourceFiles(dir, { unignore: ["wiki"] });
    assert.ok(withWiki.includes("wiki/memory/PROJECT.md"), "放开后 wiki/ 计入分母");
    assert.equal(withWiki.length, base.length + 1);
    // 两次调用互不影响（顺序反过来结果一致）
    const again = await collectSourceFiles(dir);
    assert.deepEqual(again, base);
  } finally { fs.rmSync(dir, { recursive: true, force: true }); }
});

test("esc：五个 HTML 特殊字符全部转义，null/undefined 变空串", () => {
  assert.equal(esc('<a href="x">&</a>'), "&lt;a href=&quot;x&quot;&gt;&amp;&lt;/a&gt;");
  assert.equal(esc(null), "");
  assert.equal(esc(undefined), "");
  assert.equal(esc(0), "0");
});

// 一份最小的渲染入参（结构同 renderPage 传给 renderHtml 的对象）
function fakeData(over = {}) {
  return {
    targetPath: "/repo",
    stats: { pages: 3, cards: 5, memory: 2, chunks: 55, nodes: 9, edges: 4, sourceTotal: 10, sourceReferenced: 4, coverage: "40.0" },
    graph: { nodes: [{ id: 1, kind: "file", name: "a.mjs", file: "a.mjs", line: 1, degree: 0 }], edges: [] },
    truncated: 0,
    lists: { pages: ["zh/content/a.md"], cards: [], memory: [{ name: "PROJECT.md", path: "memory/PROJECT.md" }] },
    ...over,
  };
}

test("renderHtml：统计数字、图谱 JSON、文件列表都出现在输出里", () => {
  const html = renderHtml(fakeData());
  assert.ok(html.startsWith("<!doctype html>"));
  assert.ok(html.includes(">3</div><div class=\"stat-label\">Wiki 页面"));
  assert.ok(html.includes(">40.0%</div>"));
  assert.ok(html.includes("window.__WIKI_DATA__ = {"));
  assert.ok(html.includes("zh/content/a.md"));
  assert.ok(html.includes("暂无"), "空列表显示占位");
  assert.ok(html.includes("源码覆盖 4/10"));
});

test("renderHtml：图谱 JSON 里的 </script> 被转义，不会提前闭合标签", () => {
  const data = fakeData({
    graph: { nodes: [{ id: 1, kind: "file", name: "</script><b>x", file: "a", line: 1, degree: 0 }], edges: [] },
  });
  const html = renderHtml(data);
  assert.ok(!html.includes("</script><b>x"), "原始 </script> 不得出现");
  assert.ok(html.includes("\\u003c/script>"), "被转成 \\u003c");
});

test("renderHtml：targetPath 走转义，不会注入标签", () => {
  const html = renderHtml(fakeData({ targetPath: '/x"><script>alert(1)</script>' }));
  assert.ok(!html.includes("<script>alert(1)"));
  assert.ok(html.includes("&quot;&gt;&lt;script&gt;"));
});

test("truncateGraph：节点不超上限时原样返回，truncated 为 0", () => {
  const graph = { nodes: [{ id: 1, degree: 2 }, { id: 2, degree: 1 }], edges: [{ src: 1, dst: 2 }] };
  const out = truncateGraph(graph, 10);
  assert.equal(out.truncated, 0);
  assert.equal(out.graph, graph, "未截断时返回同一对象，不做无谓拷贝");
});

test("truncateGraph：按连接度保留前 N 个，悬空边一并丢弃", () => {
  // 1 度最高，5 度最低；上限 3 -> 保留 1/2/3
  const nodes = [1, 2, 3, 4, 5].map((id) => ({ id, degree: 6 - id }));
  const edges = [
    { src: 1, dst: 2 },  // 两端都留 -> 保留
    { src: 1, dst: 4 },  // 4 被截掉 -> 丢弃
    { src: 4, dst: 5 },  // 两端都被截掉 -> 丢弃
  ];
  const out = truncateGraph({ nodes, edges }, 3);
  assert.equal(out.truncated, 2);
  assert.deepEqual(out.graph.nodes.map((n) => n.id).sort(), [1, 2, 3]);
  assert.deepEqual(out.graph.edges, [{ src: 1, dst: 2 }]);
});
