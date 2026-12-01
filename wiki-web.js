// wiki-web.js —— 知识库可视化 Web UI 的门面（IMPROVEMENTS.md #5 的 MVP）
// 职责：向现有 HTTP server 注册 GET / 路由，渲染单页 HTML（不依赖外部前端框架，CSS/JS 全部内联）：
//   ① 统计摘要：页面数/卡片数/记忆条数/源码覆盖率（取数方式与 server.mjs 的 kb_stats 一致）
//   ② 图谱可视化：服务端把 nodes/edges 序列化为 JSON 内联到 HTML，前端用原生 JS 画 SVG
//      （按类型 class/interface/function/file 同心圆环布局 + 边连线，悬停/点击显示 file/line/kind 详情）
//   ③ 知识库文件列表：wiki 页面（zh/en content）、知识卡片（knowledge/**/*.md）、记忆（PROJECT/GLOBAL）
// 本文件只保留「取数 → 组装 → 写响应」与「路由挂载」，具体实现在 lib/web/ 下：
//   data.mjs    取数（统计/图谱/文件清单，node:sqlite 直读 db）
//   render.mjs  组装 HTML（纯函数）
//   page-js.mjs 浏览器端脚本（图谱布局与交互）
//   style.mjs   内联样式
// 挂载方式：prependListener("request") 把 GET / 的处理插到 MCP 的 request 监听之前，
//           其余请求（含 POST /mcp）原样放行给 server.mjs 原有 handler，不破坏 MCP endpoint。
import { computeStats, loadGraph, truncateGraph, loadFileLists } from "./lib/web/data.mjs";
import { renderHtml } from "./lib/web/render.mjs";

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
// 为什么必须 removeAllListeners 再装分派器：若保留原监听器并让异步渲染先 await，
// 原监听器会在渲染完成前抢先写响应，await 回来后再写就触发 ERR_HTTP_HEADERS_SENT。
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
