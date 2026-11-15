#!/usr/bin/env node
// Repo Wiki MCP Server —— 本地知识中心生成器（别名：wiki / wiki 知识图谱）
// 提供：变更检测、Repo Wiki 文档与知识卡片写入校验、知识卡片、记忆读写
import { Server } from "@modelcontextprotocol/sdk/server/index.js";
import { StdioServerTransport } from "@modelcontextprotocol/sdk/server/stdio.js";
import { CallToolRequestSchema, ListToolsRequestSchema } from "@modelcontextprotocol/sdk/types.js";
import { createHash } from "crypto";
import fsSync from "node:fs";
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
// 知识库目录布局与「扫描忽略目录」的单一来源（拆出的库模块，见 lib/）
import {
  getRepowikiRoot, getLangDir, getContentDir, getKnowledgeDir,
  getMetaDir, getMemoryDir, getSnapshotPath, getGlobalMemoryDir,
} from "./lib/paths.mjs";
import { ignoreGlobs } from "./lib/ignore.mjs";
// 长期记忆目录层：kb_memory_read 默认只返回目录，正在改的正文读取也走这里
import { splitSections, sectionUpdated, sectionSummary, sectionProjects } from "./lib/memory-index.mjs";
import { parseSourceFiles, parseConclusions, assessSection } from "./lib/memory-expiry.mjs";

process.on("warning", (w) => {
  if (w.name === "ExperimentalWarning" && String(w.message).includes("SQLite")) return;
  console.warn(w);
});

const server = new Server(
  { name: "wiki-knowledge-mcp", version: "1.0.0" },
  { capabilities: { tools: {} } }
);

// 全局记忆（用户级）目录：仓库外统一存放，与 vector.js 的 GLOBAL_MEMORY_DIR 同源（lib/paths.mjs）
const GLOBAL_MEMORY_DIR = getGlobalMemoryDir();

// ---------- 长期记忆分层读取（kb_memory_read） ----------
// 为什么分层：PROJECT.md 会随项目积累越来越长，而「会话开始加载记忆」是强制动作。
// 一次性返回全文 = 强制把历史结论灌进上下文，条目一多就爆。
// 读法：
//   层1 目录  无 query                → 每节 {topic, updated, bytes, lines, summary}
//   层2 检索  有 query                → 只返回命中的节条目（仍不带正文）
//   层3 正文  有 query + topic（或 full）→ 命中节返回 body 全文
// 写侧不变：kb_memory_write 仍按节整份写；读取按需，二者互不影响。
function memoryFiles(targetPath, scope) {
  const files = {};
  if (scope === "project" || scope === "all") files.project = path.join(getMemoryDir(targetPath), "PROJECT.md");
  if (scope === "global" || scope === "all") files.global = path.join(GLOBAL_MEMORY_DIR, "GLOBAL.md");
  return files;
}

function indexEntryOf(sec, scene) {
  const entry = {
    scope: scene,
    topic: sec.topic,
    updated: sectionUpdated(sec.body) || null,
    bytes: Buffer.byteLength(sec.body),
    lines: sec.body.split("\n").length,
  };
  if (scene === "global") {
    const projects = sectionProjects(sec.body);
    if (projects.length) entry.projects = projects;
  }
  const summary = sectionSummary(sec.body, 60);
  if (summary) entry.summary = summary;
  return entry;
}

// 返回 {ok:true, out} 或 {ok:false, error}
async function readMemory(targetPath, { scope, query, topic, full }) {
  const out = {};
  for (const [scene, file] of Object.entries(memoryFiles(targetPath, scope))) {
    let text = null;
    try { text = await fs.readFile(file, "utf8"); } catch (e) { text = null; }
    if (text === null) { out[scene] = null; continue; }
    const secs = splitSections(text);
    // 层1：目录
    if (!query) { out[scene] = secs.map((s) => indexEntryOf(s, scene)); continue; }

    const q = String(query).toLowerCase();
    const hits = secs.filter((s) => s.body.toLowerCase().includes(q)
      || (topic && normalizeTopic(s.topic) === normalizeTopic(String(topic))));
    // 层3：指定 topic（精确）或 full（批量）才展开正文
    if (topic) {
      const picked = hits.filter((s) => normalizeTopic(s.topic) === normalizeTopic(String(topic)));
      if (!picked.length) {
        return { ok: false, error: `未找到主题「${topic}」${hits.length ? "；相近: " + hits.map((s) => s.topic).join(" / ") : ""}` };
      }
      out[scene] = picked.map((s) => ({ ...indexEntryOf(s, scene), body: s.body }));
    } else if (full) {
      out[scene] = hits.map((s) => ({ ...indexEntryOf(s, scene), body: s.body }));
    } else {
      // 层2：只给条目，不正文
      out[scene] = hits.map((s) => indexEntryOf(s, scene));
    }
  }
  return { ok: true, out };
}

// ---------- 快照/变更检测 ----------
// 快照 = { 文件: { size, mtime, hash } }
//   hash 用于内容级复核：mtime/size 变化时排除 touch/checkout 等抖动误报，
//   也能捕获「内容变了但 size 未变」的修改。首轮建基线全量算 hash，旧快照无 hash 时平滑迁移。
// 忽略的扫描目录（node_modules/dist/wiki/...)统一来自 lib/ignore.mjs，本文件不再维护本地副本。

async function hashFile(filePath) {
  const buf = await fs.readFile(filePath);
  return createHash("sha256").update(buf).digest("hex");
}

async function buildSnapshot(targetPath, scope = null, oldSnap = null) {
  const include = scope && scope.length ? scope : ["**/*"];
  const files = await fg(include, {
    cwd: targetPath,
    ignore: ignoreGlobs(["**/.git/**"]),
    onlyFiles: true,
    dot: true,
    unique: true,
  });
  const snapshot = {};
  for (const f of files) {
    const abs = path.join(targetPath, f);
    try {
      const st = await fs.stat(abs);
      // 从旧快照继承 hash：未变文件直接沿用，变更文件在 compareSnapshots 复核时重算写回，保证写盘快照 hash 不丢失
      snapshot[f] = { size: st.size, mtime: st.mtimeMs, hash: oldSnap?.[f]?.hash ?? null };
    } catch (e) { /* 忽略消失文件 */ }
  }
  return snapshot;
}

// 为快照全部文件补算内容 hash（首轮建基线时调用，让后续检测具备内容级复核能力）
async function hashAll(snapshot, targetPath) {
  for (const [f, meta] of Object.entries(snapshot)) {
    try { meta.hash = await hashFile(path.join(targetPath, f)); } catch (e) { meta.hash = null; }
  }
}

async function compareSnapshots(oldSnap, newSnap, targetPath) {
  const changed = [], added = [], removed = [];
  for (const [f, meta] of Object.entries(newSnap)) {
    const old = oldSnap[f];
    if (!old) { added.push(f); continue; }
    if (old.size !== meta.size || Math.abs(old.mtime - meta.mtime) > 1) {
      // 内容级复核：无条件重算 hash 并写回（快照保持新鲜；旧快照无 hash 时迁移期自动补 hash）
      let h = null;
      try { h = await hashFile(path.join(targetPath, f)); meta.hash = h; } catch (e) { }
      // 有旧 hash 且内容相同 → 只是 touch/checkout 抖动；size 变化必为真变更，不豁免
      if (old.hash && h && h === old.hash && old.size === meta.size) continue;
      changed.push(f);
    }
  }
  for (const f of Object.keys(oldSnap)) {
    if (!newSnap[f]) removed.push(f);
  }
  return { changed, added, removed };
}

// ---------- 变更 → 知识产物 反向映射 ----------
// 解析知识库内所有产物对源码的引用：
//   知识卡片 front matter 的 source_files 字段
//   wiki 页面 <cite> 区块的 file:// 引用
// 返回 Map: 源码相对路径(归一) -> Set(产物相对 wiki/ 的路径)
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
    if (f.startsWith("knowledge/")) {
      const fm = content.match(/^---\n([\s\S]*?)\n---/);
      if (fm) {
        let doc;
        try { doc = yaml.load(fm[1]) || {}; } catch (e) { doc = {}; }
        for (const s of doc.source_files || []) add(String(s), f);
      }
    }
    const cite = content.match(/<cite>([\s\S]*?)<\/cite>/);
    if (cite) {
      for (const m of cite[1].matchAll(/file:\/\/([^\s)\]]+)/g)) add(decodeURIComponent(m[1]), f);
    }
  }
  return map;
}

// 变更文件列表 → 受影响产物（source_files 支持纯文件名/相对路径，双向后缀匹配；同一变更文件命中的多个产物合并）
function mapAffected(files, srcMap) {
  const out = {};
  for (const [src, prods] of srcMap) {
    const hit = files.find((f) => f === src || f.endsWith("/" + src) || src.endsWith("/" + f));
    if (hit) {
      if (!out[hit]) out[hit] = new Set();
      for (const p of prods) out[hit].add(p);
    }
  }
  for (const k of Object.keys(out)) out[k] = [...out[k]].sort();
  return out;
}

// ---------- 知识清理（kb_cleanup） ----------

// 产物 → 源码引用（正向扫描）：用于检测「引用源码已不存在」的空壳卡片/页面
async function scanProducts(targetPath) {
  const wikiRoot = path.join(targetPath, "wiki");
  const files = await fg(["knowledge/**/*.md", "zh/content/**/*.md", "en/content/**/*.md"], {
    cwd: wikiRoot, onlyFiles: true, unique: true,
  });
  const out = [];
  for (const f of files) {
    let content;
    try { content = await fs.readFile(path.join(wikiRoot, f), "utf8"); } catch (e) { continue; }
    const refs = new Set();
    if (f.startsWith("knowledge/")) {
      const fm = content.match(/^---\n([\s\S]*?)\n---/);
      if (fm) {
        let doc;
        try { doc = yaml.load(fm[1]) || {}; } catch (e) { doc = {}; }
        for (const s of doc.source_files || []) refs.add(String(s).replace(/^\.\//, "").replace(/\\/g, "/"));
      }
    }
    const cite = content.match(/<cite>([\s\S]*?)<\/cite>/);
    if (cite) {
      for (const m of cite[1].matchAll(/file:\/\/([^\s)\]]+)/g)) refs.add(decodeURIComponent(m[1]).replace(/^\.\//, "").replace(/\\/g, "/"));
    }
    out.push({ product: f, refs: [...refs] });
  }
  return out;
}

// 源码文件集（不含 wiki/），供空壳判定
async function collectSourceFiles(targetPath) {
  return fg(["**/*"], {
    cwd: targetPath,
    ignore: ignoreGlobs(["**/.git/**"]),
    onlyFiles: true, dot: true, unique: true,
  });
}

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
      description: "读取长期记忆。返回 wiki/memory/PROJECT.md（项目级）与 GLOBAL.md（用户级）内容。会话开始时应调用一次以加载既有知识。",
      inputSchema: {
        type: "object",
        properties: {
          targetPath: { type: "string", description: "仓库根绝对路径" },
          scope: { type: "string", enum: ["project", "global", "all"], description: "读取范围，默认 all" },
        },
        required: ["targetPath"],
      },
    },
    {
      name: "kb_memory_write",
      description: "写入长期记忆。两条通道：① 精确修改（推荐，冲突整合/删过期内容用它）传 edits —— 像改文档一样只动指定的整行（replace/delete/insertBefore/insertAfter/append），未命中的内容逐字节不动，不整份重写；find 必须整行完全一致且唯一命中，否则整批拒绝不改文件，并返回候选行。② 简单写入传 topic+conclusion —— 同主题覆盖更新，结论差异大时旧结论划线废弃。GLOBAL 支持多项目命名空间：同主题按项目并存不覆盖。PROJECT.md 存项目级约定/架构事实；GLOBAL.md 存用户跨项目偏好（按项目命名空间共享）。",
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
            description: "依据文件（相对仓库根的路径，一行一个 === 写入 - **文件**： 行）。过期判定只看它：旧条目的依据文件全部不存在才会被直接替换；仍存在则并存并标「冲突」待人工裁决；旧条目没声明依据时返回 NEEDS_REVIEW 不写盘",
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

// 依据文件的客观有效性：kb_memory_write 判断旧结论是否过期时用
//   missing -> 文件不存在（旧结论失去代码支撑）
//   changed -> 文件存在但内容 hash 与条目声明的不符（依据已改，旧结论可能过时）
//   valid   -> 文件存在（未声明 hash 时只能证明还在，不能证明没变）
// 必须同步实现：记忆写入是纯同步文本处理，不走 async。
// 同名 topic 去重：多节合并成一节（保留第一处位置，正文依次拼接，标题只留一个）。
// 只合并、不删结论行——删行必须走 edits。
function mergeSameTopic(text, topic) {
  const key = normalizeTopic(topic);
  const secs = splitSections(text);
  const hit = secs.filter((s) => normalizeTopic(s.topic) === key);
  if (hit.length <= 1) return text;
  const bodies = hit.map((s) => s.body.split("\n").slice(1).join("\n").trim()).filter(Boolean);
  const merged = `## ${hit[0].topic}\n${bodies.join("\n\n")}\n\n`;
  // 边界连续：按 hit 的 [start, end) 逐段替换，第一个换成合并结果，其余换成空
  let out = "";
  let cur = 0;
  let done = false;
  for (const s of hit) {
    out += text.slice(cur, s.start);
    out += done ? "" : merged;
    done = true;
    cur = s.end;
  }
  return out + text.slice(cur);
}

function makeSourceValidator(targetPath) {
  const root = path.resolve(targetPath);
  return (rel) => {
    const clean = String(rel || "").replace(/#sha256=[0-9a-f]+$/i, "");
    const abs = path.resolve(root, clean);
    if (abs !== root && !abs.startsWith(root + path.sep)) return "missing";
    try {
      if (fsSync.statSync(abs).isFile()) return "valid";
    } catch (e) { }
    return "missing";
  };
}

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
      const { targetPath, scope = "all", query, topic, full = false } = args;
      const res = await readMemory(targetPath, { scope, query, topic, full });
      return res.ok ? ok(JSON.stringify(res.out, null, 2)) : fail(res.error);
    }

    if (name === "kb_memory_write") {
      const { targetPath, topic, conclusion, basis = "", scope = "project", project, edits, sources = [] } = args;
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

      let updated = content, warn = "";
      let note = "";   // 过期判定说明（替换/并存/待裁决）
      let review = null; // NEEDS_REVIEW 载荷：无法客观判定时交回调用方
      // 按归一化 topic 定位已有节：同义异写（如「配置 系统」vs「配置系统」）自动归并
      let m = null, start = -1;
      const re = /^## (.+)$/gm;
      while ((m = re.exec(content)) !== null) {
        if (normalizeTopic(m[1]) === norm) { start = m.index; break; }
      }
      if (isGlobal) {
        // GLOBAL 多项目命名空间（需求 #10）：同一 topic 节内按「- **项目**：<name>」子条目并存，
        // 不同项目互不覆盖；旧格式节内无「- **项目**」行视为通用偏好（project="*"）兼容保留。
        // project 未显式传时默认取仓库目录名；显式 "*" 表示写入通用偏好（不带项目行）。
        const hasProject = project !== undefined;
        const rawProject = hasProject ? String(project).trim() : undefined;
        const sectionBody = start >= 0 ? parseGlobalSection(content.slice(start)) : null;
        // effProj：实际写入的项目名；"*" 表示通用偏好（无项目行）
        let effProj = hasProject ? rawProject : path.basename(targetPath);
        let targetIdx = -1;
        if (sectionBody && sectionBody.entries.length > 0) {
          if (!hasProject || rawProject === "*") {
            // 通用语义：优先更新节内通用条目（旧格式兼容，保持无项目行）
            targetIdx = sectionBody.entries.findIndex((e) => e.project === "*");
            if (targetIdx === -1 && !hasProject) {
              // 节内全是项目条目且未显式传 project → 按默认仓库目录名落位对应项目条目
              effProj = path.basename(targetPath);
              targetIdx = sectionBody.entries.findIndex((e) => e.project === effProj);
            }
            // 显式 "*" 且节内无通用条目 → targetIdx 保持 -1，走新增通用条目分支
          } else {
            targetIdx = sectionBody.entries.findIndex((e) => e.project === effProj);
          }
        }
        const newEntries = [];
        if (targetIdx >= 0) {
          // 更新既有子条目：沿用结论冲突检测（差异大时旧结论划线废弃 + 警告）
          const oldEntry = sectionBody.entries[targetIdx];
          const oldText = oldEntry.lines.join("\n");
          // GLOBAL 与 PROJECT 同一套过期判定：依据文件全没了才替换，否则交给人工裁决
          const globalVerdict = assessSection(oldText, makeSourceValidator(targetPath));
          const lines = [];
          if (oldEntry.project !== "*") lines.push(`- **项目**：${oldEntry.project}`);
          lines.push(`- **结论**：${conclusion}`);
          if (basis) lines.push(`- **依据**：${basis}`);
          for (const f of sources) lines.push(`- **文件**：${f}`);
          lines.push(`- **更新**：${today}`);
          if (globalVerdict.stale) {
            note = `旧子条目（项目 ${oldEntry.project}）的依据文件已全部不存在，已直接替换、未保留废弃痕迹`;
          } else {
            lines.push(`- **待裁决**：旧结论「${(parseConclusions(oldText)[0] || "").slice(0, 40)}」按依据未判过期，如已推翻请用 edits 直接删改该行`);
            warn = `⚠️ 旧子条目（项目 ${oldEntry.project}）的依据文件仍存在，未判定过期，新旧结论已并存`;
          }
          oldEntry.lines = lines;
          newEntries.push(...sectionBody.entries);
        } else {
          // 新增子条目（新节首条目 / 同 topic 不同 project 并存 / 通用条目新增）
          const lines = [];
          if (effProj !== "*") lines.push(`- **项目**：${effProj}`);
          lines.push(`- **结论**：${conclusion}`);
          if (basis) lines.push(`- **依据**：${basis}`);
          for (const f of sources) lines.push(`- **文件**：${f}`);   // 依据文件：过期判定的客观证据
          lines.push(`- **更新**：${today}`);
          if (sectionBody && effProj === "*") {
            // 显式 "*" 新增通用条目：保留已有项目条目（互不覆盖）
            newEntries.push(...sectionBody.entries.filter((e) => e.project !== "*"));
          } else if (sectionBody) {
            // 不同 project 并存：保留既有全部子条目，追加新项目条目
            newEntries.push(...sectionBody.entries);
          }
          newEntries.push({ project: effProj, lines });
        }
        // 节内子条目间空一行分隔；节尾不留尾随换行（拼接时由节后内容自然衔接）
        const newSection = `## ${topic}\n` + newEntries.map((e) => e.lines.join("\n")).join("\n\n");
        updated = start >= 0
          ? content.slice(0, start) + newSection + content.slice(start + sectionBody.raw.length)
          : content.trimEnd() + (content.trim() ? "\n\n" : "") + newSection;
        updated = mergeSameTopic(updated, topic);
      } else {
        // scope=project（PROJECT.md 单条目、无项目字段）
        // 过期判定（替代旧的「划线墓碑」）：只按依据文件是否还存在来判，不按字面相似度。
        //   missing-all -> 旧结论已无代码支撑，直接替换，不留墓碑
        //   unknown     -> 无依据文件可判，不擅自动旧条目，返回 NEEDS_REVIEW 让调用方读码后走 edits
        //   其余        -> 依据仍在，陈旧不等于错误：并存追加并标「冲突」，等人工裁决
        const fileLines = sources.map((f) => `- **文件**：${f}\n`).join("");
        const newEntry = `## ${topic}\n- **结论**：${conclusion}\n${basis ? `- **依据**：${basis}\n` : ""}${fileLines}- **更新**：${today}\n`;
        if (start >= 0) {
          const rest = content.slice(start);
          const next = rest.search(/\n(?=## )/);
          const oldSection = next === -1 ? rest : rest.slice(0, next);
          // 判定对象 = 旧条目自己的依据文件（不是新结论的 sources）：
          // 旧依据全没了才说明旧结论过期、可被替换；否则新旧并存待人工裁决
          const verdict = assessSection(oldSection, makeSourceValidator(targetPath));
          if (verdict.stale) {
            // 旧节依据全没了：直接替换，不留墓碑行
            updated = content.slice(0, start) + newEntry + content.slice(start + oldSection.length);
            note = `旧条目的依据文件已全部不存在（${verdict.files.map((f) => f.file).join(" / ")}），已直接替换、未保留废弃痕迹`;
          } else if (verdict.status === "unknown") {
            // 无法客观判定：不覆盖旧条目，交回调用方裁决
            review = {
              old: parseConclusions(oldSection),
              intent: conclusion,
              sources: sources,
              hint: parseSourceFiles(oldSection).length
                ? "旧条目的依据文件部分变化，未全部失效。请读代码后二选一：仍成立 -> 用 edits 把旧条目的结论/文件行直接改掉；被推翻 -> 用 edits replace 掉旧结论行（不要新增已废弃标记）"
                : "旧条目没有声明依据文件行，工具无法判断它是否过期。请读代码后二选一：仍成立 -> 用 edits 只补充依据文件行；被推翻 -> 用 edits 的 replace 直接改掉旧结论行（不要新增已废弃标记）",
            };
          } else {
            // 依据仍存在：并存 + 标冲突，不划线墓碑。
            // 新结论的 ## 标题必须去掉——oldSection 是同一节，不能拼出第二个同名标题
            const newBody = newEntry.split("\n").slice(1).join("\n").trim();
            updated = content.slice(0, start) + oldSection.trimEnd() + `\n\n> 以下为新结论（${today} 写入），与上方结论并存，依据文件仍存在，待人工裁决\n\n${newBody}\n` + content.slice(start + oldSection.length);
            note = `旧结论的依据文件仍存在（${verdict.files.map((f) => `${f.file}=${f.v}`).join(" / ")}），未判定过期，新结论以「冲突并存」写入`;
          }
        } else {
          updated = content.trimEnd() + (content.trim() ? "\n\n" : "") + newEntry;
        }
      }
      // 无法客观判定旧结论是否过期：不写盘，把旧条目与新意图一起交回调用方，
      // 由持有代码上下文的一方走 edits 精确整合（避免「后写者一律算数」）
      if (review) {
        return fail(JSON.stringify({ code: "NEEDS_REVIEW", ...review }, null, 2));
      }
      // 落盘一律走原子写（.bak 备份 + 临时文件 rename）：避免写一半把记忆文件截断
      const { backup } = await atomicWrite(filePath, updated);
      await autoRefresh(targetPath);
      return ok(`✅ 记忆已写入 ${filePath}（${isGlobal ? "用户级" : "项目级"}，主题: ${topic}，更新: ${today}）${backup ? "，旧版已备份为 .bak" : ""}${note ? "\n" + note : ""}${warn ? "\n" + warn : ""}`);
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

// 记忆 topic 归一化：全角→半角、去空白/常见标点（含半角 !?，因全角标点已先转半角）、小写（同义异写可归并到同一节）
function normalizeTopic(topic) {
  return String(topic)
    .replace(/[\uFF01-\uFF5E]/g, (c) => String.fromCharCode(c.charCodeAt(0) - 0xFEE0))
    .replace(/\u3000/g, " ")
    .toLowerCase()
    .replace(/[\s，。、；：！？!?.,;:""''（）()\[\]【】·…—\-_]/g, "");
}

// 结论关键词重叠率，用于冲突检测：越低越可能「结论变了」
// 粒度 = CJK 二元组 + ASCII 整词（避免把 YAML 拆成 YA/AM/ML 三个单元虚增重叠）
function overlapRatio(a, b) {
  if (!a || !b) return 0;
  const grams = (s) => {
    const set = [];
    for (const seg of (s.match(/[\u4e00-\u9fff]+/g) || [])) {
      for (let i = 0; i < seg.length - 1; i++) set.push(seg.slice(i, i + 2));
    }
    for (const w of (s.match(/[a-z0-9_]+/gi) || [])) if (w.length >= 2) set.push("w:" + w.toLowerCase());
    return set;
  };
  const ga = grams(a), gb = grams(b);
  if (ga.length === 0 || gb.length === 0) return 0;
  const sa = new Set(ga);
  let hit = 0;
  for (const g of gb) if (sa.has(g)) hit++;
  return hit / ga.length;
}

// ---------- HTTP 模式（仿 phone-control 的远程 MCP，供 MiMo 以 remote URL 连接） ----------

// 解析 GLOBAL.md 某节内的子条目（多项目命名空间，需求 #10）：
// 以「- **项目**：」或「- **结论**：」开头的行是子条目起点，其后行（依据/更新/已废弃）归属该条目；
// 无「- **项目**：」行的旧格式条目视为通用偏好（project="*"），写入时兼容保留、不互相覆盖。
function parseGlobalSection(section) {
  const entries = [];
  let cur = null;
  for (const line of section.split("\n")) {
    const startProj = line.match(/^[*-]\s*\*\*项目\*\*[：:]\s*(.*)$/);
    const startConc = line.match(/^[*-]\s*\*\*结论\*\*[：:]/);
    if (startProj) {
      // 带项目行的新子条目起点
      cur = { project: startProj[1].trim() || "*", lines: [line], hasConclusion: false };
      entries.push(cur);
    } else if (startConc) {
      if (cur && !cur.hasConclusion) {
        // 项目条目或通用条目自身的结论行（紧随条目前导行）
        cur.lines.push(line);
        cur.hasConclusion = true;
      } else {
        // 旧格式通用条目（无项目行）的起点
        cur = { project: "*", lines: [line], hasConclusion: true };
        entries.push(cur);
      }
    } else if (cur) {
      // 子条目的附属行（依据/更新/已废弃等）
      cur.lines.push(line);
    }
  }
  return { raw: section, entries };
}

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
main().catch((e) => { console.error(e); process.exit(1); });
