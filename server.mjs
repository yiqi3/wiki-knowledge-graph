#!/usr/bin/env node
// Repo Wiki MCP Server —— 本地知识中心生成器（别名：wiki / wiki 知识图谱）
// 提供：变更检测、Repo Wiki 文档与知识卡片写入校验、知识卡片、记忆读写
import { Server } from "@modelcontextprotocol/sdk/server/index.js";
import { StdioServerTransport } from "@modelcontextprotocol/sdk/server/stdio.js";
import { CallToolRequestSchema, ListToolsRequestSchema } from "@modelcontextprotocol/sdk/types.js";
import fs from "fs/promises";
import path from "path";
import http from "http";
import fg from "fast-glob";
import * as yaml from "js-yaml";
import { DatabaseSync } from "node:sqlite";
import { search as vectorSearch, ensureFresh as vectorEnsureFresh, indexPath as vectorIndexPath } from "./vector.js";
import { buildGraph, queryGraph, graphDbPath } from "./graph.js";
import { refresh as pipelineRefresh, rebuild as pipelineRebuild } from "./pipeline.js";
// 长期记忆的精确行编辑引擎（kb_memory_write 的 edits 通道）：只改命中行 + 原子写 + 变更清单
import { editMemoryFile, atomicWrite, MemoryEditError } from "./memory-edit.js";
// Web UI（IMPROVEMENTS.md #5）：向 HTTP server 挂载 GET / 可视化页面，不依赖前端框架
import { mountWebUI } from "./wiki-web.js";
// 工具分派：按业务域拆开的处理器（各自独立文件，见 lib/tools/）
import * as toolProject from "./lib/tools/project.mjs";
import * as toolMemory from "./lib/tools/memory.mjs";
import * as toolSearch from "./lib/tools/search.mjs";
import * as toolAdmin from "./lib/tools/admin.mjs";
import { TOOLS } from "./lib/tools/schema.mjs";
import { listenHttp } from "./lib/http.mjs";
const TOOL_MODULES = [toolProject, toolMemory, toolSearch, toolAdmin];
import { findMemoryConflicts } from "./lib/memory-conflicts.mjs";
import { realpathSync } from "node:fs";
import { fileURLToPath } from "node:url";
// 知识库目录布局与「扫描忽略目录」的单一来源（拆出的库模块，见 lib/）
import {
  getRepowikiRoot, getContentDir, getKnowledgeDir,
  getMemoryDir, getSnapshotPath,
} from "./lib/paths.mjs";
import { ignoreGlobs } from "./lib/ignore.mjs";
// 拆出的库模块：快照 / 产物反向映射 / 记忆读写 各自的职责与实现都在 lib/ 下，本文件只做工具注册与分派。
import { hashFile, buildSnapshot, hashAll, compareSnapshots } from "./lib/snapshot.mjs";
import { buildSourceMap, mapAffected, scanProducts, collectSourceFiles } from "./lib/products.mjs";
import {
  readMemory, normalizeTopic, mergeSameTopic, parseGlobalSection, makeSourceValidator,
  planProjectWrite, planGlobalWrite, GLOBAL_MEMORY_DIR,
  domainFilePath, buildDomainIndex, inferDomain, planMerge, memoryFiles,
} from "./lib/memory.mjs";

process.on("warning", (w) => {
  if (w.name === "ExperimentalWarning" && String(w.message).includes("SQLite")) return;
  console.warn(w);
});

const server = new Server(
  { name: "wiki-knowledge-mcp", version: "1.0.0" },
  { capabilities: { tools: {} } }
);

// 全局记忆目录与无项目记忆的公共工具都由 lib/memory.mjs 提供。

// 记忆分层读取/过期判定/写入：memoryFiles / indexEntryOf / readMemory 等来自 lib/memory.mjs。

// 快照/变更检测：hashFile / buildSnapshot / hashAll / compareSnapshots 统一来自 lib/snapshot.mjs。

// 变更→产物反向映射、知识清理扫描：buildSourceMap / mapAffected / scanProducts / collectSourceFiles 统一来自 lib/products.mjs。

// ---------- 工具注册 ----------

server.setRequestHandler(ListToolsRequestSchema, async () => ({
  tools: TOOLS,
}));

// 工具声明见 lib/tools/schema.mjs（纯数据，260 行左右），此处只保留注册与分派

server.setRequestHandler(CallToolRequestSchema, async (request) => {
  const { name, arguments: args } = request.params;
  const { text, isError } = await executeTool(name, args || {});
  return { isError, content: [{ type: "text", text }] };
});

async function executeTool(name, args) {
  // 分派到按业务域拆开的处理器（各自 ≤200 行、函数 ≤50 行）。
  // 每个 handler 只认自己那批工具名，不认识的返回 null，由下一个模块继续找。
  for (const mod of TOOL_MODULES) {
    const res = await mod.handle(name, args || {});
    if (res) return res;
  }
  return { text: `未知工具: ${name}`, isError: true };
}

function escapeRegExp(s) { return s.replace(/[.*+?^${}()|[\]\\]/g, "\\$&"); }


// 迷你 glob → 正则：仅支持 **、*、?（kb_check_changes 的 scope 过滤够用）
function globToRegExp(pat) {
  const esc = pat.replace(/[.+^${}()|[\]\\]/g, "\\$&");
  const re = esc.replace(/\*\*/g, "\u0000").replace(/\*/g, "[^/]*").replace(/\?/g, "[^/]").replace(/\u0000/g, ".*");
  return new RegExp("^" + re + "$");
}

// ---------- HTTP 模式（仿 phone-control 的远程 MCP，供 MiMo 以 remote URL 连接） ----------


async function main() {
  if (process.env.WIKI_MCP_PORT) {
    await listenHttp({ executeTool, tools: TOOLS, serverInfo: { name: "wiki-knowledge-mcp", version: "1.0.0" } });
  } else {
    const transport = new StdioServerTransport();
    await server.connect(transport);
    console.error("Wiki Knowledge MCP Server running on stdio");
  }
}
// #9 只在「直接由 node 执行本文件」时启动服务；被 import 时模块加载不得有副作用
const isEntry = (() => {
  try {
    const entry = process.argv[1] ? realpathSync(path.resolve(process.argv[1])) : "";
    return entry !== "" && entry === realpathSync(fileURLToPath(import.meta.url));
  } catch (e) {
    return false;
  }
})();
if (isEntry) main().catch((e) => { console.error(e); process.exit(1); });
