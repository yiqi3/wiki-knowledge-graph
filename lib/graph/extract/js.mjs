// lib/graph/extract/js.mjs —— JavaScript / TypeScript（含 jsx/tsx/mjs/cjs）抽取
//
// 抽什么：class、function、const/let/var = (...) => 箭头函数；
//         import（含动态 import()）/ require、extends、implements、new。
import { lineOf } from "./shared.mjs";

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
  return { entities, rels };
}
