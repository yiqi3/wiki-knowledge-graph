// lib/web/data.mjs —— Web UI 的数据取数（统计摘要 / 图谱 / 文件清单）
//
// 取数口径与 server.mjs 的 kb_stats 保持一致：同一个仓库在两处看到的数字不能互相打脸。
// 因此「源码文件集」与「产物→源码映射」不在这里另写一份，直接复用 lib/products.mjs
// （kb_check_changes / kb_cleanup 用的是同一份实现）。
import fs from "fs/promises";
import path from "path";
import fg from "fast-glob";
import { DatabaseSync } from "node:sqlite";
import { graphDbPath } from "../../graph.js";
import { indexPath as vectorIndexPath } from "../../vector.js";
import { getGlobalMemoryDir } from "../paths.mjs";
import { collectSourceFiles, buildSourceMap } from "../products.mjs";

// 全局记忆目录：与 server.mjs/vector.js 同源（lib/paths.mjs），可用 WIKI_MEMORY_DIR 覆盖
const GLOBAL_MEMORY_DIR = getGlobalMemoryDir();

// 图谱大图截断阈值：节点超过该数量时只保留连接度最高的节点（避免 SVG 渲染卡顿）
const MAX_GRAPH_NODES = 200;

// 覆盖率分母与 kb_cleanup 的口径不同：这里要放开 wiki/（把它一起算进分母），
// 其余忽略目录（node_modules/dist 等）照旧——放开的是「wiki 不忽略」，不是「什么都扫」。
// 这是拆分前 wiki-web.js 的既有行为，保持一致以免覆盖率数字跳变。
const COVERAGE_UNIGNORE = ["wiki"];

// ---------- 统计 ----------

// 源码覆盖率：被知识产物（卡片 source_files / 页面 cite）引用到的源码文件比例
async function sourceCoverage(targetPath) {
  const srcFiles = await collectSourceFiles(targetPath, { unignore: COVERAGE_UNIGNORE });
  const srcMap = await buildSourceMap(targetPath);
  const referenced = new Set();
  for (const [ref] of srcMap) {
    for (const sf of srcFiles) if (sf === ref || sf.endsWith("/" + ref)) { referenced.add(sf); break; }
  }
  const coverage = srcFiles.length ? (referenced.size / srcFiles.length) * 100 : 0;
  return {
    sourceTotal: srcFiles.length,
    sourceReferenced: referenced.size,
    coverage: coverage.toFixed(1),
  };
}

// 记忆条数 = 各记忆文件内 "## " 章节数（与 server.mjs kb_stats 相同口径）
async function countSections(p) {
  try { return (await fs.readFile(p, "utf8")).split("\n").filter((l) => l.startsWith("## ")).length; } catch (e) { return 0; }
}

// 索引状态：向量 chunks / 图谱节点与边（db 不存在时静默为 0，Web UI 不能因为没建索引就整页失败）
async function indexCounts(targetPath) {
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
  return { chunks, nodes, edges };
}

// 统计摘要：页面/卡片/记忆条数、索引状态、源码覆盖率
export async function computeStats(targetPath) {
  const wikiRoot = path.join(targetPath, "wiki");
  const pages = await fg(["zh/content/**/*.md", "en/content/**/*.md"], { cwd: wikiRoot, onlyFiles: true, unique: true });
  const cards = await fg(["knowledge/**/*.md"], { cwd: wikiRoot, onlyFiles: true, unique: true });
  const [memProject, memGlobal] = await Promise.all([
    countSections(path.join(wikiRoot, "memory", "PROJECT.md")),
    countSections(path.join(GLOBAL_MEMORY_DIR, "GLOBAL.md")),
  ]);
  const idx = await indexCounts(targetPath);
  const cov = await sourceCoverage(targetPath);
  return {
    pages: pages.length,
    cards: cards.length,
    memory: memProject + memGlobal,
    ...idx,
    ...cov,
  };
}

// ---------- 图谱 ----------

// 读取全部节点/边，并为节点附带连接度（degree，供前端大图截断时按重要度保留）
export async function loadGraph(targetPath) {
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
export function truncateGraph(graph, max = MAX_GRAPH_NODES) {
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

// ---------- 文件清单 ----------

// 知识库文件清单：wiki 页面 / 知识卡片 / 记忆（返回相对路径，便于展示）
export async function loadFileLists(targetPath) {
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
