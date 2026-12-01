// lib/web/render.mjs —— 把取好的数据组装成单页 HTML（纯函数：不读文件、不碰 db）
//
// 数据来源见 lib/web/data.mjs，样式见 lib/web/style.mjs，前端脚本见 lib/web/page-js.mjs。
// 这里只做「拼装」，因此可以直接被单测调用（喂一份假数据就能断言输出）。
import { PAGE_CSS } from "./style.mjs";
import { pageJs } from "./page-js.mjs";

// HTML 转义（页面中展示的路径/名字）
export function esc(v) {
  return String(v ?? "").replace(/&/g, "&amp;").replace(/</g, "&lt;").replace(/>/g, "&gt;").replace(/"/g, "&quot;");
}

// 统计卡片（页头四格：页面 / 卡片 / 记忆 / 覆盖率）
function statCards(s) {
  return [
    { label: "Wiki 页面", value: s.pages },
    { label: "知识卡片", value: s.cards },
    { label: "记忆条数", value: s.memory },
    { label: "源码覆盖率", value: s.coverage + "%" },
  ].map((c) => `<div class="stat"><div class="stat-num">${c.value}</div><div class="stat-label">${c.label}</div></div>`).join("");
}

// 文件列表的一列（无内容时显示占位，避免空白区域）
function listCol(title, count, items) {
  return `
    <div class="list-col"><h3>${title} (${count})</h3>
    ${items.length ? `<ul>${items.map((it) => `<li><span class="tag">md</span>${esc(it)}</li>`).join("")}</ul>` : `<div class="empty">暂无</div>`}
    </div>`;
}

// 图例：节点类型（圆点）与边类型（线段）各四色，与前端 KIND_COLOR/EDGE_COLOR 对应
const LEGEND = `
    <div class="legend">
      <span class="lg"><span class="dot" style="background:#2563eb"></span>class</span>
      <span class="lg"><span class="dot" style="background:#7c3aed"></span>interface</span>
      <span class="lg"><span class="dot" style="background:#059669"></span>function</span>
      <span class="lg"><span class="dot" style="background:#64748b"></span>file</span>
      <span class="lg"><span class="line" style="background:#93c5fd"></span>import</span>
      <span class="lg"><span class="line" style="background:#86efac"></span>extends</span>
      <span class="lg"><span class="line" style="background:#fcd34d"></span>implements</span>
      <span class="lg"><span class="line" style="background:#cbd5e1"></span>uses</span>
    </div>`;

// 组装完整 HTML 页面（统计摘要 + 图谱 SVG + 文件列表）
export function renderHtml(data) {
  const s = data.stats;
  const g = data.graph;
  // 图谱数据内联为 JSON（转义 < 防 </script> 提前闭合）
  const graphJson = JSON.stringify({ nodes: g.nodes, edges: g.edges, truncated: data.truncated }).replace(/</g, "\\u003c");
  return `<!doctype html>
<html lang="zh-CN">
<head>
<meta charset="utf-8">
<meta name="viewport" content="width=device-width, initial-scale=1">
<title>Repo Wiki 知识库</title>
<style>${PAGE_CSS}</style>
</head>
<body>
<header>
  <h1>Repo Wiki 知识库</h1>
  <p class="sub">targetPath: ${esc(data.targetPath)}</p>
  <div class="stats">${statCards(s)}</div>
</header>
<main>
  <section class="card">
    <h2>图谱可视化<span class="hint">节点 ${g.nodes.length} · 边 ${g.edges.length}${data.truncated ? ` · 已截断 ${data.truncated}` : ""}</span></h2>
    ${LEGEND}
    <div id="graph-wrap"><svg id="graph" viewBox="0 0 1000 660" xmlns="http://www.w3.org/2000/svg"></svg></div>
    <div id="detail"><span class="dim">点击节点查看 file/line/kind 与关联关系</span></div>
  </section>
  <section class="card">
    <h2>知识库文件</h2>
    <div class="lists">
      ${listCol("Wiki 页面", s.pages, data.lists.pages)}
      ${listCol("知识卡片", s.cards, data.lists.cards)}
      ${listCol("记忆", s.memory, data.lists.memory.map((m) => m.path))}
    </div>
  </section>
</main>
<footer>Repo Wiki Web UI · 向量 chunks ${s.chunks} · 图谱节点 ${s.nodes} / 边 ${s.edges} · 源码覆盖 ${s.sourceReferenced}/${s.sourceTotal}</footer>
<script>window.__WIKI_DATA__ = ${graphJson};</script>
<script>${pageJs()}</script>
</body>
</html>`;
}
