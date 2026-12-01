// lib/graph/extract/java.mjs —— Java 实体与关系抽取
//
// 抽什么：class/interface/enum、import 全限定名、extends、implements、new。
import { lineOf } from "./shared.mjs";

export function extractJava(text) {
  const entities = [];
  const rels = [];
  const classRe = /\b(?:public|private|protected|final|abstract|static)?\s*(class|interface|enum)\s+([A-Za-z_]\w*)/g;
  const importRe = /^\s*import\s+([A-Za-z_][\w.]*);/gm;
  const extRe = /\bextends\s+([A-Za-z_]\w*)/g;
  const implRe = /\bimplements\s+([A-Za-z_][\w,\s]*)/g;
  const newRe = /\bnew\s+([A-Za-z_]\w*)\s*\(/g;
  for (const m of text.matchAll(classRe)) entities.push({ kind: m[1], name: m[2], line: lineOf(text, m.index) });
  for (const m of text.matchAll(importRe)) rels.push({ type: "import", src: "", dst: m[1], line: lineOf(text, m.index) });
  for (const m of text.matchAll(extRe)) rels.push({ type: "extends", src: "", dst: m[1], line: lineOf(text, m.index) });
  for (const m of text.matchAll(implRe)) {
    for (const n of m[1].split(",")) rels.push({ type: "implements", src: "", dst: n.trim().split(/\s+/)[0], line: lineOf(text, m.index) });
  }
  for (const m of text.matchAll(newRe)) rels.push({ type: "uses", src: "", dst: m[1], line: lineOf(text, m.index) });
  return { entities, rels };
}
