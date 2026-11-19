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

// ---------- 通用写入 ----------

async function ensureDir(p) { await fs.mkdir(p, { recursive: true }); }

// 保护人工修改的区块：<!-- human-edited: start id="x" --> ... <!-- human-edited: end -->
function preserveHumanBlocks(oldContent, newContent) {
  if (!oldContent) return newContent;
  const blockRegex = /<!--\s*human-edited:\s*start\s+id="([^"]+)"\s*-->([\s\S]*?)<!--\s*human-edited:\s*end\s*-->/g;
  const oldBlocks = new Map();
  let m;
  while ((m = blockRegex.exec(oldContent)) !== null) oldBlocks.set(m[1], m[0]);
  if (oldBlocks.size === 0) return newContent;
  let final = newContent;
  const unreplaced = new Map(oldBlocks);
  final = final.replace(/<!--\s*human-edited:\s*start\s+id="([^"]+)"\s*-->[\s\S]*?<!--\s*human-edited:\s*end\s*-->/g, (match, id) => {
    if (oldBlocks.has(id)) { unreplaced.delete(id); return oldBlocks.get(id); }
    return match;
  });
  if (unreplaced.size > 0) {
    final += "\n\n<!-- 以下为保护的人工修改区块 -->\n";
    for (const b of unreplaced.values()) final += "\n" + b + "\n";
  }
  return final;
}

async function writeProtected(filePath, content) {
  await ensureDir(path.dirname(filePath));
  let old = "";
  try { old = await fs.readFile(filePath, "utf8"); } catch (e) { }
  // 版本回滚：写入前自动备份上一版（每文件 1 份 .bak；.bak 扩展名不参与知识库扫描/索引）
  if (old) {
    try { await fs.writeFile(filePath + ".bak", old, "utf8"); } catch (e) { /* 备份失败不阻塞写入 */ }
  }
  const final = preserveHumanBlocks(old, content);
  await fs.writeFile(filePath, final, "utf8");
  return { wrote: true, preserved: !!old, filePath };
}

// ---------- 校验器 ----------

function validateWikiDoc(content) {
  const errors = [];
  if (content.length < 800) errors.push(`字数过少（${content.length}，要求≥800），请补充深度分析`);
  if (!content.includes("<cite>")) errors.push("开头必须包含 <cite> 溯源区块");
  const cite = (content.match(/<cite>([\s\S]*?)<\/cite>/) || [])[1] || "";
  const cited = (cite.match(/\[[^\]]+\]\(file:\/\/[^)]+\)/g) || []).length + (cite.match(/- file:\/\/[^\s]+/g) || []).length;
  if (cited < 3) errors.push(`<cite> 仅引用 ${cited} 个文件（要求≥3）`);
  const mermaid = (content.match(/```mermaid/g) || []).length;
  if (mermaid < 1) errors.push("至少需要 1 个 Mermaid 图表");
  const sections = ["## 简介", "## 核心", "## 依赖", "## 结论"].filter((s) => content.includes(s)).length;
  if (sections < 2) errors.push("必要章节不足（简介/核心/依赖/结论 至少 2 个）");
  // 链接指向真实文件
  const links = content.match(/\(file:\/\/[^)]+\)/g) || [];
  return { errors, stats: { chars: content.length, cited, mermaid, sections, links: links.length } };
}

function validateCard(content) {
  const errors = [];
  if (!content.trim().startsWith("---")) errors.push("知识卡片必须以 YAML front matter (---) 开头");
  if (content.length < 200) errors.push(`卡片内容过短（${content.length}，要求≥200），需要足够密度`);
  return { errors, stats: { chars: content.length } };
}

// ---------- 工具注册 ----------

server.setRequestHandler(ListToolsRequestSchema, async () => ({
  tools: TOOLS,
}));

const TOOLS = [
    {
      name: "kb_scan_project",
      description: "扫描项目源码结构树（过滤 node_modules/dist 等）。返回文件相对路径列表，供规划 wiki 分类与模块划分。targetPath 为仓库根目录绝对路径；可选 include/exclude glob。",
      inputSchema: {
        type: "object",
        properties: {
          targetPath: { type: "string", description: "仓库根绝对路径" },
          include: { type: "array", items: { type: "string" }, description: "包含的 glob（默认 **/*）" },
          exclude: { type: "array", items: { type: "string" }, description: "额外排除的 glob" },
        },
        required: ["targetPath"],
      },
    },
    {
      name: "kb_check_changes",
      description: "检测代码自上次生成知识库以来的变更（hash/mtime 快照比对）。首次调用会建立快照并返回全量。之后每次调用返回 changed/added/removed 文件列表 + affected（变更源码 → 受影响的知识产物：卡片 source_files 与页面 cite 引用），据此只更新受影响的知识页。",
      inputSchema: {
        type: "object",
        properties: {
          targetPath: { type: "string", description: "仓库根绝对路径" },
          scope: { type: "array", items: { type: "string" }, description: "限定检测范围 glob，默认全仓库" },
        },
        required: ["targetPath"],
      },
    },
    {
      name: "kb_write_wiki",
      description: "写入一篇 Repo Wiki 页面（{lang}/content/…/页面.md）。写入前做质量校验：cite 溯源、mermaid、字数、章节；不达标返回错误列表让你补齐重交。保护人工编辑区块。",
      inputSchema: {
        type: "object",
        properties: {
          targetPath: { type: "string", description: "仓库根绝对路径" },
          pagePath: { type: "string", description: "相对路径，如 架构设计/路由系统.md" },
          content: { type: "string", description: "Repo Wiki 格式 markdown（含 <cite> 与 file:// 引用）" },
          language: { type: "string", description: "zh 或 en，默认 zh" },
          strict: { type: "boolean", description: "是否强制质量校验（默认 true）" },
        },
        required: ["targetPath", "pagePath", "content"],
      },
    },
    {
      name: "kb_write_card",
      description: "写入一张知识卡片（knowledge/{lang}/…/卡名.md）。带 YAML front matter（kind/name/category/scope/source_files）。写入前校验 front matter 与密度。",
      inputSchema: {
        type: "object",
        properties: {
          targetPath: { type: "string" },
          cardPath: { type: "string", description: "相对路径，如 业务术语表.md 或 模块A/架构设计.md" },
          content: { type: "string", description: "含 front matter 的完整 markdown" },
          language: { type: "string", description: "zh 或 en，默认 zh" },
        },
        required: ["targetPath", "cardPath", "content"],
      },
    },
    {
      name: "kb_write_module_yaml",
      description: "写入 _module.yaml（模块元数据：module_path/title/scope/depends_on/related_to）。",
      inputSchema: {
        type: "object",
        properties: {
          targetPath: { type: "string" },
          modulePath: { type: "string", description: "相对 knowledge/{lang} 的模块目录，如 模块A 或 模块A/子模块" },
          data: { type: "object", description: "{ module_path, title, scope:[], depends_on:[], related_to:[] }" },
          language: { type: "string", description: "zh 或 en，默认 zh" },
        },
        required: ["targetPath", "modulePath", "data"],
      },
    },
    {
      name: "kb_write_index_yaml",
      description: "写入 _index.yaml（模块树索引：schema_version/locale/branch/modules）。modules 的 key 为模块标识，含 dir_name/title/scope/children/depends_on/related_to。",
      inputSchema: {
        type: "object",
        properties: {
          targetPath: { type: "string" },
          modules: { type: "object", description: "模块树对象，根模块 key 为 ''" },
          branch: { type: "string", description: "git 分支名或标识" },
          language: { type: "string", description: "zh 或 en，默认 zh" },
        },
        required: ["targetPath", "modules"],
      },
    },
    {
      name: "kb_memory_read",
      description: "分层读取长期记忆（默认只返回目录，不灌正文）。层1 目录：不带 query 返回节列表（topic+updated+bytes+一行 summary），会话开始调它即可；层2 检索：带 query 只返回命中的节条目；层3 正文：query+topic（或 full=true）才返回整节正文。domain 指定时只读 wiki/memory/domains/<domain>.md 分片。",
      inputSchema: {
        type: "object",
        properties: {
          targetPath: { type: "string", description: "仓库根绝对路径" },
          scope: { type: "string", enum: ["project", "global", "all"], description: "读取范围，默认 all" },
          query: { type: "string", description: "关键词，只返回命中的节（层2）；缺省返回目录" },
          topic: { type: "string", description: "精确主题名，命中时返回该节完整正文（层3）；需配合 query" },
          full: { type: "boolean", description: "返回所有命中节的完整正文（层3 批量）；默认 false" },
          domain: { type: "string", description: "只读该域分片文件（wiki/memory/domains/<domain>.md），如 build / test / deploy / ui / data / api / process" },
        },
        required: ["targetPath"],
      },
    },
    {
      name: "kb_memory_write",
      description: "写入长期记忆。① 精确修改（推荐）：传 edits，只动命中的整行，未命中内容逐字节不动；find 必须整行唯一命中，否则整批拒绝并返回候选行。② 简单写入：传 topic+conclusion。同主题已有不同结论时**不再自动并存或划线**——依据文件全部消失则直接替换；依据仍在但无法证明旧结论仍成立（已变或未声明哈希）则拒写并返回 NEEDS_REVIEW，由调用方读代码后裁决。同一结论重复写入为幂等。PROJECT.md 存项目级约定；GLOBAL.md 存用户跨项目偏好（按项目命名空间）。",
      inputSchema: {
        type: "object",
        properties: {
          targetPath: { type: "string", description: "仓库根绝对路径" },
          topic: { type: "string", description: "主题标题，如 配置系统（简单写入通道必填）" },
          conclusion: { type: "string", description: "一句话可复用结论（简单写入通道必填）" },
          basis: { type: "string", description: "依据（代码位置或上下文，可选）" },
          scope: { type: "string", enum: ["project", "global"], description: "project=项目级(默认)，global=用户级" },
          project: { type: "string", description: "global 记忆的项目归属，默认取仓库目录名" },
          sources: {
            type: "array", items: { type: "string" },
            description: "依据文件（相对仓库根的路径，一条一行，写进 - **文件**： 行）。可带 #sha256=<hex> 做内容级校验：重新写入时据此判断旧结论的依据是否已变。旧依据全部消失 -> 直接替换；依据仍在但已变/未声明哈希 -> 拒写并返回 NEEDS_REVIEW 让调用方裁决",
          },
          edits: {
            type: "array",
            description: "精确修改指令（传了它就走精确通道，topic/conclusion 被忽略）。改哪几行就说哪几行，一次给全、一遍过；任一 op 不满足「整行唯一命中」则整批不落盘。",
            items: {
              type: "object",
              properties: {
                op: { type: "string", enum: ["replace", "delete", "insertBefore", "insertAfter", "append"], description: "replace=替换命中行；delete=删命中行；insertBefore/insertAfter=在命中行前/后插入；append=追加到文件末尾（新增主题用）" },
                find: { type: "string", description: "要匹配的整行原文（必须与文件里该行完全一致；append 不需要）" },
                text: { type: "string", description: "写入内容，可含多行（delete 不需要）" },
              },
              required: ["op"],
            },
          },
        },
        required: ["targetPath"],
      },
    },
    {
      name: "kb_memory_merge",
      description: "把同一主题的多条记忆收成一条（含近义主题：用 drop 点名要一并收掉的标题）。判断『留哪句』必须先由你读代码完成——本工具只执行你的裁决，不做猜测。执行后会返回被覆盖的旧结论清单，便于核对。",
      inputSchema: {
        type: "object",
        properties: {
          targetPath: { type: "string", description: "仓库根绝对路径" },
          topic: { type: "string", description: "合并后的主题（同名节与同义异写都会被收进来）" },
          conclusion: { type: "string", description: "合并后的唯一结论（应当是你读代码后确认的最新说法）" },
          basis: { type: "string", description: "依据说明（可选）" },
          sources: { type: "array", items: { type: "string" }, description: "合并后的依据文件列表" },
          drop: { type: "array", items: { type: "string" }, description: "额外要删掉的主题标题（近义标题，如『打包方案』）；拼错会被拒绝" },
          scope: { type: "string", enum: ["project", "global"], description: "默认 project" },
          domain: { type: "string", description: "project 级可选：同时写入该域分片" },
        },
        required: ["targetPath", "topic", "conclusion"],
      },
    },
    {
      name: "kb_memory_conflicts",
      description: "列出记忆里『疑似同类』的条目供你裁决（只报告，不改文件）：同主题归一化相同（kind=same-topic，如两条『构建工具』说法矛盾），或结论字面相似（kind=similar-conclusion）。每条都会带更新日期与依据文件，用来判断哪条该改、哪条该删。裁决后用 kb_memory_merge 或 kb_memory_write 的 edits 通道落地。",
      inputSchema: {
        type: "object",
        properties: {
          targetPath: { type: "string", description: "仓库根绝对路径" },
          scope: { type: "string", enum: ["project", "global", "all"], description: "检查范围，默认 all" },
          threshold: { type: "number", description: "结论字面相似度阈值，默认 0.15（只作提示，不是矛盾判定）" },
        },
        required: ["targetPath"],
      },
    },
    {
      name: "kb_read_knowledge",
      description: "读取知识库某一页/某张卡的完整内容（按需读取，避免整库注入上下文）。返回文件内容与字节数。",
      inputSchema: {
        type: "object",
        properties: {
          targetPath: { type: "string" },
          relPath: { type: "string", description: "相对 wiki/repowiki 的路径，如 zh/content/架构设计/路由系统.md" },
        },
        required: ["targetPath", "relPath"],
      },
    },
    {
      name: "kb_search",
      description: "混合检索知识库与源码（本地 CJK 二元组哈希向量 + TF-IDF 余弦）。回答任何项目问题时先调用它，返回按相关度排序的文档/文件路径与得分。scope=all 检索 wiki+卡片+记忆+源码，也可限定 wiki/knowledge/memory/source。",
      inputSchema: {
        type: "object",
        properties: {
          targetPath: { type: "string", description: "仓库根绝对路径" },
          query: { type: "string", description: "检索语句，如 登录鉴权流程" },
          topN: { type: "integer", description: "返回条数，默认 5" },
          scope: { type: "string", enum: ["all", "wiki", "knowledge", "memory", "source"], description: "限定检索范围，默认 all" },
        },
        required: ["targetPath", "query"],
      },
    },
    {
      name: "kb_index",
      description: "构建/重建向量索引与知识图谱（写入 wiki/index/vector/v5/ 与 wiki/index/graph/v4/）。一般无需手动调用：写入与搜索时会自动增量刷新。项目首次使用或需全量重建时调用。",
      inputSchema: {
        type: "object",
        properties: {
          targetPath: { type: "string", description: "仓库根绝对路径" },
          scope: { type: "string", enum: ["all", "vector", "graph"], description: "默认 all" },
        },
        required: ["targetPath"],
      },
    },
    {
      name: "kb_cleanup",
      description: "知识清理：扫描知识库产物（卡片 source_files / 页面 cite），找出引用的源码已全部不存在的空壳卡片/页面。dryRun=true（默认）只返回清单；dryRun=false 将空壳产物归档到 wiki/.meta/trash/ 并刷新索引（归档可恢复，不硬删）。",
      inputSchema: {
        type: "object",
        properties: {
          targetPath: { type: "string", description: "仓库根绝对路径" },
          dryRun: { type: "boolean", description: "仅检测返回清单（默认 true）；false 执行归档" },
        },
        required: ["targetPath"],
      },
    },
    {
      name: "kb_rollback",
      description: "版本回滚：列出知识库写入自动生成的 .bak 备份；传 relPath（相对 wiki/ 的文件路径）时从 .bak 恢复上一版。",
      inputSchema: {
        type: "object",
        properties: {
          targetPath: { type: "string", description: "仓库根绝对路径" },
          relPath: { type: "string", description: "可选；相对 wiki/ 的产物路径（如 knowledge/zh/核心架构/配置系统.md），缺省只列出备份清单" },
        },
        required: ["targetPath"],
      },
    },
    {
      name: "kb_stats",
      description: "统计视图：知识库规模（页面/卡片/记忆条数）、索引状态（向量 chunks/图谱节点边）、源码覆盖率（被知识产物引用的源码比例）。",
      inputSchema: {
        type: "object",
        properties: {
          targetPath: { type: "string", description: "仓库根绝对路径" },
        },
        required: ["targetPath"],
      },
    },
    {
      name: "kb_init",
      description: "一键初始化知识库。检测目标路径的知识库状态：若不存在则提示生成流程；若已存在则返回统计信息。",
      inputSchema: {
        type: "object",
        properties: {
          targetPath: { type: "string", description: "仓库根绝对路径" },
        },
        required: ["targetPath"],
      },
    },
    {
      name: "kb_graph_query",
      description: "查询知识图谱。不带 node 时返回图谱统计与最关联节点；带 node 时返回该节点的邻居（import/extends/implements/uses 关系），depth 控制展开层数。",
      inputSchema: {
        type: "object",
        properties: {
          targetPath: { type: "string", description: "仓库根绝对路径" },
          node: { type: "string", description: "节点名（类/接口/文件名），省略则返回统计" },
          kind: { type: "string", enum: ["class", "interface", "function", "file"], description: "限定节点类型，省略自动匹配" },
          depth: { type: "integer", description: "展开层数，默认 1" },
        },
        required: ["targetPath"],
      },
    },
];

server.setRequestHandler(CallToolRequestSchema, async (request) => {
  const { name, arguments: args } = request.params;
  const { text, isError } = await executeTool(name, args || {});
  return { isError, content: [{ type: "text", text }] };
});

async function executeTool(name, args) {
  const ok = (text) => ({ text, isError: false });
  const fail = (text) => ({ text, isError: true });

  // 索引刷新入口：pipeline.refresh 内部有限频合并（约 5s）与增量更新（向量+图谱），
  // kb_write_* 等写入后均已调用。这里返回是否刷新成功（失败静默不影响写入流程），
  // 供 kb_check_changes 的 indexSynced 字段如实上报「本次是否完成索引同步」。
  async function autoRefresh(targetPath) {
    try { await pipelineRefresh(targetPath); return true; } catch (e) { return false; }
  }

  try {
    if (name === "kb_scan_project") {
      const { targetPath, include, exclude } = args;
      const files = await fg(include && include.length ? include : ["**/*"], {
        cwd: targetPath,
        ignore: ignoreGlobs(["**/.git/**"].concat(exclude || [])),
        onlyFiles: true,
        dot: true,
        unique: true,
      });
      return ok(JSON.stringify({ count: files.length, files }, null, 2));
    }

    if (name === "kb_check_changes") {
      const { targetPath, scope } = args;
      const snapPath = getSnapshotPath(targetPath);
      // 基线始终全量保存：scope 只作检测结果的视角过滤，绝不参与快照写入（否则会污染基线，导致下次全量比对时误报 added）
      let oldSnap = {};
      try { oldSnap = JSON.parse(await fs.readFile(snapPath, "utf8")); } catch (e) { }
      const isFirst = Object.keys(oldSnap).length === 0;
      const newSnap = await buildSnapshot(targetPath, null, oldSnap);
      if (isFirst) {
        // 首轮全量算内容 hash，后续检测具备内容级复核（排除 touch 误报、捕获同 size 修改）
        await hashAll(newSnap, targetPath);
      }
      // 先比较（compareSnapshots 会为变更文件补算 hash 写回 newSnap），再写盘，保证 hash 落盘
      const diff = isFirst ? null : await compareSnapshots(oldSnap, newSnap, targetPath);
      await ensureDir(path.dirname(snapPath));
      await fs.writeFile(snapPath, JSON.stringify(newSnap, null, 0), "utf8");
      if (isFirst) {
        // 首轮仅建基线（含内容 hash），尚无历史可比对，不触发索引刷新（indexSynced=false）
        return ok(JSON.stringify({ first: true, indexed: Object.keys(newSnap).length, indexSynced: false, message: "已建立基线快照（含内容 hash），下次调用开始检测变更；首轮基线无变更可检，未触发索引刷新" }, null, 2));
      }
      const inScope = scope && scope.length
        ? (f) => scope.some((s) => globToRegExp(s).test(f))
        : () => true;
      const changed = diff.changed.filter(inScope);
      const added = diff.added.filter(inScope);
      const removed = diff.removed.filter(inScope);
      const total = changed.length + added.length + removed.length;
      // 反向映射：变更的源码文件 → 受影响的知识产物（卡片/页面），供增量更新精确定位修改点
      const srcMap = await buildSourceMap(targetPath);
      const affected = {
        changed: mapAffected(changed, srcMap),
        added: mapAffected(added, srcMap),
        removed: mapAffected(removed, srcMap),
      };
      // ---- 索引联动（需求 #11：快照与向量/图谱索引各自独立维护可能不一致）----
      // 单一变更检测源 = 快照（hash/mtime 复核）；向量/图谱索引刷新以本次检测结果为准：
      // 非首轮且检测到真实变更（changed 或 removed 非空，按全量 diff 判定，scope 仅影响返回视角）时，
      // 直接调用 autoRefresh 让索引同步刷新（pipeline.refresh 限频合并天然防抖，重复调用自动合并）。
      // 极端不一致（内容变了但 mtime/size 未变，快照复核感知不到）由 kb_index 全量重建兜底。
      const hasDiff = diff.changed.length > 0 || diff.removed.length > 0;
      let indexSynced = false;
      if (hasDiff) indexSynced = await autoRefresh(targetPath);
      const msg = hasDiff
        ? (indexSynced ? "已按快照检测结果触发索引刷新（向量/图谱以检测结果为准同步更新）" : "检测到变更但索引刷新失败，请用 kb_index 全量重建兜底")
        : "无变更无需刷新";
      return ok(JSON.stringify({ first: false, total, changed, added, removed, affected, indexSynced, message: msg }, null, 2));
    }

    if (name === "kb_write_wiki") {
      const { targetPath, pagePath, content, language = "zh", strict = true } = args;
      const { errors, stats } = validateWikiDoc(content);
      if (strict && errors.length > 0) {
        return fail(`[质量校验不通过] ${errors.length} 项：\n${errors.map((e, i) => `  ${i + 1}. ${e}`).join("\n")}\n\n请补齐后重新提交。\n当前统计: ${JSON.stringify(stats)}`);
      }
      const safe = pagePath.replace(/^\/+/, "");
      const filePath = safe.startsWith(language + "/content/") ? path.join(getRepowikiRoot(targetPath), safe) : path.join(getContentDir(targetPath, language), safe);
      const res = await writeProtected(filePath, content);
      await autoRefresh(targetPath);
      return ok(`✅ 已写入 ${filePath}（${stats.chars} 字符，cite ${stats.cited} 文件，${stats.mermaid} 图）`);
    }

    if (name === "kb_write_card") {
      const { targetPath, cardPath, content, language = "zh" } = args;
      const { errors, stats } = validateCard(content);
      if (errors.length > 0) return fail(`[卡片校验不通过] ${errors.join("\n")}`);
      const safe = cardPath.replace(/^\/+/, "");
      const filePath = path.join(getKnowledgeDir(targetPath, language), safe);
      const res = await writeProtected(filePath, content);
      await autoRefresh(targetPath);
      return ok(`✅ 卡片已写入 ${filePath}（${stats.chars} 字符）`);
    }

    if (name === "kb_write_module_yaml") {
      const { targetPath, modulePath, data, language = "zh" } = args;
      const safe = modulePath.replace(/^\/+/, "");
      const doc = {
        schema_version: 1,
        module_path: data.module_path || safe.replace(/\//g, "."),
        title: data.title || safe,
        scope: data.scope || [],
        source_files: data.source_files || [],
        depends_on: data.depends_on || [],
        related_to: data.related_to || [],
      };
      const filePath = path.join(getKnowledgeDir(targetPath, language), safe, "_module.yaml");
      await writeProtected(filePath, yaml.dump(doc, { indent: 4, lineWidth: -1 }));
      await autoRefresh(targetPath);
      return ok(`✅ _module.yaml 已写入 ${filePath}`);
    }

    if (name === "kb_write_index_yaml") {
      const { targetPath, modules, branch = "", language = "zh" } = args;
      const doc = {
        schema_version: 1,
        locale: language === "en" ? "en-US" : "zh-CN",
        branch,
        nodes_managed: true,
        exported_at: new Date().toISOString().replace("T", " ").slice(0, 19) + "Z",
        modules,
      };
      const filePath = path.join(getKnowledgeDir(targetPath, language), "_index.yaml");
      await writeProtected(filePath, yaml.dump(doc, { indent: 4, lineWidth: -1 }));
      await autoRefresh(targetPath);
      return ok(`✅ _index.yaml 已写入 ${filePath}`);
    }

    if (name === "kb_memory_read") {
      const { targetPath, scope = "all", query, topic, full = false, domain } = args;
      const res = await readMemory(targetPath, { scope, query, topic, full, domain });
      return res.ok ? ok(JSON.stringify(res.out, null, 2)) : fail(res.error);
    }

    if (name === "kb_memory_write") {
      const { targetPath, topic, conclusion, basis = "", scope = "project", project, edits, sources = [], domain } = args;
      const memDir = getMemoryDir(targetPath);
      const isGlobal = scope === "global";
      const filePath = isGlobal
        ? path.join(GLOBAL_MEMORY_DIR, "GLOBAL.md")
        : path.join(memDir, "PROJECT.md");
      await ensureDir(path.dirname(filePath));

      // ① 精确修改通道（推荐）：只改命中的行，其余内容逐字节不动；find 必须唯一命中，否则整批拒绝
      if (edits !== undefined) {
        if (!Array.isArray(edits) || edits.length === 0) {
          return fail("edits 必须是非空数组；不用精确修改时请改传 topic + conclusion");
        }
        try {
          const r = await editMemoryFile(filePath, edits);
          await autoRefresh(targetPath);
          return ok(`✅ 记忆已精确修改 ${filePath}（${isGlobal ? "用户级" : "项目级"}）${r.noop ? "，无实际变更（未写盘）" : r.backup ? "，旧版已备份为 .bak" : ""}\n${r.summary}`);
        } catch (e) {
          if (e instanceof MemoryEditError) {
            const d = e.details || {};
            let hint = "";
            if (e.code === "NOT_FOUND" && Array.isArray(d.candidates) && d.candidates.length) {
              hint = `\n候选（按相似度，请照着改 find 为完整整行）：\n${d.candidates.map((c) => `  第 ${c.line} 行：${c.text}`).join("\n")}`;
            }
            if (e.code === "AMBIGUOUS" && Array.isArray(d.lines)) {
              hint = `\n命中行号：${d.lines.join("、")}——请把 find 补长到全文唯一`;
            }
            return fail(`精确修改未生效（${e.code}）：${e.message}${hint}\n（文件未被改动，修正 edits 后重试）`);
          }
          throw e;
        }
      }

      // ② 简单写入通道：topic + conclusion（同主题覆盖更新，结论差异大时旧结论划线废弃）
      if (!topic || !conclusion) {
        return fail("缺少 topic/conclusion；做精确修改请改传 edits");
      }

      let content = "";
      try { content = await fs.readFile(filePath, "utf8"); } catch (e) { }

      const today = new Date().toISOString().slice(0, 10);
      const norm = normalizeTopic(topic);

      // 过期判定走 lib/memory.mjs 的纯函数（带单测），这里只负责读写盘与回包
      const validity = makeSourceValidator(targetPath);
      const plan = isGlobal
        ? planGlobalWrite(content, { targetPath, topic, conclusion, basis, sources, today, project, validity })
        : planProjectWrite(content, { topic, conclusion, basis, sources, today, validity });
      if (!plan.ok) {
        // 无法客观判定旧结论是否过期：不写盘，把旧条目与新意图交回调用方裁决
        return fail(JSON.stringify({ code: plan.error, ...plan.review }, null, 2));
      }
      const updated = plan.text;
      // 落盘一律走原子写（.bak 备份 + 临时文件 rename）：避免写一半把记忆文件截断
      const { backup } = await atomicWrite(filePath, updated);
      // #5 域分片：项目记忆同时落到 domains/<domain>.md，
      // 命中 domain 的会话只需读该小文件，不必全量加载越来越长的 PROJECT.md
      if (!isGlobal) {
        const dom = domain || inferDomain(topic);
        const domFile = domainFilePath(targetPath, dom);
        // 必须先建目录再读/写：atomicWrite 的 tmp 文件落在同目录，
        // 目录不存在时 writeFile(tmp) 会以 ENOENT/ENOTDIR 失败（曾因此在首次写入时抛错）
        await ensureDir(path.dirname(domFile));
        let oldDom = "";
        try { oldDom = await fs.readFile(domFile, "utf8"); } catch (e) { oldDom = ""; }
        const domPlan = planProjectWrite(oldDom, { topic, conclusion, basis, sources, today, validity });
        if (domPlan.ok && domPlan.text !== oldDom) {
          await atomicWrite(domFile, domPlan.text);
        }
      }
      await autoRefresh(targetPath);
      return ok(`✅ 记忆已写入 ${filePath}（${isGlobal ? "用户级" : "项目级"}，主题: ${topic}，更新: ${today}）${backup ? "，旧版已备份为 .bak" : ""}${plan.note ? "\n" + plan.note : ""}`);
    }

    if (name === "kb_memory_conflicts") {
      const { targetPath, scope = "all", threshold = 0.15 } = args;
      const out = {};
      for (const [scene, file] of Object.entries(memoryFiles(targetPath, scope))) {
        let text = null;
        try { text = await fs.readFile(file, "utf8"); } catch (e) { text = null; }
        if (text === null) { out[scene] = null; continue; }
        const groups = findMemoryConflicts(text, { threshold });
        out[scene] = { total: groups.length, groups };
      }
      return ok(JSON.stringify(out, null, 2));
    }

    if (name === "kb_memory_merge") {
      const { targetPath, topic, conclusion, basis = "", sources = [], drop = [], scope = "project", domain } = args;
      const isGlobal = scope === "global";
      const filePath = isGlobal
        ? path.join(GLOBAL_MEMORY_DIR, "GLOBAL.md")
        : path.join(getMemoryDir(targetPath), "PROJECT.md");
      let content = "";
      try { content = await fs.readFile(filePath, "utf8"); } catch (e) { content = ""; }
      const today = new Date().toISOString().slice(0, 10);
      const plan = planMerge(content, { topic, conclusion, basis, sources, today, drop, validity: makeSourceValidator(targetPath) });
      if (!plan.ok) return fail(JSON.stringify({ code: plan.error, ...plan.review }, null, 2));
      if (plan.text === content) return ok("无需变更：合并结果与现状一致");
      await atomicWrite(filePath, plan.text);
      if (!isGlobal) {
        const dom = domain || inferDomain(topic);
        const domFile = domainFilePath(targetPath, dom);
        await ensureDir(path.dirname(domFile));
        let oldDom = "";
        try { oldDom = await fs.readFile(domFile, "utf8"); } catch (e) { oldDom = ""; }
        const domPlan = planMerge(oldDom, { topic, conclusion, basis, sources, today, drop, validity: makeSourceValidator(targetPath) });
        if (domPlan.ok && domPlan.text !== oldDom) await atomicWrite(domFile, domPlan.text);
      }
      await autoRefresh(targetPath);
      return ok(`✅ 已合并记忆 ${filePath}\n${plan.note}`);
    }

    if (name === "kb_read_knowledge") {
      const { targetPath, relPath } = args;
      const safe = relPath.replace(/^\/+/, "");
      const filePath = safe.startsWith("knowledge/") ? path.join(getKnowledgeDir(targetPath), safe.replace(/^knowledge\//, "")) : path.join(getRepowikiRoot(targetPath), safe);
      const content = await fs.readFile(filePath, "utf8");
      return ok(JSON.stringify({ path: filePath, bytes: content.length, content }, null, 2));
    }

    if (name === "kb_search") {
      const { targetPath, query, topN = 5, scope = "all" } = args;
      // scope → 向量 kind：wiki/knowledge 在索引里同属 kind=wiki（知识卡片位于 wiki/knowledge/**），memory/source 各自对应
      const kind = scope === "all" ? null
        : scope === "memory" ? "memory"
        : scope === "source" ? "source"
        : "wiki";
      const res = await vectorSearch(targetPath, query, { topN, kind });
      if (!res.ok) return fail(`检索失败: ${res.error}`);
      return ok(JSON.stringify(res, null, 2));
    }

    if (name === "kb_index") {
      const { targetPath, scope = "all" } = args;
      // 按 scope 精确控制，各自只执行一次（chunks.path 唯一约束保证幂等）
      const doVec = scope === "all" || scope === "vector";
      const doGraph = scope === "all" || scope === "graph";
      const v = doVec ? await vectorEnsureFresh(targetPath, { force: true }) : { ok: true, skipped: true };
      const g = doGraph ? await buildGraph(targetPath) : null;
      const out = { vector: v, graph: g ? { nodes: g.nodes, edges: g.edges } : null };
      return ok(JSON.stringify(out, null, 2));
    }

    if (name === "kb_graph_query") {
      const { targetPath, node = null, kind = null, depth = 1 } = args;
      const res = await queryGraph(targetPath, { node, kind, depth });
      if (!res.ok) return fail(res.error);
      return ok(JSON.stringify(res, null, 2));
    }

    if (name === "kb_cleanup") {
      const { targetPath, dryRun = true } = args;
      const products = await scanProducts(targetPath);
      const srcFiles = new Set(await collectSourceFiles(targetPath));
      const exists = (ref) => srcFiles.has(ref) || [...srcFiles].some((f) => f.endsWith("/" + ref));
      const candidates = [];
      for (const p of products) {
        // 有引用且引用全部不存在 → 空壳产物（无从溯源，知识库已发霉）
        if (p.refs.length > 0 && !p.refs.some(exists)) candidates.push({ product: p.product, refs: p.refs });
      }
      const moved = [];
      if (!dryRun && candidates.length > 0) {
        const trashDir = path.join(getRepowikiRoot(targetPath), ".meta", "trash", new Date().toISOString().slice(0, 10));
        for (const c of candidates) {
          const abs = path.join(path.join(targetPath, "wiki"), c.product);
          try {
            await ensureDir(trashDir);
            const dest = path.join(trashDir, path.basename(c.product));
            await fs.rename(abs, dest);
            moved.push({ product: c.product, archived: path.relative(targetPath, dest) });
          } catch (e) { /* 单个失败不影响其余 */ }
        }
        await autoRefresh(targetPath);
      }
      return ok(JSON.stringify({ ok: true, dryRun, total: products.length, candidates, archived: moved.length, moved }, null, 2));
    }

    if (name === "kb_rollback") {
      const { targetPath, relPath = null } = args;
      if (!relPath) {
        const backups = await fg(["wiki/**/*.bak"], { cwd: targetPath, onlyFiles: true, dot: true, unique: true });
        return ok(JSON.stringify({ ok: true, total: backups.length, backups }, null, 2));
      }
      const abs = path.join(path.join(targetPath, "wiki"), relPath.replace(/^\/+/, ""));
      const bak = abs + ".bak";
      let content;
      try { content = await fs.readFile(bak, "utf8"); } catch (e) {
        return fail(`恢复失败：${e.message}（无 .bak 备份？）`);
      }
      await writeProtected(abs, content);
      await autoRefresh(targetPath);
      return ok(`✅ 已从备份恢复 ${relPath}（恢复前版本已存为 .bak）`);
    }

    if (name === "kb_stats") {
      const { targetPath } = args;
      const wikiRoot = path.join(targetPath, "wiki");
      const pages = await fg(["zh/content/**/*.md", "en/content/**/*.md"], { cwd: wikiRoot, onlyFiles: true, unique: true });
      const cards = await fg(["knowledge/**/*.md"], { cwd: wikiRoot, onlyFiles: true, unique: true });
      const secCount = async (p) => { try { return (await fs.readFile(p, "utf8")).split("\n").filter((l) => l.startsWith("## ")).length; } catch (e) { return 0; } };
      const [memProject, memGlobal] = await Promise.all([
        secCount(path.join(wikiRoot, "memory", "PROJECT.md")),
        secCount(path.join(GLOBAL_MEMORY_DIR, "GLOBAL.md")),
      ]);
      // 索引状态：向量 chunks / 图谱节点边
      let chunks = 0, nodes = 0, edges = 0;
      try {
        const vdb = new DatabaseSync(vectorIndexPath(targetPath));
        chunks = vdb.prepare("SELECT COUNT(*) c FROM chunks").get().c;
        vdb.close();
      } catch (e) { /* 索引未构建 */ }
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
      const cov = srcFiles.length ? (referenced.size / srcFiles.length) * 100 : 0;
      return ok(JSON.stringify({
        ok: true,
        wiki: { pages: pages.length, cards: cards.length, memory: { project: memProject, global: memGlobal } },
        index: { chunks, graph: { nodes, edges } },
        source: { total: srcFiles.length, referenced: referenced.size, coverage: cov.toFixed(1) + "%" },
      }, null, 2));
    }

    if (name === "kb_init") {
      const { targetPath } = args;
      const indexExists = await fs.access(path.join(getKnowledgeDir(targetPath), "_index.yaml")).then(() => true).catch(() => false);
      if (!indexExists) {
        return ok(JSON.stringify({
          status: "not_initialized",
          message: "知识库不存在，请调用 kb_scan_project + kb_check_changes 建立基线，然后按 SKILL.md 流程生成。",
          next_steps: [
            "1. kb_scan_project targetPath=" + targetPath,
            "2. kb_check_changes targetPath=" + targetPath + " (首次会建立基线快照)",
            "3. 通读 README、config、入口文件理解架构",
            "4. 按模块生成知识卡片 (kb_write_card + kb_write_module_yaml)",
            "5. 生成 Repo Wiki (kb_write_wiki)",
            "6. 生成 _index.yaml (kb_write_index_yaml)"
          ]
        }, null, 2));
      }
      // 知识库已存在，返回统计
      const snapPath = getSnapshotPath(targetPath);
      let cardCount = 0, moduleCount = 0;
      try {
        const files = await fg("**/*.md", { cwd: path.join(targetPath, "wiki", "knowledge"), onlyFiles: true });
        cardCount = files.length;
        const modules = await fg("**/_module.yaml", { cwd: path.join(targetPath, "wiki", "knowledge"), onlyFiles: true });
        moduleCount = modules.length;
      } catch (e) { }
      return ok(JSON.stringify({
        status: "initialized",
        cards: cardCount,
        modules: moduleCount,
        message: "知识库已存在，可使用 kb_check_changes 检测变更并增量更新。"
      }, null, 2));
    }

    throw new Error(`未知工具: ${name}`);
  } catch (err) {
    return fail(`执行失败: ${err.message}`);
  }
}

function escapeRegExp(s) { return s.replace(/[.*+?^${}()|[\]\\]/g, "\\$&"); }


// 迷你 glob → 正则：仅支持 **、*、?（kb_check_changes 的 scope 过滤够用）
function globToRegExp(pat) {
  const esc = pat.replace(/[.+^${}()|[\]\\]/g, "\\$&");
  const re = esc.replace(/\*\*/g, "\u0000").replace(/\*/g, "[^/]*").replace(/\?/g, "[^/]").replace(/\u0000/g, ".*");
  return new RegExp("^" + re + "$");
}

// ---------- HTTP 模式（仿 phone-control 的远程 MCP，供 MiMo 以 remote URL 连接） ----------

async function startHttp() {
  const port = parseInt(process.env.WIKI_MCP_PORT || "9112", 10);
  // Web UI 独立端口（双端口模式）：设置了 WIKI_WEB_PORT 且与 MCP 端口不同时，
  // Web UI 单独监听该端口，MCP 保持 port；未设置或相同则退化为单端口共存（向后兼容）
  const webPort = process.env.WIKI_WEB_PORT ? parseInt(process.env.WIKI_WEB_PORT, 10) : null;
  // WIKI_WEB_ONLY=1：仅前台启动 Web UI（MCP 由常驻服务提供，不 listen MCP 端口）
  const webOnly = process.env.WIKI_WEB_ONLY === "1";
  // WIKI_DISABLE_WEB=1：服务常驻模式，仅 MCP（Web UI 由 wiki web 前台提供，跟随目录）
  const disableWeb = process.env.WIKI_DISABLE_WEB === "1";
  const sessionId = "wiki-knowledge-session";
  const serverInfo = { name: "wiki-knowledge-mcp", version: "1.0.0" };

  const send = (res, code, obj) => {
    res.writeHead(code, { "Content-Type": "application/json", "Mcp-Session-Id": sessionId });
    res.end(JSON.stringify(obj));
  };

  const httpServer = http.createServer(async (req, res) => {
    if (req.method !== "POST" || req.url !== "/mcp") {
      send(res, 405, { jsonrpc: "2.0", error: { code: -32600, message: "Method Not Allowed" } });
      return;
    }
    let body = "";
    try {
      for await (const chunk of req) body += chunk;
    } catch (e) { return; }
    let msg;
    try { msg = JSON.parse(body || "{}"); } catch (e) {
      send(res, 400, { jsonrpc: "2.0", error: { code: -32700, message: "Parse error" } });
      return;
    }
    const method = msg.method, params = msg.params || {}, id = msg.id;
    let result;
    if (method === "initialize") {
      result = { protocolVersion: "2024-11-05", capabilities: { tools: { listChanged: true } }, serverInfo };
    } else if (method === "initialized" || method === "notifications/initialized") {
      result = null;
    } else if (method === "tools/list") {
      result = { tools: TOOLS };
    } else if (method === "tools/call") {
      try {
        const { text, isError } = await executeTool(params.name, params.arguments || {});
        result = { content: [{ type: "text", text }], structuredContent: { result: text }, isError };
      } catch (e) {
        result = { content: [{ type: "text", text: `Error: ${e.message}` }], structuredContent: { result: `Error: ${e.message}` }, isError: true };
      }
    } else if (method === "ping") {
      result = {};
    } else {
      send(res, 200, { jsonrpc: "2.0", id, error: { code: -32601, message: `Not found: ${method}` } });
      return;
    }
    if (id != null) {
      const resp = { jsonrpc: "2.0", id };
      if (result !== null && result !== undefined) resp.result = result;
      send(res, 200, resp);
    } else {
      res.writeHead(202);
      res.end();
    }
  });

  // 挂载 Web UI（IMPROVEMENTS.md #5）：GET / 渲染可视化页面，其余请求（含 POST /mcp）保持原处理。
  // 展示哪个仓库由 WIKI_WEB_TARGET 指定（指向目标仓库根），缺省用启动目录。
  const targetPath = process.env.WIKI_WEB_TARGET || process.cwd();

  if (webOnly && webPort) {
    // 仅前台 Web UI 模式：MCP 由常驻服务提供，本进程只挂 Web UI（wiki web 在服务已运行时自动采用）
    const webServer = http.createServer();
    await mountWebUI(webServer, { targetPath });
    webServer.listen(webPort, "0.0.0.0", () => console.error(`Wiki Web UI on http://0.0.0.0:${webPort}/ (MCP 由常驻服务提供)`));
  } else if (disableWeb) {
    // 服务常驻模式：仅 MCP，不挂 Web UI（start.sh / wiki service install 默认；Web UI 由 wiki web 前台提供）
    httpServer.listen(port, "0.0.0.0", () => console.error(`Wiki Knowledge MCP HTTP on http://0.0.0.0:${port}/mcp (Web UI 由 wiki web 前台提供)`));
  } else if (webPort && webPort !== port) {
    // 双端口模式：Web UI 独立监听 webPort，MCP 保持 port，互不抢占（wiki web / start.sh 默认行为）
    const webServer = http.createServer();
    await mountWebUI(webServer, { targetPath });
    webServer.listen(webPort, "0.0.0.0", () => console.error(`Wiki Web UI on http://0.0.0.0:${webPort}/`));
    httpServer.listen(port, "0.0.0.0", () => console.error(`Wiki Knowledge MCP HTTP on http://0.0.0.0:${port}/mcp`));
  } else {
    // 单端口兼容模式：GET /（Web UI）与 POST /mcp 共存于同一端口
    await mountWebUI(httpServer, { targetPath });
    httpServer.listen(port, "0.0.0.0", () => console.error(`Wiki Knowledge MCP HTTP on http://0.0.0.0:${port}/mcp`));
  }
}

async function main() {
  if (process.env.WIKI_MCP_PORT) {
    await startHttp();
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
