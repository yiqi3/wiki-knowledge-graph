// wiki-web.js —— 知识库可视化 Web UI（IMPROVEMENTS.md #5 的 MVP）
// 职责：向现有 HTTP server 注册 GET / 路由，渲染单页 HTML（不依赖外部前端框架，CSS/JS 全部内联）：
//   ① 统计摘要：页面数/卡片数/记忆条数/源码覆盖率（取数方式与 server.mjs 的 kb_stats 一致，逻辑内聚在本模块）
//   ② 图谱可视化：服务端把 nodes/edges 序列化为 JSON 内联到 HTML，前端用原生 JS 画 SVG
//      （按类型 class/interface/function/file 同心圆环布局 + 边连线，悬停/点击显示 file/line/kind 详情）
//   ③ 知识库文件列表：wiki 页面（zh/en content）、知识卡片（knowledge/**/*.md）、记忆（PROJECT/GLOBAL）
// 数据读取全部在本模块内完成：node:sqlite 打开图谱/向量 db、fast-glob 扫文件列表。
// 挂载方式：prependListener("request") 把 GET / 的处理插到 MCP 的 request 监听之前，
//           其余请求（含 POST /mcp）原样放行给 server.mjs 原有 handler，不破坏 MCP endpoint。
import fs from "fs/promises";
import path from "path";
import fg from "fast-glob";
import * as yaml from "js-yaml";
import { DatabaseSync } from "node:sqlite";
import { graphDbPath } from "./graph.js";
import { indexPath as vectorIndexPath } from "./vector.js";
import { IGNORE_DIRS as IGNORE_DIRS_ALL } from "./lib/ignore.mjs";
import { getGlobalMemoryDir } from "./lib/paths.mjs";

// 与 server.mjs / vector.js 共用同一份忽略目录（lib/ignore.mjs，单一来源）
// 展示仓库的「源码覆盖率」把 wiki 本身排除在外：它是知识本体，不是被它统计的源码
const IGNORE_DIRS = IGNORE_DIRS_ALL.filter((d) => d !== "wiki");

// 全局记忆目录：与 server.mjs/vector.js 同源（lib/paths.mjs），可用 WIKI_MEMORY_DIR 覆盖
const GLOBAL_MEMORY_DIR = getGlobalMemoryDir();

// 图谱大图截断阈值：节点超过该数量时只保留连接度最高的节点（避免 SVG 渲染卡顿）
const MAX_GRAPH_NODES = 200;

// ---------- 统计（与 server.mjs kb_stats 取数方式一致，内部函数） ----------

// 源码文件集（不含 wiki/ 等忽略目录）
async function collectSourceFiles(targetPath) {
  return fg(["**/*"], {
    cwd: targetPath,
    // 覆盖率分母必须排除 wiki/ 本身（见上方 IGNORE_DIRS 过滤），不能直接用 ignoreGlobs
    ignore: IGNORE_DIRS.map((d) => `**/${d}/**`).concat(["**/.git/**"]),
    onlyFiles: true, dot: true, unique: true,
  });
}

// 产物 → 源码引用映射（卡片 front matter source_files + wiki 页面 <cite> file:// 引用），
// 用于计算「被知识产物引用的源码比例」即源码覆盖率。
async function buildSourceMap(targetPath) {
  const map = new Map();
  const wikiRoot = path.join(targetPath, "wiki");
  const files = await fg(["knowledge/**/*.md", "zh/content/**/*.md", "en/content/**/*.md"], {
    cwd: wikiRoot, onlyFiles: true, unique: true,
  });
  const add = (source, product) => {
    if (!source) return;
    const key = source.replace(/^\.\//, "").replace(/\\/g, "/");
    if (!map.has(key)) map.set(key, new Set());
    map.get(key).add(product);
  };
  for (const f of files) {
    let content;
    try { content = await fs.readFile(path.join(wikiRoot, f), "utf8"); } catch (e) { continue; }
    // 卡片：front matter 的 source_files 字段
    if (f.startsWith("knowledge/")) {
      const fm = content.match(/^---\n([\s\S]*?)\n---/);
      if (fm) {
        let doc;
        try { doc = yaml.load(fm[1]) || {}; } catch (e) { doc = {}; }
        for (const s of doc.source_files || []) add(String(s), f);
      }
    }
    // 页面/卡片：<cite> 区块里的 file:// 引用
    const cite = content.match(/<cite>([\s\S]*?)<\/cite>/);
    if (cite) {
      for (const m of cite[1].matchAll(/file:\/\/([^\s)\]]+)/g)) add(decodeURIComponent(m[1]), f);
    }
  }
  return map;
}

// 统计摘要：页面/卡片/记忆条数、索引状态（向量 chunks、图谱节点边）、源码覆盖率
async function computeStats(targetPath) {
  const wikiRoot = path.join(targetPath, "wiki");
  const pages = await fg(["zh/content/**/*.md", "en/content/**/*.md"], { cwd: wikiRoot, onlyFiles: true, unique: true });
  const cards = await fg(["knowledge/**/*.md"], { cwd: wikiRoot, onlyFiles: true, unique: true });
  // 记忆条数 = 各记忆文件内 "## " 章节数（与 server.mjs kb_stats 相同口径）
  const secCount = async (p) => {
    try { return (await fs.readFile(p, "utf8")).split("\n").filter((l) => l.startsWith("## ")).length; } catch (e) { return 0; }
  };
  const [memProject, memGlobal] = await Promise.all([
    secCount(path.join(wikiRoot, "memory", "PROJECT.md")),
    secCount(path.join(GLOBAL_MEMORY_DIR, "GLOBAL.md")),
  ]);
  // 索引状态：向量 chunks / 图谱节点与边（db 不存在时静默为 0）
  let chunks = 0, nodes = 0, edges = 0;
  try {
    const vdb = new DatabaseSync(vectorIndexPath(targetPath));
    chunks = vdb.prepare("SELECT COUNT(*) c FROM chunks").get().c;
    vdb.close();
  } catch (e) { /* 向量索引未构建 */ }
  try {
    const gdb = new DatabaseSync(await graphDbPath(targetPath));
    nodes = gdb.prepare("SELECT COUNT(*) c FROM nodes").get().c;
    edges = gdb.prepare("SELECT COUNT(*) c FROM edges").get().c;
    gdb.close();
  } catch (e) { /* 图谱未构建 */ }
  // 源码覆盖率：被知识产物引用的源码文件比例
  const srcFiles = await collectSourceFiles(targetPath);
  const srcMap = await buildSourceMap(targetPath);
  const referenced = new Set();
  for (const [ref] of srcMap) {
    for (const sf of srcFiles) if (sf === ref || sf.endsWith("/" + ref)) { referenced.add(sf); break; }
  }
  const coverage = srcFiles.length ? (referenced.size / srcFiles.length) * 100 : 0;
  return {
    pages: pages.length,
    cards: cards.length,
    memory: memProject + memGlobal,
    chunks, nodes, edges,
    sourceTotal: srcFiles.length,
    sourceReferenced: referenced.size,
    coverage: coverage.toFixed(1),
  };
}

// ---------- 图谱数据（node:sqlite 直读图谱 db） ----------

// 读取全部节点/边，并为节点附带连接度（degree，供前端大图截断时按重要度保留）
async function loadGraph(targetPath) {
  let db;
  try { db = new DatabaseSync(await graphDbPath(targetPath)); } catch (e) { return { nodes: [], edges: [] }; }
  try {
    const nodes = db.prepare("SELECT id, kind, name, file, line FROM nodes ORDER BY id").all();
    const edges = db.prepare("SELECT id, type, src, dst FROM edges ORDER BY id").all();
    // 连接度 = 节点出现在边两端的次数
    const degree = new Map();
    for (const e of edges) {
      degree.set(e.src, (degree.get(e.src) || 0) + 1);
      degree.set(e.dst, (degree.get(e.dst) || 0) + 1);
    }
    for (const n of nodes) n.degree = degree.get(n.id) || 0;
    return { nodes, edges };
  } finally { db.close(); }
}

// 大图截断：保留连接度最高的前 max 个节点，边只保留两端都保留的（返回被截掉的节点数）
function truncateGraph(graph, max = MAX_GRAPH_NODES) {
  const { nodes, edges } = graph;
  if (nodes.length <= max) return { graph, truncated: 0 };
  const keep = new Set(
    [...nodes].sort((a, b) => b.degree - a.degree).slice(0, max).map((n) => n.id)
  );
  return {
    graph: {
      nodes: nodes.filter((n) => keep.has(n.id)),
      edges: edges.filter((e) => keep.has(e.src) && keep.has(e.dst)),
    },
    truncated: nodes.length - max,
  };
}

// ---------- 文件列表 ----------

// 知识库文件清单：wiki 页面 / 知识卡片 / 记忆（返回相对路径，便于展示）
async function loadFileLists(targetPath) {
  const wikiRoot = path.join(targetPath, "wiki");
  const pages = await fg(["zh/content/**/*.md", "en/content/**/*.md"], { cwd: wikiRoot, onlyFiles: true, unique: true }).catch(() => []);
  const cards = await fg(["knowledge/**/*.md"], { cwd: wikiRoot, onlyFiles: true, unique: true }).catch(() => []);
  const memory = [];
  const proj = path.join(wikiRoot, "memory", "PROJECT.md");
  const glob = path.join(GLOBAL_MEMORY_DIR, "GLOBAL.md");
  const exists = async (p) => { try { await fs.access(p); return true; } catch (e) { return false; } };
  if (await exists(proj)) memory.push({ name: "PROJECT.md", path: path.relative(wikiRoot, proj) });
  if (await exists(glob)) memory.push({ name: "GLOBAL.md", path: path.relative("/", glob) });
  return { pages, cards, memory };
}

// ---------- 页面渲染（内联 HTML+CSS+JS，无外部依赖） ----------

// HTML 转义（页面中展示的路径/名字）
function esc(v) {
  return String(v ?? "").replace(/&/g, "&amp;").replace(/</g, "&lt;").replace(/>/g, "&gt;").replace(/"/g, "&quot;");
}

// 页面样式（浅色主题，文字与背景保持高对比度）
const PAGE_CSS = `
  :root { color-scheme: light; }
  * { box-sizing: border-box; }
  body { margin: 0; font-family: "PingFang SC", "Microsoft YaHei", "Segoe UI", system-ui, sans-serif; background: #f1f5f9; color: #1e293b; }
  header { background: #0f172a; color: #f8fafc; padding: 20px 28px; }
  header h1 { margin: 0 0 4px; font-size: 22px; }
  header .sub { margin: 0 0 14px; font-size: 12px; color: #94a3b8; word-break: break-all; }
  .stats { display: flex; flex-wrap: wrap; gap: 12px; }
  .stat { background: #1e293b; border: 1px solid #334155; border-radius: 10px; padding: 10px 18px; min-width: 120px; }
  .stat-num { font-size: 24px; font-weight: 700; color: #38bdf8; }
  .stat-label { font-size: 12px; color: #cbd5e1; margin-top: 2px; }
  main { padding: 20px 28px; display: flex; flex-direction: column; gap: 20px; }
  .card { background: #fff; border: 1px solid #e2e8f0; border-radius: 12px; padding: 18px 20px; box-shadow: 0 1px 2px rgba(15,23,42,.05); }
  .card h2 { margin: 0 0 12px; font-size: 16px; }
  .hint { font-size: 12px; font-weight: 400; color: #64748b; margin-left: 8px; }
  .legend { display: flex; flex-wrap: wrap; gap: 14px; margin-bottom: 10px; font-size: 12px; color: #475569; }
  .legend .lg { display: inline-flex; align-items: center; gap: 5px; }
  .lg .dot { width: 10px; height: 10px; border-radius: 50%; display: inline-block; }
  .lg .line { width: 18px; height: 3px; display: inline-block; border-radius: 2px; }
  #graph-wrap { border: 1px solid #e2e8f0; border-radius: 10px; background: #fbfdff; overflow: hidden; }
  #graph { width: 100%; height: auto; display: block; }
  .nlabel { font-size: 10px; fill: #334155; pointer-events: none; }
  .node { cursor: pointer; }
  .node circle { stroke: #fff; stroke-width: 1.5; transition: stroke .15s; }
  .node:hover circle { stroke: #0f172a; stroke-width: 2.5; }
  .edge { opacity: .75; }
  #detail { margin-top: 10px; min-height: 22px; font-size: 13px; line-height: 1.7; color: #334155; }
  #detail .dim { color: #94a3b8; }
  #detail .rel { display: inline-block; background: #f1f5f9; border: 1px solid #e2e8f0; border-radius: 4px; padding: 0 6px; margin-right: 4px; font-size: 11px; color: #475569; }
  .empty { color: #94a3b8; font-size: 13px; padding: 8px 0; }
  .lists { display: grid; grid-template-columns: repeat(auto-fit, minmax(280px, 1fr)); gap: 18px; }
  .list-col h3 { margin: 0 0 8px; font-size: 13px; color: #475569; }
  .list-col ul { margin: 0; padding: 0; list-style: none; max-height: 340px; overflow-y: auto; border: 1px solid #e2e8f0; border-radius: 8px; }
  .list-col li { font-size: 12px; padding: 6px 10px; border-bottom: 1px solid #f1f5f9; word-break: break-all; }
  .list-col li:last-child { border-bottom: none; }
  .list-col li .tag { display: inline-block; font-size: 10px; color: #0f766e; background: #ccfbf1; border-radius: 3px; padding: 0 5px; margin-right: 6px; }
  footer { padding: 12px 28px 24px; font-size: 12px; color: #94a3b8; }
`;

// 前端图谱渲染脚本：布局（按 kind 同心圆环）+ SVG 绘制 + 点击详情。
// 定义成函数以便在渲染时求值（内部使用模板字符串引用运行时变量）。
function pageJs() {
  return `
(function () {
  var DATA = window.__WIKI_DATA__ || { nodes: [], edges: [], truncated: 0 };
  var svg = document.getElementById("graph");
  var detail = document.getElementById("detail");
  // 类型 → 颜色 / 布局半径（file 最外环，function 最内环）
  var KIND_COLOR = { file: "#64748b", class: "#2563eb", interface: "#7c3aed", function: "#059669" };
  var KIND_R = { file: 295, class: 220, interface: 155, function: 100 };
  var EDGE_COLOR = { import: "#93c5fd", extends: "#86efac", implements: "#fcd34d", uses: "#cbd5e1" };
  var CX = 500, CY = 330;
  var nodeById = {};
  DATA.nodes.forEach(function (n) { nodeById[n.id] = n; });

  // —— 布局：每种 kind 一组同心圆环，环内按角度均匀分布 ——
  function layout(nodes) {
    var byKind = {};
    nodes.forEach(function (n) { (byKind[n.kind] = byKind[n.kind] || []).push(n); });
    var pos = {};
    Object.keys(byKind).forEach(function (kind) {
      var list = byKind[kind];
      var R = KIND_R[kind] !== undefined ? KIND_R[kind] : 250;
      list.forEach(function (n, i) {
        var a = (i / list.length) * Math.PI * 2 - Math.PI / 2; // 从正上方顺时针均分
        pos[n.id] = { x: CX + R * Math.cos(a), y: CY + R * Math.sin(a) };
      });
    });
    return pos;
  }

  // —— 绘制 SVG（先边后节点，点击详情用事件委托） ——
  function render() {
    var nodes = DATA.nodes;
    var keep = {};
    nodes.forEach(function (n) { keep[n.id] = 1; });
    var edges = DATA.edges.filter(function (e) { return keep[e.src] && keep[e.dst]; });
    var pos = layout(nodes);
    var parts = [];
    // 边：线段 + 按类型着色
    edges.forEach(function (e) {
      var p1 = pos[e.src], p2 = pos[e.dst];
      if (!p1 || !p2) return;
      parts.push('<line class="edge" data-type="' + e.type + '" x1="' + p1.x + '" y1="' + p1.y +
        '" x2="' + p2.x + '" y2="' + p2.y + '" stroke="' + (EDGE_COLOR[e.type] || "#cbd5e1") + '" stroke-width="1.2"/>');
    });
    // 文件节点过多时省略文字，仅画圆点（避免标签互相重叠）
    var fileCount = (byKindCount(nodes)["file"] || 0);
    var hideFileText = fileCount > 40;
    // 节点：圆点 + 名字（超长截断）
    nodes.forEach(function (n) {
      var p = pos[n.id];
      if (!p) return;
      var r = (n.kind === "class" || n.kind === "interface") ? 7 : (n.kind === "function" ? 5.5 : 4);
      var showText = !(n.kind === "file" && hideFileText);
      var label = showText ? (n.name.length > 14 ? n.name.slice(0, 13) + "…" : n.name) : "";
      parts.push('<g class="node" data-id="' + n.id + '" transform="translate(' + p.x + ',' + p.y + ')">' +
        '<circle r="' + r + '" fill="' + (KIND_COLOR[n.kind] || "#94a3b8") + '"/>' +
        (label ? '<text y="' + (r + 12) + '" text-anchor="middle" class="nlabel">' + label + "</text>" : "") +
        "</g>");
    });
    svg.innerHTML = parts.join("");
    // 截断提示
    if (DATA.truncated > 0) {
      detail.textContent = "节点数超过 " + DATA.nodes.length + " 上限，已按连接度保留前 " + nodes.length + " 个（截断 " + DATA.truncated + "）。";
    }
  }

  function byKindCount(nodes) {
    var c = {};
    nodes.forEach(function (n) { c[n.kind] = (c[n.kind] || 0) + 1; });
    return c;
  }

  // —— 点击节点/边：在详情栏显示 file/line/kind 及关联关系 ——
  var edgeList = DATA.edges.map(function (e) {
    return { type: e.type, src: e.src, dst: e.dst, from: nodeById[e.src], to: nodeById[e.dst] };
  });
  svg.addEventListener("click", function (ev) {
    var g = ev.target && ev.target.closest ? ev.target.closest(".node") : null;
    if (!g) { if (!DATA.truncated) detail.textContent = ""; return; }
    var id = Number(g.getAttribute("data-id"));
    var n = nodeById[id];
    if (!n) return;
    var rels = edgeList.filter(function (e) { return e.src === id || e.dst === id; });
    var html = "<b>" + n.kind + "</b> " + n.name + " <span class='dim'>@ " + n.file + ":" + n.line + "</span> — 关联 " + rels.length + " 条边";
    if (rels.length) {
      html += "<br>" + rels.slice(0, 24).map(function (e) {
        var other = e.src === id ? e.to : e.from;
        return "<span class='rel'>" + e.type + "</span> → " + (other ? other.name : "?");
      }).join("<br>");
      if (rels.length > 24) html += "<br>… 其余 " + (rels.length - 24) + " 条略";
    }
    detail.innerHTML = html;
  });
  render();
})();
`;
}

// 组装完整 HTML 页面（统计摘要 + 图谱 SVG + 文件列表）
function renderHtml(data) {
  const s = data.stats;
  const g = data.graph;
  // 图谱数据内联为 JSON（转义 < 防 </script> 提前闭合）
  const graphJson = JSON.stringify({ nodes: g.nodes, edges: g.edges, truncated: data.truncated }).replace(/</g, "\\u003c");
  const statCards = [
    { label: "Wiki 页面", value: s.pages },
    { label: "知识卡片", value: s.cards },
    { label: "记忆条数", value: s.memory },
    { label: "源码覆盖率", value: s.coverage + "%" },
  ].map((c) => `<div class="stat"><div class="stat-num">${c.value}</div><div class="stat-label">${c.label}</div></div>`).join("");
  // 文件列表三列：页面 / 卡片 / 记忆
  const listCol = (title, count, items) => `
    <div class="list-col"><h3>${title} (${count})</h3>
    ${items.length ? `<ul>${items.map((it) => `<li><span class="tag">md</span>${esc(it)}</li>`).join("")}</ul>` : `<div class="empty">暂无</div>`}
    </div>`;
  const legend = `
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
  <div class="stats">${statCards}</div>
</header>
<main>
  <section class="card">
    <h2>图谱可视化<span class="hint">节点 ${g.nodes.length} · 边 ${g.edges.length}${data.truncated ? ` · 已截断 ${data.truncated}` : ""}</span></h2>
    ${legend}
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

// ---------- 挂载入口 ----------

// 异步渲染整页：统计 + 图谱 + 文件列表，写入 res（供分派器调用）
async function renderPage(targetPath, res) {
  const [stats, graph, lists] = await Promise.all([computeStats(targetPath), loadGraph(targetPath), loadFileLists(targetPath)]);
  const { graph: kept, truncated } = truncateGraph(graph);
  const html = renderHtml({ targetPath, stats, graph: kept, truncated, lists });
  res.writeHead(200, { "Content-Type": "text/html; charset=utf-8" });
  res.end(html);
}

// 向 HTTP server 注册 GET / 路由。
// 实现：把 http.createServer(handler) 注册的原 MCP request 监听器取出，
//       替换为一个「分派器」——GET / 由本模块异步渲染响应（无后续监听器抢答，可安全 await），
//       其余请求（含 POST /mcp）同步转交原监听器，MCP endpoint 行为保持不变。
// ctx.targetPath：要展示的仓库根目录（由调用方传入，通常是 WIKI_WEB_TARGET 或启动目录）。
export async function mountWebUI(httpServer, ctx) {
  const targetPath = ctx.targetPath;
  const mcpHandler = httpServer.listeners("request")[0];
  httpServer.removeAllListeners("request");
  httpServer.on("request", (req, res) => {
    // 只接管 GET /（忽略查询串）；其余方法/路径交由原 MCP 监听器处理
    const pathname = (req.url || "/").split("?")[0];
    if (req.method === "GET" && pathname === "/") {
      renderPage(targetPath, res).catch((e) => {
        // 渲染失败兜底：返回 500（仅当响应尚未开始写出时）
        if (!res.headersSent) {
          res.writeHead(500, { "Content-Type": "text/plain; charset=utf-8" });
          res.end("渲染失败: " + (e && e.message ? e.message : e));
        }
      });
      return;
    }
    if (mcpHandler) mcpHandler(req, res);
    else { res.writeHead(404, { "Content-Type": "text/plain; charset=utf-8" }); res.end("Not Found"); }   // 独立 Web server（双端口模式）无 MCP handler，兜底 404
  });
}
