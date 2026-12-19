// lib/graph/extract/js.mjs —— JavaScript / TypeScript（含 jsx/tsx/mjs/cjs）抽取
//
// 抽什么：class、function、const/let/var = (...) => 箭头函数；
//         import（含动态 import()）/ require、extends、implements、new、调用（call，带所在函数）。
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

const CLASS_RE = /\b(?:export\s+)?(?:abstract\s+)?class\s+([A-Za-z_$]\w*)/g;
const FUNC_RE = /\b(?:export\s+)?(?:async\s+)?function\s+([A-Za-z_$]\w*)\s*\(/g;
const ARROW_RE = /\b(?:export\s+)?(?:const|let|var)\s+([A-Za-z_$]\w*)\s*=\s*(?:async\s*)?\([^)]*\)\s*=>/g;

// 从参数表的左括号跳过参数，返回函数体搜索起点——否则 `function f({a})` 的参数花括号会被当成函数体
function afterParams(text, openParen) {
  let depth = 0;
  for (let i = openParen; i < text.length; i++) {
    if (text[i] === "(") depth++;
    else if (text[i] === ")") {
      depth--;
      if (depth === 0) return i + 1;
    }
  }
  return openParen + 1;
}

// 函数体范围：只按花括号配平近似，字符串/注释里的花括号会算偏——不上 AST 的已知代价。
// 箭头函数的表达式体（`const f = () => g();`）没有花括号，取到行尾为止。
function bodyRange(text, from, isArrow) {
  const brace = text.indexOf("{", from);
  const lineEnd = text.indexOf("\n", from);
  if (isArrow && (brace < 0 || (lineEnd >= 0 && lineEnd < brace))) {
    return { start: from, end: lineEnd < 0 ? text.length : lineEnd };
  }
  if (brace < 0) return null;
  let depth = 0;
  for (let i = brace; i < text.length; i++) {
    if (text[i] === "{") depth++;
    else if (text[i] === "}" && --depth === 0) return { start: brace, end: i };
  }
  return null;
}

// 每个函数定义 -> 函数体起止偏移（defs 的 end 是声明末尾：函数名后的左括号 / 箭头 => 之后）
function functionRanges(text, defs) {
  const out = [];
  for (const d of defs) {
    const from = d.arrow ? d.end : afterParams(text, d.end - 1);
    const r = bodyRange(text, from, d.arrow);
    if (r) out.push({ name: d.name, start: r.start, end: r.end });
  }
  return out;
}

// 包含该偏移的最内层函数名；落在所有函数体之外（顶层语句）返回空串
function callerAt(ranges, at) {
  let best = "";
  let bestStart = -1;
  for (const r of ranges) {
    if (at >= r.start && at <= r.end && r.start > bestStart) {
      best = r.name;
      bestStart = r.start;
    }
  }
  return best;
}

// 调用点记录 srcFN：建图时用它把调用方的函数节点当 src，答得出「哪个函数调的」而不是「哪个文件」
function extractCalls(text, ranges) {
  const out = [];
  const re = /(^|[^.\w$])([A-Za-z_$][\w$]{1,})\s*\(/g;
  for (const m of text.matchAll(re)) {
    if (out.length >= MAX_CALLS_PER_FILE) break;
    const name = m[2];
    if (CALL_SKIP.has(name)) continue;
    // 声明处（function foo( / export function foo(）不是调用
    const before = text.slice(Math.max(0, m.index - 20), m.index + m[1].length);
    if (/function\s+$/.test(before)) continue;
    const at = m.index + m[1].length;
    out.push({ type: "call", srcFN: callerAt(ranges, at), dst: name, line: lineOf(text, at) });
  }
  return out;
}

export function extractJs(text) {
  const entities = [];
  const rels = [];
  const defs = [];
  const importRe = /(?:import\s+(?:[^'"]*\s+from\s*)?['"]([^'"]+)['"])|(?:import\s*\(\s*['"]([^'"]+)['"]\s*\))/g;
  const requireRe = /\brequire\s*\(\s*['"]([^'"]+)['"]\s*\)/g;
  const extRe = /(?:extends)\s+([A-Za-z_$]\w*)/g;
  const implRe = /\bimplements\s+([A-Za-z_$][\w\s,$]*)/g;
  const newRe = /\bnew\s+([A-Za-z_$]\w*)\s*\(/g;
  for (const m of text.matchAll(CLASS_RE)) entities.push({ kind: "class", name: m[1], line: lineOf(text, m.index) });
  for (const m of text.matchAll(FUNC_RE)) {
    entities.push({ kind: "function", name: m[1], line: lineOf(text, m.index) });
    defs.push({ name: m[1], end: m.index + m[0].length, arrow: false });
  }
  for (const m of text.matchAll(ARROW_RE)) {
    entities.push({ kind: "function", name: m[1], line: lineOf(text, m.index) });
    defs.push({ name: m[1], end: m.index + m[0].length, arrow: true });
  }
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
  for (const c of extractCalls(text, functionRanges(text, defs))) rels.push(c);
  return { entities, rels };
}
