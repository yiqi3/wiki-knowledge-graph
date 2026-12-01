// lib/graph/build.mjs —— 建图：全量重建（两遍处理）
//
// 为什么两遍：先注册全部 file/实体节点，再解析关系，避免跨文件引用受文件处理顺序影响。
// 性能优化（IMPROVEMENTS.md #13 性能边界）：无变更不重建。
//   判定依据与 vector.js ensureFresh 的 mtime 粗筛一致：比对当前源码文件 rel/mtime 与
//   snap 快照，文件集合与 mtime 完全一致 → 跳过全量重建，直接返回现有统计（避免无变更时
//   白重建 O(全仓)）；任一文件新增/删除/修改（mtime 变化）→ 全量重建并重写快照。
//   取舍说明：本判定走 mtime 粒度（与向量索引同级的概率性风险——内容变但 mtime 未变会
//   漏判；该场景由上游 kb_check_changes 的 hash 复核兜底），不引入复杂增量更新；
//   文件被删除会使集合大小/内容不等，必然触发重建，不会残留脏快照。
import fs from "fs/promises";
import { graphDbPath, openDb } from "./db.mjs";
import { collectFiles } from "./collect.mjs";
import { extractEntities } from "./extract/index.mjs";
import { buildGoPackages, resolveRelative } from "./resolve.mjs";
import { shortName } from "./extract/shared.mjs";

// 快照与当前文件集合是否完全一致（一致即可跳过重建）
function unchanged(db, files) {
  const stored = db.prepare("SELECT rel, mtime FROM snap").all();
  if (stored.length !== files.length) return null;
  const snapByRel = new Map(stored.map((r) => [r.rel, r.mtime]));
  for (const f of files) {
    const old = snapByRel.get(f.rel);
    if (old === undefined || Math.abs(old - f.mtime) >= 1) return null;
  }
  return stored.length;
}

// 现有库的统计（无变更分支直接返回它）
function countStats(db, fileCount) {
  return {
    nodes: db.prepare("SELECT COUNT(*) c FROM nodes").get().c,
    edges: db.prepare("SELECT COUNT(*) c FROM edges").get().c,
    files: fileCount,
  };
}

// 第一遍：读文件、抽实体、注册 file 与实体节点（顺序无关）
async function registerNodes(db, files, sink) {
  const { nodeById, fileNodeId, parsed, getNode } = sink;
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
}

// 第二遍：解析关系（此时所有类/接口节点已注册）
async function resolveEdges(targetPath, parsed, go, sink) {
  const { fileNodeId, edges, getNode, findNodeId } = sink;
  for (const { f, rels } of parsed) {
    const fileId = fileNodeId.get(f.rel);
    for (const r of rels) {
      if (r.type === "import") {
        if (r.dst.startsWith(".")) {
          const resolved = resolveRelative(targetPath, f.rel, r.dst, f.ext);
          if (resolved) {
            edges.add(`import|${fileId}|${ensureFileNode(resolved, sink)}`);
          }
        } else if (f.ext === "go" && go.pkgDirs.has(r.dst)) {
          // Go 的 import 是「模块路径」而不是相对路径。
          // 关键：Go 的同包文件之间不写 import（共享同一命名空间），所以这里只连跨包依赖；
          // 若把当前文件连到自己所在包的每个文件，会产生 O(n²) 的虚假边，
          // 让「被引用最多」的排行被包大小主导而不是真实耦合度。
          if (go.pkgOfFile.get(f.rel) === r.dst) continue;
          for (const targetRel of go.pkgDirs.get(r.dst)) {
            edges.add(`import|${fileId}|${ensureFileNode(targetRel, sink)}`);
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
}

// 取（必要时补注册）某个文件节点的 id：被 import 指向但第一遍没进 nodes 的文件（如 index.js 兜底）
function ensureFileNode(rel, sink) {
  let id = sink.fileNodeId.get(rel);
  if (!id) {
    id = Number(sink.getNode.run("file", rel, rel, 0).lastInsertRowid);
    sink.fileNodeId.set(rel, id);
  }
  return id;
}

// 落盘：边集合 → edges 表；重写 snap 快照（先清空再全量插入，使 snap 与当前文件集合严格一致）
function writeEdgesAndSnap(db, edges, files) {
  const insertEdge = db.prepare("INSERT INTO edges(type, src, dst, file) VALUES(?,?,?,?)");
  db.exec("BEGIN");
  for (const e of edges) {
    const [type, src, dst] = e.split("|");
    insertEdge.run(type, +src, +dst, "");
  }
  db.exec("COMMIT");

  db.exec("BEGIN");
  db.exec("DELETE FROM snap");
  const upsertSnap = db.prepare("INSERT OR REPLACE INTO snap(rel, mtime) VALUES(?, ?)");
  for (const f of files) upsertSnap.run(f.rel, f.mtime);
  db.exec("COMMIT");
}

// 建图入口
export async function buildGraph(targetPath) {
  const dbPath = await graphDbPath(targetPath);
  const db = openDb(dbPath);
  const files = await collectFiles(targetPath);

  // —— 无变更不重建 ——
  const same = unchanged(db, files);
  if (same !== null) {
    const stats = countStats(db, same);
    db.close();
    return stats;
  }

  db.exec("DELETE FROM nodes; DELETE FROM edges;");

  const sink = {
    nodeById: new Map(),   // kind|name -> nodeId（同名取第一个）
    fileNodeId: new Map(), // rel -> nodeId
    edges: new Set(),      // "type|src|dst"
    parsed: [],            // { f, rels } 供第二遍建边
    getNode: db.prepare("INSERT INTO nodes(kind, name, file, line) VALUES(?,?,?,?)"),
  };
  sink.findNodeId = (kind, name) => {
    const row = db.prepare("SELECT id FROM nodes WHERE kind = ? AND name = ? LIMIT 1").get(kind, name);
    return row ? row.id : null;
  };

  await registerNodes(db, files, sink);
  const go = await buildGoPackages(targetPath, files);
  await resolveEdges(targetPath, sink.parsed, go, sink);
  writeEdgesAndSnap(db, sink.edges, files);

  const stats = countStats(db, sink.fileNodeId.size);
  db.close();
  return stats;
}
