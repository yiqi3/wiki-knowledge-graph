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
import { collectSourceSet, isCoverageSource, normIndexKey } from "./source-set.mjs";

// 归一化一个源码引用：反斜杠转正斜杠、去 ./ 前缀。
// 直接复用 normIndexKey（索引键同一条口径）：卡片 source_files、页面 cite 引用、
// 变更文件列表都用它，写反斜杠的引用才不会变成「没引用任何源码」的假空壳。
export const normRef = normIndexKey;

// 从页面/卡片的 <cite> 区块里抽出 file:// 引用
function citedFiles(content) {
  const out = [];
  const cite = content.match(/<cite>([\s\S]*?)<\/cite>/);
  if (cite) {
    for (const m of cite[1].matchAll(/file:\/\/([^\s)\]]+)/g)) out.push(normRef(decodeURIComponent(m[1])));
  }
  return out;
}

// 解析卡片 front matter 的完整对象（kind/name/category/scope/source_files…）。
// 与 frontMatterSources 的区别：那个只要 source_files，这个要全部字段——
// kb_prepare 需要 category 定 tier、需要 scope 做模块匹配、需要 name 做展示。
// 非 knowledge/ 前缀或没有 front matter 时返回 null（页面没有 front matter）。
export function parseCardFrontMatter(content, f) {
  if (!f.startsWith("knowledge/")) return null;
  const fm = content.match(/^---\n([\s\S]*?)\n---/);
  if (!fm) return null;
  let doc;
  try { doc = yaml.load(fm[1]) || {}; } catch (e) { doc = {}; }
  return {
    ...doc,
    // 统一归一化引用：调用方拿到的就是可直接比较的路径
    source_files: (doc.source_files || []).map((s) => normRef(s)),
    scope: (doc.scope || []).map((s) => String(s)),
  };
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

// 产物的引用集合：卡片的 front matter source_files + 页面的 <cite> file:// 引用。
// 抽成导出是因为「产物的引用集合」有两处消费者：scanProducts（全库空壳判定）
// 与变更影响分析（只看本次变更命中的产物）。两处各写一份必然漂移，
// 而「什么算引用」直接决定空壳判定与 orphaned 判定。
export function productRefs(content, relPath) {
  return [...new Set([...frontMatterSources(content, relPath), ...citedFiles(content)])];
}

// 源码引用与变更文件的双向后缀匹配：source_files 可能写全路径，也可能只写文件名。
// 抽成导出同样是「两处以上」原则：mapAffected（变更→产物）与影响分析（未覆盖判定）
// 必须用同一套匹配语义，否则会出现「同一文件在 affected 命中、在 uncovered 又算未覆盖」。
export function matchSource(ref, file) {
  const a = normRef(ref);
  const b = normRef(file);
  return a === b || a.endsWith("/" + b) || b.endsWith("/" + a);
}

// 空壳判定：产物的引用全部不存在（无从溯源 = 知识已发霉）。
// 抽成纯函数是为了让 kb_cleanup 与 kb_prepare 用同一套判据——
// 两处各写一份必然漂移，而「什么算空壳」直接决定清理与 stale 标记。
// 无引用的产物不算空壳（页面本来就可能不引用源码）。
export function isShellProduct(refs, existsFn) {
  if (!refs || refs.length === 0) return false;
  return !refs.some(existsFn);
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
    const hit = files.find((f) => matchSource(src, f));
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
    out.push({ product: f, refs: productRefs(content, f) });
  }
  return out;
}

// 源码文件集（默认不含 wiki/ 等忽略目录），供空壳判定与覆盖率分母。
// unignore：需要重新当作源码纳入的目录名（Web UI 的覆盖率分母用它放开 wiki/，
// 见 lib/web/data.mjs；不传则完全按 IGNORE_DIRS 忽略）。
//
// 为什么改成调 collectSourceSet：本函数曾是「覆盖率分母」的唯一来源，
// 却只做了目录名忽略，没有扩展名白名单与敏感路径过滤。
// 实测后果（api.yiqion.cn，2026-12-01）：分母 8805 里 7866 条是 runtime/ 下的
// 运行时垃圾（含 7857 个 Go 编译缓存），覆盖率显示 1.3% 而真实是 12.6%——
// 分母虚高 10 倍，让人误判「知识库基本没建」，kb_prepare 的补卡建议
// 也在推荐编译缓存路径。现在与 snapshot 共用 lib/source-set.mjs 同一口径。
export async function collectSourceFiles(targetPath, { unignore = [] } = {}) {
  return collectSourceSet(targetPath, { unignore });
}

// 覆盖率分母：在源码集基础上再排除测试目录。
// 为什么要单独一个函数而不改 collectSourceFiles：后者还供「空壳判定」用——
// 卡片引用了 test/ 下的文件时，那个文件必须仍被判为「存在」，否则卡片被误判为空壳。
// 只有「该不该建卡」这一件事需要排除测试。
export async function collectCoverageFiles(targetPath, { unignore = [] } = {}) {
  const all = await collectSourceSet(targetPath, { unignore });
  return all.filter(isCoverageSource);
}
