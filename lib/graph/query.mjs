// lib/graph/query.mjs —— 图谱查询：库不存在时的空态、全局统计、节点邻居展开
//
// 两种查询形态分开实现，避免一个函数里塞两套逻辑（便于单独加测）：
//   queryStats —— 不带 node：返回按 kind/type 的分类统计 + 关联度最高的节点
//   queryNode  —— 带 node：以该节点为起点按 depth 展开邻居边
import { access } from "node:fs/promises";
import { graphDbPath, openDb } from "./db.mjs";

// 邻边一次最多取多少条（防止单节点 mega 连接把返回撑爆）
const MAX_LINKS_PER_NODE = 200;

// 库不存在时统一回这个错误（提示先建索引）
const NO_DB = { ok: false, error: "图谱不存在，请先运行 kb_index" };

// 统计视图：节点/边按类型分组 + 关联度 TOP limit
function queryStats(db, limit) {
  const nodes = db.prepare("SELECT kind, COUNT(*) c FROM nodes GROUP BY kind ORDER BY c DESC").all();
  const edges = db.prepare("SELECT type, COUNT(*) c FROM edges GROUP BY type ORDER BY c DESC").all();
  const top = db.prepare(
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
  return { ok: true, stats, top };
}

// 某节点的所有邻边（两端任一是它即算）
// 两个端点都要取：call 边的 src 是「调用方的函数节点」，只取邻端答不出「谁调的」
function neighborsOf(db, id) {
  return db.prepare(
    "SELECT e.type, e.src, e.dst, e.line edgeLine, " +
    "  n.kind k, n.name, n.file, n.line nodeLine, " +
    "  s.kind srcKind, s.name srcName, s.file srcFile " +
    "FROM edges e JOIN nodes n ON n.id = CASE WHEN e.src = ? THEN e.dst ELSE e.src END " +
    "JOIN nodes s ON s.id = e.src WHERE e.src = ? OR e.dst = ? LIMIT ?"
  ).all(id, id, id, MAX_LINKS_PER_NODE);
}

// BFS 展开 depth 层；visited 起点已含自身，避免把自身当邻居回填
function expand(db, row, depth) {
  const visited = new Set([row.id]);
  let frontier = [row.id];
  const links = [];
  let d = 0;
  while (frontier.length && d < Math.max(1, depth)) {
    const ids = frontier.splice(0);
    const next = [];
    for (const id of ids) {
      for (const r of neighborsOf(db, id)) {
        // line 是边自身的行号（call 的调用处、defines 的定义处），defLine 是邻端节点的定义行；
        // dir 说明这条边从这个节点出发（out）还是指向它（in）——「谁调用了它」只看 in
        const link = { type: r.type, dir: r.src === id ? "out" : "in", kind: r.k, name: r.name, file: r.file, line: r.edgeLine, defLine: r.nodeLine };
        // call 边答「哪个函数调的」：src 是函数节点时给函数名，顶层调用时 src 是文件节点
        if (r.type === "call") link.caller = { kind: r.srcKind, name: r.srcName, file: r.srcFile };
        links.push(link);
        if (!visited.has(r.src) && !visited.has(r.dst)) {
          visited.add(r.src); visited.add(r.dst);
          next.push(r.src, r.dst);
        }
      }
    }
    frontier = next;
    d++;
  }
  return links;
}

// 查节点：kind 给了就精确匹配 kind+name，否则按 name 取第一个
function findNode(db, node, kind) {
  return kind
    ? db.prepare("SELECT * FROM nodes WHERE name = ? AND kind = ? LIMIT 1").get(node, kind)
    : db.prepare("SELECT * FROM nodes WHERE name = ? LIMIT 1").get(node);
}

// 查询入口（与 graph.js 门面导出的 queryGraph 同一签名）
export async function queryGraph(targetPath, { node = null, kind = null, depth = 1, limit = 50 } = {}) {
  const dbPath = await graphDbPath(targetPath);
  try {
    await access(dbPath);
  } catch {
    return NO_DB;
  }
  const db = openDb(dbPath);

  if (!node) {
    const out = queryStats(db, limit);
    db.close();
    return out;
  }

  const row = findNode(db, node, kind);
  if (!row) { db.close(); return { ok: false, error: `未找到节点: ${node}` }; }

  const links = expand(db, row, depth);
  db.close();
  return { ok: true, node: { kind: row.kind, name: row.name, file: row.file, line: row.line }, links };
}
