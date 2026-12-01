// lib/graph/extract/go.mjs —— Go 实体与关系抽取
//
// 抽什么：
//   type Foo struct     → class 节点
//   type Foo interface  → interface 节点
//   func Name(          → function 节点
//   func (r *T) Name(   → function 节点，名字记为 "T.Name"（区分同名方法，便于图谱检索）
//   import "a/b/c"      → import 边，dst 为「模块路径」（不是相对路径，靠 go.mod 解析，见 build.mjs）
// import 的单行写法与 import (...) 块都要覆盖。
import { lineOf } from "./shared.mjs";

const TYPE_RE = /^type\s+([A-Za-z_]\w*)\s+(struct|interface)\b/gm;
const FUNC_RE = /^func\s+([A-Za-z_]\w*)\s*\(/gm;
const METHOD_RE = /^func\s*\(\s*\w+\s*\*?\s*([A-Za-z_]\w*)\s*\)\s*([A-Za-z_]\w*)\s*\(/gm;
const IMPORT_BLOCK_RE = /^import\s*\(([\s\S]*?)\)/gm;
const IMPORT_ONE_RE = /^import\s+(?:\w+\s+)?["`]([^"`]+)["`]/gm;
// import 块内的单行（可带别名，也允许只有路径）
const IMPORT_LINE_RE = /^\s*(?:\w+\s+)?["`]([^"`]+)["`]\s*$/gm;

export function extractGo(text) {
  const entities = [];
  const rels = [];
  for (const m of text.matchAll(TYPE_RE)) {
    entities.push({ kind: m[2] === "interface" ? "interface" : "class", name: m[1], line: lineOf(text, m.index) });
  }
  for (const m of text.matchAll(FUNC_RE)) entities.push({ kind: "function", name: m[1], line: lineOf(text, m.index) });
  for (const m of text.matchAll(METHOD_RE)) {
    // 方法记为 function，名字用 "Receiver.Method" 以便区分同名方法
    entities.push({ kind: "function", name: m[1] + "." + m[2], line: lineOf(text, m.index) });
  }
  for (const m of text.matchAll(IMPORT_BLOCK_RE)) {
    for (const im of m[1].matchAll(IMPORT_LINE_RE)) {
      rels.push({ type: "import", src: "", dst: im[1], line: lineOf(text, m.index) });
    }
  }
  for (const m of text.matchAll(IMPORT_ONE_RE)) {
    rels.push({ type: "import", src: "", dst: m[1], line: lineOf(text, m.index) });
  }
  return { entities, rels };
}
