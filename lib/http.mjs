// lib/http.mjs —— HTTP 模式：MCP endpoint（POST /mcp）与 Web UI 的监听编排
//
// 为什么独立成文件：原先这段与 tools/list、tools/call 的分派一起挤在 server.mjs 里，
// startHttp 单函数就 86 行（超 50 行上限）。现在按"请求处理"与"端口监听"两件事分开：
//   createMcpRequestHandler —— 只负责把一个 JSON-RPC 请求变成响应
//   listenHttp              —— 只负责按环境变量决定监听哪些端口、挂不挂 Web UI
import http from "http";
import { mountWebUI } from "../wiki-web.js";

// 一个 JSON-RPC 请求 → 响应对象（不涉及 socket 与端口）
export function createMcpRequestHandler({ executeTool, tools, sessionId, serverInfo }) {
  return async function handleMessage(msg) {
    const method = msg.method;
    const params = msg.params || {};
    if (method === "initialize") {
      return { result: { protocolVersion: "2024-11-05", capabilities: { tools: { listChanged: true } }, serverInfo } };
    }
    if (method === "initialized" || method === "notifications/initialized") return null;
    if (method === "tools/list") return { result: { tools } };
    if (method === "ping") return { result: {} };
    if (method === "tools/call") {
      try {
        const { text, isError } = await executeTool(params.name, params.arguments || {});
        return {
          result: {
            content: [{ type: "text", text }],
            structuredContent: { result: text },
            isError,
          },
        };
      } catch (e) {
        const text = `Error: ${e.message}`;
        return { result: { content: [{ type: "text", text }], structuredContent: { result: text }, isError: true } };
      }
    }
    return { error: { code: -32601, message: `Not found: ${method}` } };
  };
}

// 读取完整请求体（失败返回空串，不抛）
async function readBody(req) {
  let body = "";
  try {
    for await (const chunk of req) body += chunk;
  } catch (e) {
    return "";
  }
  return body;
}

export async function listenHttp({ executeTool, tools, serverInfo }) {
  const port = parseInt(process.env.WIKI_MCP_PORT || "9112", 10);
  const webPort = process.env.WIKI_WEB_PORT ? parseInt(process.env.WIKI_WEB_PORT, 10) : null;
  const webOnly = process.env.WIKI_WEB_ONLY === "1";
  const disableWeb = process.env.WIKI_DISABLE_WEB === "1";
  const sessionId = "wiki-knowledge-session";
  const targetPath = process.env.WIKI_WEB_TARGET || process.cwd();

  const handleMessage = createMcpRequestHandler({ executeTool, tools, sessionId, serverInfo });
  const send = (res, code, obj) => {
    res.writeHead(code, { "Content-Type": "application/json", "Mcp-Session-Id": sessionId });
    res.end(JSON.stringify(obj));
  };

  const httpServer = http.createServer(async (req, res) => {
    if (req.method !== "POST" || req.url !== "/mcp") {
      send(res, 405, { jsonrpc: "2.0", error: { code: -32600, message: "Method Not Allowed" } });
      return;
    }
    const raw = await readBody(req);
    let msg;
    try { msg = JSON.parse(raw || "{}"); } catch (e) {
      send(res, 400, { jsonrpc: "2.0", error: { code: -32700, message: "Parse error" } });
      return;
    }
    const out = await handleMessage(msg);
    if (out === null) { send(res, 204, {}); return; }
    const resp = { jsonrpc: "2.0", id: msg.id };
    if (out.error) resp.error = out.error;
    else resp.result = out.result;
    send(res, 200, resp);
  });

  if (webOnly && webPort) {
    const webServer = http.createServer();
    await mountWebUI(webServer, { targetPath });
    webServer.listen(webPort, "0.0.0.0", () => console.error(`Wiki Web UI on http://0.0.0.0:${webPort}/ (MCP 由常驻服务提供)`));
    return;
  }
  if (disableWeb) {
    httpServer.listen(port, "0.0.0.0", () => console.error(`Wiki Knowledge MCP HTTP on http://0.0.0.0:${port}/mcp (Web UI 由 wiki web 前台提供)`));
    return;
  }
  if (webPort && webPort !== port) {
    const webServer = http.createServer();
    await mountWebUI(webServer, { targetPath });
    webServer.listen(webPort, "0.0.0.0", () => console.error(`Wiki Web UI on http://0.0.0.0:${webPort}/`));
    httpServer.listen(port, "0.0.0.0", () => console.error(`Wiki Knowledge MCP HTTP on http://0.0.0.0:${port}/mcp`));
    return;
  }
  await mountWebUI(httpServer, { targetPath });
  httpServer.listen(port, "0.0.0.0", () => console.error(`Wiki Knowledge MCP HTTP on http://0.0.0.0:${port}/mcp`));
}
