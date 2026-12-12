// lib/graph/extract/js.mjs —— JavaScript / TypeScript（含 jsx/tsx/mjs/cjs）抽取
//
// 抽什么：class、function、const/let/var = (...) => 箭头函数；
//         import（含动态 import()）/ require、extends、implements、new。
import { lineOf } from "./shared.mjs";

// 「谁调用了谁」——检索「登录出问题」时最需要的一条关系，缺了它图谱只能说「这文件里有登录」，
// 说不出「登录被哪些地方调用」。
// 只取裸标识符调用（foo()），跳过 obj.foo()：方法名在别的类里可能同名，
// 硬连会造出大量假边，反而让真正的调用关系被淹没。
// 抽取时不知道全库有哪些函数，所以这里只记名字，由建图第二遍按已注册节点解析。
const CALL_SKIP = new Set([
  "if", "for", "while", "switch", "catch", "return", "typeof", "function", "await",
  "new", "delete", "void", "in", "of", "do", "else", "try", "throw", "yield",
]);
const MAX_CALLS_PER_FILE = 400;

function extractCalls(text) {
  const out = [];
  const re = /(^|[^.\w$])([A-Za-z_$][\w$]{1,})\s*\(/g;
  for (const m of text.matchAll(re)) {
    if (out.length >= MAX_CALLS_PER_FILE) break;
    const name = m[2];
    if (CALL_SKIP.has(name)) continue;
    // 声明处（function foo( / export function foo(）不是调用
    const before = text.slice(Math.max(0, m.index - 20), m.index + m[1].length);
    if (/function\s+$/.test(before)) continue;
    out.push({ type: "call", src: "", dst: name, line: lineOf(text, m.index) });
  }
  return out;
}

export function extractJs(text) {
  const entities = [];
  const rels = [];
  const classRe = /\b(?:export\s+)?(?:abstract\s+)?class\s+([A-Za-z_$]\w*)/g;
  const funcRe = /\b(?:export\s+)?(?:async\s+)?function\s+([A-Za-z_$]\w*)\s*\(/g;
  const arrowRe = /\b(?:export\s+)?(?:const|let|var)\s+([A-Za-z_$]\w*)\s*=\s*(?:async\s*)?\([^)]*\)\s*=>/g;
  const importRe = /(?:import\s+(?:[^'"]*\s+from\s*)?['"]([^'"]+)['"])|(?:import\s*\(\s*['"]([^'"]+)['"]\s*\))/g;
  const requireRe = /\brequire\s*\(\s*['"]([^'"]+)['"]\s*\)/g;
  const extRe = /(?:extends)\s+([A-Za-z_$]\w*)/g;
  const implRe = /\bimplements\s+([A-Za-z_$][\w\s,$]*)/g;
  const newRe = /\bnew\s+([A-Za-z_$]\w*)\s*\(/g;
  for (const m of text.matchAll(classRe)) entities.push({ kind: "class", name: m[1], line: lineOf(text, m.index) });
  for (const m of text.matchAll(funcRe)) entities.push({ kind: "function", name: m[1], line: lineOf(text, m.index) });
  for (const m of text.matchAll(arrowRe)) entities.push({ kind: "function", name: m[1], line: lineOf(text, m.index) });
  for (const m of text.matchAll(importRe)) {
    const spec = m[1] || m[2];
    if (spec) rels.push({ type: "import", src: "", dst: spec, line: lineOf(text, m.index) });
  }
  for (const m of text.matchAll(requireRe)) rels.push({ type: "import", src: "", dst: m[1], line: lineOf(text, m.index) });
  for (const m of text.matchAll(extRe)) rels.push({ type: "extends", src: "", dst: m[1], line: lineOf(text, m.index) });
  for (const m of text.matchAll(implRe)) {
    for (const n of m[1].split(",")) rels.push({ type: "implements", src: "", dst: n.trim().split(/\s+/)[0], line: lineOf(text, m.index) });
  }
  for (const m of text.matchAll(newRe)) rels.push({ type: "uses", src: "", dst: m[1], line: lineOf(text, m.index) });
  for (const c of extractCalls(text)) rels.push(c);
  return { entities, rels };
}
