// lib/graph/extract/python.mjs —— Python 实体与关系抽取
//
// 抽什么：class、def、import / from ... import。
import { lineOf } from "./shared.mjs";

export function extractPython(text) {
  const entities = [];
  const rels = [];
  const classRe = /\bclass\s+([A-Za-z_]\w*)/g;
  const defRe = /\bdef\s+([A-Za-z_]\w*)\s*\(/g;
  const importRe = /^\s*(?:import\s+([A-Za-z_][\w.]*)|from\s+([A-Za-z_][\w.]*)\s+import)/gm;
  for (const m of text.matchAll(classRe)) entities.push({ kind: "class", name: m[1], line: lineOf(text, m.index) });
  for (const m of text.matchAll(defRe)) entities.push({ kind: "function", name: m[1], line: lineOf(text, m.index) });
  for (const m of text.matchAll(importRe)) rels.push({ type: "import", src: "", dst: m[1] || m[2], line: lineOf(text, m.index) });
  return { entities, rels };
}
