// lib/products.mjs —— 知识产物（卡片/页面）与源码之间的引用关系
//
//   buildSourceMap    ：源码 → 产物 的反向映射（变更检测的 affected 用它）
//   mapAffected       ：变更文件列表 → 受影响产物
//   scanProducts      ：产物 → 源码 的正向扫描（kb_cleanup 判空壳用它）
//   collectSourceFiles：源码文件集（不含 wiki/ 等忽略目录）
//
// 产物的引用来源有两种（治理规则同源，勿各写一套）：
//   知识卡片 front matter 的 source_files 字段
//   wiki 页面 <cite> 区块里的 file:// 引用
// 忽略目录统一来自 lib/ignore.mjs；wiki/ 本身不算源码。
import fs from "fs/promises";
import path from "path";
import fg from "fast-glob";
import * as yaml from "js-yaml";
import { ignoreGlobs } from "./ignore.mjs";

// 归一化一个源码引用：去 ./ 前缀、反斜杠转正斜杠
export function normRef(p) {
  return String(p).replace(/^\.\//, "").replace(/\\/g, "/");
}

// 从页面/卡片的 <cite> 区块里抽出 file:// 引用
function citedFiles(content) {
  const out = [];
  const cite = content.match(/<cite>([\s\S]*?)<\/cite>/);
  if (cite) {
    for (const m of cite[1].matchAll(/file:\/\/([^\s)\]]+)/g)) out.push(normRef(decodeURIComponent(m[1])));
  }
  return out;
}

// 从卡片 front matter 里抽出 source_files
function frontMatterSources(content, f) {
  if (!f.startsWith("knowledge/")) return [];
  const fm = content.match(/^---\n([\s\S]*?)\n---/);
  if (!fm) return [];
  let doc;
  try { doc = yaml.load(fm[1]) || {}; } catch (e) { doc = {}; }
  return (doc.source_files || []).map((s) => normRef(s));
}

// 源码 → 产物 的反向映射：Map(源码相对路径 -> Set(产物路径, 相对 wiki/))
export async function buildSourceMap(targetPath) {
  const map = new Map();
  const wikiRoot = path.join(targetPath, "wiki");
  const files = await fg(["knowledge/**/*.md", "zh/content/**/*.md", "en/content/**/*.md"], {
    cwd: wikiRoot, onlyFiles: true, unique: true,
  });
  for (const f of files) {
    let content;
    try { content = await fs.readFile(path.join(wikiRoot, f), "utf8"); } catch (e) { continue; }
    for (const source of [...frontMatterSources(content, f), ...citedFiles(content)]) {
      if (!source) continue;
      if (!map.has(source)) map.set(source, new Set());
      map.get(source).add(f);
    }
  }
  return map;
}

// 变更文件列表 → 受影响产物（source_files 支持纯文件名/相对路径，双向后缀匹配；
// 同一变更文件命中的多个产物合并，按路径排序）
export function mapAffected(files, srcMap) {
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

// 产物 → 源码引用（正向扫描）：用于检测「引用源码已不存在」的空壳卡片/页面
export async function scanProducts(targetPath) {
  const wikiRoot = path.join(targetPath, "wiki");
  const files = await fg(["knowledge/**/*.md", "zh/content/**/*.md", "en/content/**/*.md"], {
    cwd: wikiRoot, onlyFiles: true, unique: true,
  });
  const out = [];
  for (const f of files) {
    let content;
    try { content = await fs.readFile(path.join(wikiRoot, f), "utf8"); } catch (e) { continue; }
    out.push({ product: f, refs: [...new Set([...frontMatterSources(content, f), ...citedFiles(content)])] });
  }
  return out;
}

// 源码文件集（默认不含 wiki/ 等忽略目录），供空壳判定与覆盖率分母
// unignore：需要重新当作源码纳入的目录名（Web UI 的覆盖率分母用它放开 wiki/，
// 见 lib/web/data.mjs；不传则完全按 IGNORE_DIRS 忽略）
export async function collectSourceFiles(targetPath, { unignore = [] } = {}) {
  return fg(["**/*"], {
    cwd: targetPath,
    ignore: ignoreGlobs(["**/.git/**"], unignore),
    onlyFiles: true, dot: true, unique: true,
  });
}
