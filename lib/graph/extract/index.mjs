// lib/graph/extract/index.mjs —— 按扩展名分派到各语言抽取器
// 新增语言的两步清单（SOURCE_EXT + 本文件 TABLE）：见知识卡片「多语言图谱抽取器」
// 未登记的语言返回空结果、不报错——理由同卡片。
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
