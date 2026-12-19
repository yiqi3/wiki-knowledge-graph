// lib/graph/build.mjs —— 建图：全量重建（两遍处理）
// 必须两遍：先注册全部节点再连关系，否则跨文件引用会取决于文件遍历顺序。
// 「无变更不重建」走 mtime 粒度，内容变了但 mtime 没变会漏判——靠上游变更检测的 hash 复核兜底。
import fs from "fs/promises";
import { graphDbPath, openDb } from "./db.mjs";
import { collectFiles } from "./collect.mjs";
import { extractEntities } from "./extract/index.mjs";
import { buildGoPackages, resolveRelative } from "./resolve.mjs";
import { shortName } from "./extract/shared.mjs";
import { checkVersion, writeMeta, GRAPH_EXTRACTOR_VERSION } from "../index-version.mjs";

const VERSION_KEY = "graph_extractor_version";

// 快照与当前文件集合是否完全一致（一致即可跳过重建）
// 还必须确认库里真有节点：只比对 mtime 会让「建到一半被打断、图已清空」的库永久自愈不了。
function unchanged(db, files) {
  if (files.length > 0 && db.prepare("SELECT COUNT(*) c FROM nodes").get().c === 0) return null;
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
//
// 必须补一条「文件定义该实体」的边：只建节点不连边，函数节点就是孤岛——
// 实测 392 个函数节点全部零连接，邻居展开永远查不到它们，
// 图谱看起来「有 535 个节点」，实际可用的只有文件和类。
async function registerNodes(db, files, sink) {
  const { nodeById, fileNodeId, localFunctions, parsed, getNode, edges } = sink;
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
    const fns = new Map();
    for (const e of entities) {
      // 函数节点按 (kind,name,file) 取：nodeById 只留同名实体的第一个，
      // 直接拿它当调用方会把 A 文件的调用记到 B 文件头上。
      if (e.kind === "function") {
        let fnId = findFunctionId(db, e.name, f.rel);
        if (!fnId) fnId = Number(getNode.run("function", e.name, f.rel, e.line).lastInsertRowid);
        fns.set(e.name, fnId);
        edges.add(`defines|${fileId}|${fnId}|${e.line || 0}`);
        continue;
      }
      const key = `${e.kind}|${e.name}`;
      let id = nodeById.get(key);
      if (!id) {
        id = Number(getNode.run(e.kind, e.name, f.rel, e.line).lastInsertRowid);
        nodeById.set(key, id);
      }
      // 同名实体在多个文件里出现时，nodeById 只保留第一个；这里对每个定义处都连边，
      // 让「哪些文件定义了这个名字」在图谱里可见，而不是只有第一处有连接。
      // 边带行号：检索联动要回答「谁在第几行调用了它」，没有行号就答不了
      edges.add(`defines|${fileId}|${id}|${e.line || 0}`);
    }
    localFunctions.set(f.rel, fns);
  }
}

// 第二遍：解析关系（此时所有类/接口节点已注册）
async function resolveEdges(targetPath, parsed, go, sink) {
  const { fileNodeId, localFunctions, edges, getNode, findNodeId } = sink;
  for (const { f, rels } of parsed) {
    const fileId = fileNodeId.get(f.rel);
    const fns = localFunctions.get(f.rel) || new Map();
    for (const r of rels) {
      if (r.type === "import") {
        if (r.dst.startsWith(".")) {
          const resolved = resolveRelative(targetPath, f.rel, r.dst, f.ext);
          if (resolved) {
            edges.add(`import|${fileId}|${ensureFileNode(resolved, sink)}|${r.line || 0}`);
          }
        } else if (f.ext === "go" && go.pkgDirs.has(r.dst)) {
          // Go 的 import 是「模块路径」而不是相对路径。
          // 关键：Go 的同包文件之间不写 import（共享同一命名空间），所以这里只连跨包依赖；
          // 若把当前文件连到自己所在包的每个文件，会产生 O(n²) 的虚假边，
          // 让「被引用最多」的排行被包大小主导而不是真实耦合度。
          if (go.pkgOfFile.get(f.rel) === r.dst) continue;
          for (const targetRel of go.pkgDirs.get(r.dst)) {
            edges.add(`import|${fileId}|${ensureFileNode(targetRel, sink)}|${r.line || 0}`);
          }
        } else {
          // 包/命名空间导入：按名字关联到已抽出的类
          const name = shortName(r.dst);
          const targetId = findNodeId("class", name) || findNodeId("interface", name);
          if (targetId) edges.add(`import|${fileId}|${targetId}|${r.line || 0}`);
        }
      } else if (r.type === "extends" || r.type === "implements" || r.type === "uses") {
        const dstId = findNodeId("class", r.dst) || findNodeId("interface", r.dst);
        if (dstId) edges.add(`${r.type}|${fileId}|${dstId}|${r.line || 0}`);
      } else if (r.type === "call") {
        // 调用关系连到函数节点上（不是文件）：检索「谁在用登录」要的是函数级的答案。
        // 抽不出定义的裸调用（内置函数、第三方库）解析不到节点，直接丢弃——
        // 造一个假节点会让图谱里混进大量不存在的「函数」。
        // src 优先是「调用点所在的函数」，取不到（顶层语句）才退回文件节点，
        // 否则顶层调用会被整条丢掉。查询时按 src 节点的 kind 就能区分这两种来源。
        const dstId = findNodeId("function", r.dst);
        if (dstId) edges.add(`call|${fns.get(r.srcFN) || fileId}|${dstId}|${r.line || 0}`);
      }
    }
  }
}

// 函数节点按 (name, file) 精确取：唯一索引就是 kind+name+file，用 nodeById 会串台到同名函数
function findFunctionId(db, name, file) {
  const row = db.prepare("SELECT id FROM nodes WHERE kind = 'function' AND name = ? AND file = ? LIMIT 1").get(name, file);
  return row ? row.id : null;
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
  const insertEdge = db.prepare("INSERT INTO edges(type, src, dst, file, line) VALUES(?,?,?,?,?)");
  db.exec("BEGIN");
  for (const e of edges) {
    const [type, src, dst, line] = e.split("|");
    insertEdge.run(type, +src, +dst, "", +line || 0);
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
  // 但抽取规则变了（版本号不一致）就必须重算：旧实体/旧关系是旧规则的产物，
  // 「文件没动」不代表「图还是对的」。这一步现在只要 0.6 秒，可以真重建。
  const ver = checkVersion(db, VERSION_KEY, GRAPH_EXTRACTOR_VERSION);
  const same = ver.needsRefresh ? null : unchanged(db, files);
  if (same !== null) {
    const stats = countStats(db, same);
    db.close();
    return stats;
  }

  db.exec("DELETE FROM nodes; DELETE FROM edges;");

  const sink = {
    nodeById: new Map(),   // kind|name -> nodeId（同名取第一个）
    fileNodeId: new Map(), // rel -> nodeId
    localFunctions: new Map(), // rel -> 该文件的「函数名 → 节点id」，定调用边 src 用
    edges: new Set(),      // "type|src|dst"
    parsed: [],            // { f, rels } 供第二遍建边
    getNode: db.prepare("INSERT INTO nodes(kind, name, file, line) VALUES(?,?,?,?)"),
  };
  sink.findNodeId = (kind, name) => {
    const row = db.prepare("SELECT id FROM nodes WHERE kind = ? AND name = ? LIMIT 1").get(kind, name);
    return row ? row.id : null;
  };

  // 两遍处理必须包在同一个事务里：逐条 INSERT 等于每条单独落盘，
  // 实测 1618 个文件 107 秒 → 0.57 秒。中断时整体回滚，不会留下半张图。
  db.exec("BEGIN");
  try {
    await registerNodes(db, files, sink);
    const go = await buildGoPackages(targetPath, files);
    await resolveEdges(targetPath, sink.parsed, go, sink);
    db.exec("COMMIT");
  } catch (e) {
    try { db.exec("ROLLBACK"); } catch (_) { /* 已回滚或已关闭 */ }
    db.close();
    throw e;
  }
  writeEdgesAndSnap(db, sink.edges, files);
  // 记下这次用的抽取规则版本；规则再变时上面会强制重算
  writeMeta(db, VERSION_KEY, GRAPH_EXTRACTOR_VERSION);

  const stats = countStats(db, sink.fileNodeId.size);
  db.close();
  if (ver.needsRefresh) stats.versionRefreshed = { previous: ver.previous, current: ver.current };
  return stats;
}
