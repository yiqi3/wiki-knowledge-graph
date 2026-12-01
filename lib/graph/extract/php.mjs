// lib/graph/extract/php.mjs —— PHP 实体与关系抽取
//
// 抽什么：class/interface/trait/enum、function；use 导入、require/include 相对路径、
//         extends/implements、new（实例化）、Foo::（静态调用）。
// 注意：require/include 的路径按 __DIR__ / dirname(__DIR__) 换算成相对 import 边，
//       这是过程式 PHP 唯一的依赖线索，不能省。
import { lineOf, shortName } from "./shared.mjs";

// require/include 语句（含 __DIR__ / dirname(__DIR__) 两种基准）
const REQUIRE_RE = /(?:require|include)(?:_once)?\s+((?:__DIR__|dirname\s*\(\s*__DIR__\s*\))\s*\.\s*)?['"]([^'"]+)['"]/g;

// Foo:: 里不是类名的关键字（避免把 foreach:: 之类误判成依赖）
const PHP_KEYWORDS = [
  "self", "static", "parent", "class", "return", "function", "public", "private", "protected",
  "foreach", "if", "else", "switch", "case", "echo", "print", "new", "use", "array",
  "isset", "empty", "require", "include",
];

// 把 require 的 match 换算成相对 import 说明符：dirname(__DIR__) 前缀记为 ../，绝对路径去掉前导 /
// 返回 null 表示这条语句没有可解析的路径（与原实现一致：不产生边）
function requireSpec(m) {
  let spec = m[2];
  if (m[1] && m[1].trimStart().startsWith("dirname")) spec = "../" + spec;
  if (spec.startsWith("/")) spec = spec.slice(1);
  return spec ? "./" + spec : null;
}

export function extractPhp(text) {
  const entities = []; // {kind, name, line}
  const rels = [];     // {type, src, dst, line}
  const classRe = /\b(?:final\s+|abstract\s+)?(class|interface|trait|enum)\s+([A-Za-z_]\w*)/g;
  const funcRe = /\bfunction\s+([A-Za-z_]\w*)\s*\(/g;
  const useRe = /^\s*use\s+([A-Za-z_\\][\w\\]*)\s*(?:as\s+([A-Za-z_]\w*))?\s*;/gm;
  const extRe = /(?:extends|implements)\s+([A-Za-z_]\w*)/g;
  const newRe = /\bnew\s+([A-Za-z_]\w*)\s*\(/g;
  const statRe = /([A-Za-z_]\w*)\s*::/g;
  for (const m of text.matchAll(classRe)) entities.push({ kind: m[1], name: m[2], line: lineOf(text, m.index) });
  for (const m of text.matchAll(funcRe)) entities.push({ kind: "function", name: m[1], line: lineOf(text, m.index) });
  for (const m of text.matchAll(useRe)) rels.push({ type: "import", src: "", dst: shortName(m[2] || m[1]), line: lineOf(text, m.index) });
  for (const m of text.matchAll(REQUIRE_RE)) {
    const spec = requireSpec(m);
    if (spec) rels.push({ type: "import", src: "", dst: spec, line: lineOf(text, m.index) });
  }
  for (const m of text.matchAll(extRe)) {
    const kw = text.slice(Math.max(0, m.index - 12), m.index).match(/(extends|implements)\s*$/);
    rels.push({ type: kw && kw[1] === "implements" ? "implements" : "extends", src: "", dst: m[1], line: lineOf(text, m.index) });
  }
  for (const m of text.matchAll(newRe)) rels.push({ type: "uses", src: "", dst: m[1], line: lineOf(text, m.index) });
  for (const m of text.matchAll(statRe)) {
    const name = m[1];
    if (PHP_KEYWORDS.includes(name)) continue;
    rels.push({ type: "uses", src: "", dst: name, line: lineOf(text, m.index) });
  }
  return { entities, rels };
}
