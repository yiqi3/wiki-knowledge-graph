// graph.js —— 知识图谱：从源码抽取实体与依赖关系，存于 <repo>/wiki/index/graph/v4/graph.db
// 节点: file / class / interface / function；边: import / extends / implements / uses
import fs from "fs/promises";
import { access } from "node:fs/promises";
import { existsSync, mkdirSync } from "node:fs";
import path from "path";
import fg from "fast-glob";
import { DatabaseSync } from "node:sqlite";

export const GRAPH_DIR = path.join("wiki", "index", "graph", "v4");
export const GRAPH_DB = path.join(GRAPH_DIR, "graph.db");

const IGNORE = [
  "node_modules", ".git", ".svn", "dist", "build", "vendor", ".idea", ".vscode",
  ".opencode", ".mimocode", ".reasonix", ".claude", "wiki", "storage",
  "cache", "uploads", "tmp", "temp", "logs", "coverage", "public/assets",
];

export async function graphDbPath(targetPath) {
  return path.join(targetPath, GRAPH_DB);
}

function openDb(dbPath) {
  mkdirSync(path.dirname(dbPath), { recursive: true });
  const db = new DatabaseSync(dbPath);
  db.exec(`
    CREATE TABLE IF NOT EXISTS nodes(
      id INTEGER PRIMARY KEY,
      kind TEXT NOT NULL,
      name TEXT NOT NULL,
      file TEXT NOT NULL,
      line INTEGER NOT NULL DEFAULT 0
    );
    CREATE TABLE IF NOT EXISTS edges(
      id INTEGER PRIMARY KEY,
      type TEXT NOT NULL,
      src INTEGER NOT NULL,
      dst INTEGER NOT NULL,
      file TEXT NOT NULL
    );
    CREATE UNIQUE INDEX IF NOT EXISTS idx_nodes_uniq ON nodes(kind, name, file);
    CREATE INDEX IF NOT EXISTS idx_nodes_name ON nodes(name);
    CREATE INDEX IF NOT EXISTS idx_edges_src ON edges(src);
    CREATE INDEX IF NOT EXISTS idx_edges_dst ON edges(dst);
    -- 快照表：记录上次建图时各源码文件 rel -> mtime，用于「无变更不重建」判定（见 buildGraph）
    CREATE TABLE IF NOT EXISTS snap(
      rel TEXT PRIMARY KEY,
      mtime REAL NOT NULL
    );
  `);
  return db;
}

const SOURCE_EXT = ["php", "js", "mjs", "cjs", "ts", "jsx", "tsx", "java", "py", "go"];

async function collectFiles(targetPath) {
  const files = await fg(["**/*", "**/.*"], {
    cwd: targetPath,
    onlyFiles: true,
    dot: true,
    unique: true,
    ignore: IGNORE.map((d) => `**/${d}/**`).concat(["**/*.min.*"]),
  });
  const out = [];
  for (const f of files) {
    const ext = path.extname(f).slice(1).toLowerCase();
    if (!SOURCE_EXT.includes(ext)) continue;
    const abs = path.join(targetPath, f);
    try {
      const st = await fs.stat(abs);
      if (st.size > 2 * 1024 * 1024) continue;
      out.push({ rel: f, abs, mtime: st.mtimeMs, ext });
    } catch (e) { /* 忽略 */ }
  }
  return out;
}

// —— 按语言抽取实体与关系 ——

function extractEntities(text, ext) {
  const entities = []; // {kind, name, line}
  const rels = [];     // {type, src, dst, line}  src/dst 为名字（可能带路径）

  if (ext === "php") {
    const classRe = /\b(?:final\s+|abstract\s+)?(class|interface|trait|enum)\s+([A-Za-z_]\w*)/g;
    const funcRe = /\bfunction\s+([A-Za-z_]\w*)\s*\(/g;
    const useRe = /^\s*use\s+([A-Za-z_\\][\w\\]*)\s*(?:as\s+([A-Za-z_]\w*))?\s*;/gm;
    const extRe = /(?:extends|implements)\s+([A-Za-z_]\w*)/g;
    const newRe = /\bnew\s+([A-Za-z_]\w*)\s*\(/g;
    const statRe = /([A-Za-z_]\w*)\s*::/g;
    for (const m of text.matchAll(classRe)) entities.push({ kind: m[1], name: m[2], line: lineOf(text, m.index) });
    for (const m of text.matchAll(funcRe)) entities.push({ kind: "function", name: m[1], line: lineOf(text, m.index) });
    for (const m of text.matchAll(useRe)) rels.push({ type: "import", src: "", dst: shortName(m[2] || m[1]), line: lineOf(text, m.index) });
    // 过程式 PHP 依赖靠 require/include；解析为相对路径 import 边（__DIR__ / dirname(__DIR__) 两种基准）
    const requireRe = /(?:require|include)(?:_once)?\s+((?:__DIR__|dirname\s*\(\s*__DIR__\s*\))\s*\.\s*)?['"]([^'"]+)['"]/g;
    for (const m of text.matchAll(requireRe)) {
      let spec = m[2];
      if (m[1] && m[1].trimStart().startsWith("dirname")) spec = "../" + spec;
      if (spec.startsWith("/")) spec = spec.slice(1);
      if (spec) rels.push({ type: "import", src: "", dst: "./" + spec, line: lineOf(text, m.index) });
    }
    for (const m of text.matchAll(extRe)) {
      const kw = text.slice(Math.max(0, m.index - 12), m.index).match(/(extends|implements)\s*$/);
      rels.push({ type: kw && kw[1] === "implements" ? "implements" : "extends", src: "", dst: m[1], line: lineOf(text, m.index) });
    }
    for (const m of text.matchAll(newRe)) rels.push({ type: "uses", src: "", dst: m[1], line: lineOf(text, m.index) });
    for (const m of text.matchAll(statRe)) {
      const name = m[1];
      if (["self", "static", "parent", "class", "return", "function", "public", "private", "protected", "foreach", "if", "else", "switch", "case", "echo", "print", "new", "use", "array", "isset", "empty", "require", "include"].includes(name)) continue;
      rels.push({ type: "uses", src: "", dst: name, line: lineOf(text, m.index) });
    }
  } else if (["js", "mjs", "cjs", "ts", "jsx", "tsx"].includes(ext)) {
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
  } else if (ext === "go") {
    // Go：类型（struct/interface）+ 函数/方法 + import（含跨包相对路径）
    // 说明：
    //   - type Foo struct / type Foo interface → 节点 kind 分别为 class / interface
    //   - func Name( → function；func (r *T) Name( → 方法，也记为 function（带接收者类型名便于检索）
    //   - import "a/b/c" → 记录包路径；单 import 与 import (...) 块都要覆盖
    const typeRe = /^type\s+([A-Za-z_]\w*)\s+(struct|interface)\b/gm;
    const funcRe = /^func\s+([A-Za-z_]\w*)\s*\(/gm;
    const methodRe = /^func\s*\(\s*\w+\s*\*?\s*([A-Za-z_]\w*)\s*\)\s*([A-Za-z_]\w*)\s*\(/gm;
    const importBlockRe = /^import\s*\(([\s\S]*?)\)/gm;
    const importOneRe = /^import\s+(?:\w+\s+)?["`]([^"`]+)["`]/gm;
    const importLineRe = /^\s*(?:\w+\s+)?["`]([^"`]+)["`]\s*$/gm;
    for (const m of text.matchAll(typeRe)) {
      entities.push({ kind: m[2] === "interface" ? "interface" : "class", name: m[1], line: lineOf(text, m.index) });
    }
    for (const m of text.matchAll(funcRe)) entities.push({ kind: "function", name: m[1], line: lineOf(text, m.index) });
    for (const m of text.matchAll(methodRe)) {
      // 方法记为 function，名字用 "Receiver.Method" 以便区分同名方法
      entities.push({ kind: "function", name: m[1] + "." + m[2], line: lineOf(text, m.index) });
    }
    for (const m of text.matchAll(importBlockRe)) {
      for (const im of m[1].matchAll(importLineRe)) {
        rels.push({ type: "import", src: "", dst: im[1], line: lineOf(text, m.index) });
      }
    }
    for (const m of text.matchAll(importOneRe)) {
      rels.push({ type: "import", src: "", dst: m[1], line: lineOf(text, m.index) });
    }
  } else if (ext === "java") {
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
  } else if (ext === "py") {
    const classRe = /\bclass\s+([A-Za-z_]\w*)/g;
    const defRe = /\bdef\s+([A-Za-z_]\w*)\s*\(/g;
    const importRe = /^\s*(?:import\s+([A-Za-z_][\w.]*)|from\s+([A-Za-z_][\w.]*)\s+import)/gm;
    for (const m of text.matchAll(classRe)) entities.push({ kind: "class", name: m[1], line: lineOf(text, m.index) });
    for (const m of text.matchAll(defRe)) entities.push({ kind: "function", name: m[1], line: lineOf(text, m.index) });
    for (const m of text.matchAll(importRe)) rels.push({ type: "import", src: "", dst: m[1] || m[2], line: lineOf(text, m.index) });
  }
  return { entities, rels };
}

function lineOf(text, index) {
  return text.slice(0, index).split("\n").length;
}

function shortName(fqcn) {
  const parts = fqcn.split(/[\\]/);
  return parts[parts.length - 1];
}


// readGoModule 读 go.mod 里的 module 名（Go 的 import 前缀）
async function readGoModule(targetPath) {
  try {
    const txt = await fs.readFile(path.join(targetPath, "go.mod"), "utf8");
    const m = txt.match(/^module\s+(\S+)/m);
    return m ? m[1] : null;
  } catch {
    return null;
  }
}

// 建图：全量重建（两遍处理：先注册全部节点，再解析关系，避免跨文件引用依赖文件处理顺序）
//
// 性能优化（#13 性能边界）：无变更不重建。
//   判定依据与 vector.js ensureFresh 的 mtime 粗筛一致：比对当前源码文件 rel/mtime 与
//   snap 快照，文件集合与 mtime 完全一致 → 跳过全量重建，直接返回现有统计（避免无变更时
//   白重建 O(全仓)）；任一文件新增/删除/修改（mtime 变化）→ 全量重建并重写快照。
//   取舍说明：本判定走 mtime 粒度（与向量索引同级的概率性风险——内容变但 mtime 未变会
//   漏判；该场景由上游 kb_check_changes 的 hash 复核兜底），不引入复杂增量更新；
//   文件被删除会使集合大小/内容不等，必然触发重建，不会残留脏快照。
export async function buildGraph(targetPath) {
  const dbPath = await graphDbPath(targetPath);
  const db = openDb(dbPath);
  const files = await collectFiles(targetPath);

  // —— 无变更不重建：当前文件 rel/mtime 与快照完全一致则直接返回现有统计 ——
  const stored = db.prepare("SELECT rel, mtime FROM snap").all();
  if (stored.length === files.length) {
    const snapByRel = new Map(stored.map((r) => [r.rel, r.mtime]));
    let changed = false;
    for (const f of files) {
      const old = snapByRel.get(f.rel);
      if (old === undefined || Math.abs(old - f.mtime) >= 1) { changed = true; break; }
    }
    if (!changed) {
      const stats = {
        nodes: db.prepare("SELECT COUNT(*) c FROM nodes").get().c,
        edges: db.prepare("SELECT COUNT(*) c FROM edges").get().c,
        files: stored.length,
      };
      db.close();
      return stats;
    }
  }

  db.exec("DELETE FROM nodes; DELETE FROM edges;");

  const nodeById = new Map();   // key: kind|name  -> nodeId（同名取第一个）
  const fileNodeId = new Map(); // rel -> nodeId
  const edges = new Set();      // "type|src|dst"
  const parsed = [];            // { f, rels } 供第二遍建边

  const getNode = db.prepare("INSERT INTO nodes(kind, name, file, line) VALUES(?,?,?,?)");
  const insertEdge = db.prepare("INSERT INTO edges(type, src, dst, file) VALUES(?,?,?,?)");

  const findNodeId = (kind, name) => {
    const row = db.prepare("SELECT id FROM nodes WHERE kind = ? AND name = ? LIMIT 1").get(kind, name);
    return row ? row.id : null;
  };

  // —— 第一遍：读文件、抽实体、注册 file/实体节点（顺序无关） ——
  for (const f of files) {
    let text;
    try { text = await fs.readFile(f.abs, "utf8"); } catch (e) { continue; }
    const { entities, rels } = extractEntities(text, f.ext);
    parsed.push({ f, rels });

    let fileId = fileNodeId.get(f.rel);
    if (!fileId) {
      fileId = Number(getNode.run("file", f.rel, f.rel, 0).lastInsertRowid);
      fileNodeId.set(f.rel, fileId);
    }
    for (const e of entities) {
      const key = `${e.kind}|${e.name}`;
      if (!nodeById.has(key)) {
        const id = Number(getNode.run(e.kind, e.name, f.rel, e.line).lastInsertRowid);
        nodeById.set(key, id);
      }
    }
  }

  // Go 的 import 是模块路径（如 aiapigo/internal/app），需先建「包路径 → 文件列表」映射。
  // 模块名取自 go.mod 的 module 行；缺 go.mod 时退回「按目录后缀匹配」。
  const goModule = await readGoModule(targetPath);
  const goPkgDirs = new Map(); // "aiapigo/internal/app" -> ["internal/app/upstream.go", ...]
  const goPkgOfFile = new Map(); // "internal/app/upstream.go" -> "aiapigo/internal/app"
  if (goModule) {
    for (const f of files) {
      if (f.ext !== "go") continue;
      const dir = path.posix.dirname(f.rel);
      const pkgPath = dir === "." ? goModule : goModule + "/" + dir;
      if (!goPkgDirs.has(pkgPath)) goPkgDirs.set(pkgPath, []);
      goPkgDirs.get(pkgPath).push(f.rel);
      goPkgOfFile.set(f.rel, pkgPath);
    }
  }

  // —— 第二遍：解析关系（此时所有类/接口节点已注册） ——
  for (const { f, rels } of parsed) {
    const fileId = fileNodeId.get(f.rel);

    for (const r of rels) {
      if (r.type === "import") {
        if (r.dst.startsWith(".")) {
          const resolved = resolveRelative(targetPath, f.rel, r.dst, f.ext);
          if (resolved) {
            let targetId = fileNodeId.get(resolved);
            if (!targetId) {
              targetId = Number(getNode.run("file", resolved, resolved, 0).lastInsertRowid);
              fileNodeId.set(resolved, targetId);
            }
            edges.add(`import|${fileId}|${targetId}`);
          }
        } else if (f.ext === "go" && goPkgDirs.has(r.dst)) {
          // Go 的 import 是「模块路径」而不是相对路径。
          // 关键：Go 的**同包文件之间不写 import**（共享同一命名空间），所以这里只连
          // 跨包依赖；若把当前文件连到自己所在包的每个文件，会产生 O(n²) 的虚假边，
          // 让「被引用最多」的排行被包大小主导而不是真实耦合度。
          if (goPkgOfFile.get(f.rel) === r.dst) continue;
          for (const targetRel of goPkgDirs.get(r.dst)) {
            let targetId = fileNodeId.get(targetRel);
            if (!targetId) {
              targetId = Number(getNode.run("file", targetRel, targetRel, 0).lastInsertRowid);
              fileNodeId.set(targetRel, targetId);
            }
            edges.add(`import|${fileId}|${targetId}`);
          }
        } else {
          // 包/命名空间导入：按名字关联到已抽出的类
          const name = shortName(r.dst);
          const targetId = findNodeId("class", name) || findNodeId("interface", name);
          if (targetId) edges.add(`import|${fileId}|${targetId}`);
        }
      } else if (r.type === "extends" || r.type === "implements" || r.type === "uses") {
        const dstId = findNodeId("class", r.dst) || findNodeId("interface", r.dst);
        if (dstId) edges.add(`${r.type}|${fileId}|${dstId}`);
      }
    }
  }

  db.exec("BEGIN");
  for (const e of edges) {
    const [type, src, dst] = e.split("|");
    insertEdge.run(type, +src, +dst, "");
  }
  db.exec("COMMIT");

  // 重建完成 → 重写快照（先清空再全量插入，使 snap 与当前文件集合严格一致：删除/改名文件不残留）
  db.exec("BEGIN");
  db.exec("DELETE FROM snap");
  const upsertSnap = db.prepare("INSERT OR REPLACE INTO snap(rel, mtime) VALUES(?, ?)");
  for (const f of files) upsertSnap.run(f.rel, f.mtime);
  db.exec("COMMIT");

  const stats = {
    nodes: db.prepare("SELECT COUNT(*) c FROM nodes").get().c,
    edges: db.prepare("SELECT COUNT(*) c FROM edges").get().c,
    files: fileNodeId.size,
  };
  db.close();
  return stats;
}

// 当前文件里最近出现过的类名（用于定位 src 实体）
function lastClass(src, entities) {
  return src || "";
}

function resolveRelative(targetPath, fromFile, spec, ext) {
  const dir = path.dirname(path.join(targetPath, fromFile));
  const candidates = [];
  if (path.extname(spec)) {
    candidates.push(path.resolve(dir, spec));
  } else {
    for (const e of ["js", "mjs", "ts", "jsx", "tsx", "php", "java", "py", "go"]) {
      candidates.push(path.resolve(dir, spec + "." + e));
    }
    candidates.push(path.resolve(dir, spec, "index.js"));
    candidates.push(path.resolve(dir, spec, "index.ts"));
  }
  for (const c of candidates) {
    const rel = path.relative(targetPath, c);
    if (!rel.startsWith("..") && existsSync(c)) return rel.split(path.sep).join("/");
  }
  return null;
}

// 查询：统计 / 指定节点的邻居
export async function queryGraph(targetPath, { node = null, kind = null, depth = 1, limit = 50 } = {}) {
  const dbPath = await graphDbPath(targetPath);
  try {
    await access(dbPath);
  } catch {
    return { ok: false, error: "图谱不存在，请先运行 kb_index" };
  }
  const db = openDb(dbPath);

  if (!node) {
    let nodes = db.prepare("SELECT kind, COUNT(*) c FROM nodes GROUP BY kind ORDER BY c DESC").all();
    let edges = db.prepare("SELECT type, COUNT(*) c FROM edges GROUP BY type ORDER BY c DESC").all();
    let top = db.prepare(
      "SELECT n.kind, n.name, n.file, COUNT(e.id) links FROM nodes n " +
      "LEFT JOIN edges e ON e.src = n.id OR e.dst = n.id " +
      "GROUP BY n.id ORDER BY links DESC LIMIT ?"
    ).all(limit);
    const stats = {
      nodes: nodes.reduce((s, r) => s + r.c, 0),
      edges: edges.reduce((s, r) => s + r.c, 0),
      byKind: Object.fromEntries(nodes.map((r) => [r.kind, r.c])),
      byEdge: Object.fromEntries(edges.map((r) => [r.type, r.c])),
    };
    db.close();
    return { ok: true, stats, top };
  }

  const row = kind
    ? db.prepare("SELECT * FROM nodes WHERE name = ? AND kind = ? LIMIT 1").get(node, kind)
    : db.prepare("SELECT * FROM nodes WHERE name = ? LIMIT 1").get(node);
  if (!row) { db.close(); return { ok: false, error: `未找到节点: ${node}` }; }

  const visited = new Set([row.id]);
  const frontier = [row.id];
  const links = [];
  let d = 0;
  while (frontier.length && d < Math.max(1, depth)) {
    const ids = frontier.splice(0);
    for (const id of ids) {
      const rows = db.prepare(
        "SELECT e.type, e.src, e.dst, n.kind k, n.name, n.file, n.line FROM edges e JOIN nodes n ON n.id = CASE WHEN e.src = ? THEN e.dst ELSE e.src END WHERE e.src = ? OR e.dst = ? LIMIT ?"
      ).all(id, id, id, 200);
      for (const r of rows) {
        links.push({ type: r.type, kind: r.k, name: r.name, file: r.file, line: r.line });
        if (!visited.has(r.src) && !visited.has(r.dst)) {
          visited.add(r.src); visited.add(r.dst); frontier.push(r.src, r.dst);
        }
      }
    }
    d++;
  }
  db.close();
  return { ok: true, node: { kind: row.kind, name: row.name, file: row.file, line: row.line }, links };
}
