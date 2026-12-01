// lib/prepare/units.mjs —— 把知识产物加载成「可预算的单元」
//
// 一个 Unit 是 kb_prepare 的原子供给单位：要么整篇提供，要么整篇不给（绝不截断）。
// 所以每个 Unit 必须自带三样东西：多大（tokens）、多重要（tier）、属于谁（moduleName）。
//
// tier 由 category 映射而来（docs/P1-DESIGN.md §4.1）：
//   HIGH   安全 / 外部集成 / 错误处理   —— 横切约定，改动风险大
//   NORMAL 模块架构 / 模块概述 / 其它
//   LOW    技术栈 / 编码规范            —— 查阅型，可后置
// 注意：tier 只是「排序优先级」，**不是**「任务必读」。把 tier 当 required 会在
// 45.7% 覆盖率下频繁误阻断，让 agent 学会忽略这个信号（见 §7.2）。
//
// token 计算需要读全文，但读完即弃——不缓存正文，因为 kb_prepare 只返回路径，
// 正文由 agent 自己 kb_read_knowledge 取（§10.1 已论证：返回正文等于抹掉预算意义）。
import fs from "fs/promises";
import path from "path";
import fg from "fast-glob";
import { getKnowledgeDir, getRepowikiRoot, getContentDir, getMemoryDir } from "../paths.mjs";
import { parseCardFrontMatter, isShellProduct, collectSourceFiles, normRef } from "../products.mjs";
import { estimateTokens } from "./token-estimate.mjs";
import { loadModuleIndex } from "./module-index.mjs";

// category → tier。未列出的 category 落 NORMAL（宁可给中间档，不擅自判低）
const HIGH_CATEGORIES = new Set(["安全", "外部集成", "错误处理"]);
const LOW_CATEGORIES = new Set(["技术栈", "编码规范"]);

export function tierOfCategory(category) {
  const c = String(category || "").trim();
  if (HIGH_CATEGORIES.has(c)) return "HIGH";
  if (LOW_CATEGORIES.has(c)) return "LOW";
  return "NORMAL";
}

// 从 <cite> 区块抽 file:// 引用（页面没有 front matter，引用在这里）
function citedFiles(content) {
  const out = [];
  const cite = content.match(/<cite>([\s\S]*?)<\/cite>/);
  if (cite) {
    for (const m of cite[1].matchAll(/file:\/\/([^\s)\]]+)/g)) {
      try { out.push(normRef(decodeURIComponent(m[1]))); } catch (e) { out.push(normRef(m[1])); }
    }
  }
  return out;
}

// 页面标题：取第一个 # 标题；没有就用文件名
function pageTitle(content, relPath) {
  const m = content.match(/^#\s+(.+)$/m);
  return m ? m[1].trim() : path.basename(relPath, ".md");
}

// 由产物路径推断所属模块：knowledge/{lang}/<模块目录>/xxx.md → 模块目录名。
// 页面（content/**）与记忆不在模块目录下，返回空串——它们靠 source_files/cite 命中，
// 不靠模块归属。
function moduleNameOf(relPath) {
  const m = String(relPath).match(/^knowledge\/[^/]+\/([^/]+)\//);
  return m ? m[1] : "";
}

// 读一篇产物的正文并组装 Unit
async function makeUnit(absPath, relPath, kind, extra) {
  let content;
  try {
    content = await fs.readFile(absPath, "utf8");
  } catch (e) {
    return null; // 读不到就跳过，不让单篇失败拖垮整次准备
  }
  const tokens = estimateTokens(content);
  return {
    path: relPath,
    kind,
    name: extra.name || path.basename(relPath, ".md"),
    category: extra.category || "",
    tier: extra.tier,
    tokens,
    scope: extra.scope || [],
    sourceFiles: extra.sourceFiles || [],
    isShell: false, // 由调用方统一判定（需要全量源码集合，见 loadUnits）
    moduleName: moduleNameOf(relPath),
    // 正文不随 Unit 返回：kb_prepare 只给路径，正文由 agent 按需读。
    // 这里保留它仅供 loadUnits 内部算 isShell 之外的一次性使用，用完即丢。
  };
}

// 加载全部知识产物为 Unit 列表
export async function loadUnits(targetPath, { language = "zh" } = {}) {
  const wikiRoot = getRepowikiRoot(targetPath);
  const knowledgeDir = getKnowledgeDir(targetPath, language);
  const contentDir = getContentDir(targetPath, language);
  const memoryDir = getMemoryDir(targetPath);

  const units = [];

  // —— 卡片：knowledge/{lang}/**/*.md（排除索引文件）——
  let cardFiles = [];
  try {
    cardFiles = await fg(["**/*.md"], { cwd: knowledgeDir, onlyFiles: true, unique: true });
  } catch (e) { cardFiles = []; }
  for (const rel of cardFiles) {
    if (rel.endsWith("_index.yaml") || path.basename(rel).startsWith("_")) continue;
    const abs = path.join(knowledgeDir, rel);
    let content;
    try { content = await fs.readFile(abs, "utf8"); } catch (e) { continue; }
    const fm = parseCardFrontMatter(content, "knowledge/" + rel);
    const tokens = estimateTokens(content);
    units.push({
      path: "knowledge/" + language + "/" + rel,
      kind: "card",
      name: (fm && fm.name) || path.basename(rel, ".md"),
      category: (fm && fm.category) || "",
      tier: tierOfCategory(fm && fm.category),
      tokens,
      scope: (fm && fm.scope) || [],
      sourceFiles: (fm && fm.source_files) || [],
      isShell: false,
      moduleName: moduleNameOf("knowledge/" + language + "/" + rel),
    });
  }

  // —— 页面：{lang}/content/**/*.md ——
  let pageFiles = [];
  try {
    pageFiles = await fg(["**/*.md"], { cwd: contentDir, onlyFiles: true, unique: true });
  } catch (e) { pageFiles = []; }
  for (const rel of pageFiles) {
    const abs = path.join(contentDir, rel);
    let content;
    try { content = await fs.readFile(abs, "utf8"); } catch (e) { continue; }
    units.push({
      path: language + "/content/" + rel,
      kind: "page",
      name: pageTitle(content, rel),
      category: "",
      tier: "NORMAL", // 页面没有 category，一律 NORMAL
      tokens: estimateTokens(content),
      scope: [],
      sourceFiles: citedFiles(content),
      isShell: false,
      moduleName: "",
    });
  }

  // —— 记忆：memory/PROJECT.md + memory/domains/*.md ——
  // 全局记忆（~/wiki-memory/GLOBAL.md）本轮不纳入：它跨项目共享，
  // 混进单项目供给会污染预算（作用域问题留给后续）。
  let memFiles = [];
  try {
    memFiles = await fg(["PROJECT.md", "domains/*.md"], { cwd: memoryDir, onlyFiles: true, unique: true });
  } catch (e) { memFiles = []; }
  for (const rel of memFiles) {
    const abs = path.join(memoryDir, rel);
    let content;
    try { content = await fs.readFile(abs, "utf8"); } catch (e) { continue; }
    units.push({
      path: "memory/" + rel,
      kind: "memory",
      name: rel === "PROJECT.md" ? "项目记忆" : "项目记忆（" + path.basename(rel, ".md") + "）",
      category: "",
      tier: "HIGH", // 记忆是项目约定，优先级等同横切约定
      tokens: estimateTokens(content),
      scope: [],
      sourceFiles: [], // 记忆的「依据文件」是 - **文件**： 行，不是 source_files
      isShell: false,
      moduleName: "",
    });
  }

  // —— 空壳判定：需要全量源码集合，所以统一在最后做一次 ——
  // 用 isShellProduct（与 kb_cleanup 同一判据），避免两处各写一套导致漂移
  let srcSet = null;
  try { srcSet = new Set(await collectSourceFiles(targetPath)); } catch (e) { srcSet = null; }
  if (srcSet) {
    const exists = (ref) => srcSet.has(ref) || [...srcSet].some((f) => f.endsWith("/" + ref));
    for (const u of units) u.isShell = isShellProduct(u.sourceFiles, exists);
  }

  return { ok: true, units };
}
