// lib/graph/extract/index.mjs —— 按扩展名分派到各语言抽取器
//
// 新增语言只需两步：① 在 lib/graph/collect.mjs 的 SOURCE_EXT 加扩展名；
//                   ② 在下面的 TABLE 里挂上对应抽取器函数。
// 未登记的语言返回空结果（不报错：仓库里混着非支持语言的源码属正常情况）。
import { extractPhp } from "./php.mjs";
import { extractJs } from "./js.mjs";
import { extractGo } from "./go.mjs";
import { extractJava } from "./java.mjs";
import { extractPython } from "./python.mjs";

const TABLE = {
  php: extractPhp,
  js: extractJs, mjs: extractJs, cjs: extractJs, ts: extractJs, jsx: extractJs, tsx: extractJs,
  go: extractGo,
  java: extractJava,
  py: extractPython,
};

// 返回 { entities: [{kind,name,line}], rels: [{type,src,dst,line}] }
export function extractEntities(text, ext) {
  const fn = TABLE[ext];
  if (!fn) return { entities: [], rels: [] };
  return fn(text);
}
