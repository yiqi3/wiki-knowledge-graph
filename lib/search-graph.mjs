// lib/search-graph.mjs —— 检索结果与图谱联动：把「命中的文件」变成「接口/函数 + 行号 + 谁在调用」
//
// 为什么需要：检索只给文件路径和分数，回答「登录出问题」还得人自己翻文件。
// 而图谱里节点自带行号，调用边也带行号——这些信息本来就有，只是没接到检索结果上。
//
// 只读：检索路径绝不建表、绝不写库（无写权限环境下 kb_search 必须能用）。
import { DatabaseSync } from "node:sqlite";
import { graphDbPath } from "./graph/db.mjs";

// 查询里的英文标识符：直接搜函数名/接口名时，这是最准的入口
function identifiers(query) {
  const out = new Set();
  for (const m of String(query || "").matchAll(/[A-Za-z_$][\w$]{2,}/g)) out.add(m[0]);
  return [...out];
}

function openReadOnly(dbPath) {
  try {
    return new DatabaseSync(dbPath, { readOnly: true });
  } catch (e) {
    return null; // 图谱还没建：联动是增强，不能因此让检索失败
  }
}

// 按名字找实体：精确优先，其次前缀（搜 login 带出 loginUser）
function findByName(db, names, limit) {
  if (!names.length) return [];
  const out = [];
  const exact = db.prepare("SELECT id, kind, name, file, line FROM nodes WHERE name = ? LIMIT ?");
  const prefix = db.prepare("SELECT id, kind, name, file, line FROM nodes WHERE name LIKE ? AND name != ? LIMIT ?");
  for (const n of names) {
    for (const r of exact.all(n, limit)) out.push({ ...r, matched: "exact" });
    for (const r of prefix.all(n + "%", n, limit)) out.push({ ...r, matched: "prefix" });
  }
  return out;
}

// 命中的文件里定义了什么（带行号，按行排序）——这是「指到第几行」的主体
function entitiesOfFiles(db, paths, perFile) {
  const out = {};
  const stmt = db.prepare(
    "SELECT kind, name, line FROM nodes WHERE file = ? AND kind != 'file' ORDER BY line LIMIT ?"
  );
  for (const p of paths) {
    const rows = stmt.all(p, perFile);
    if (rows.length) out[p] = rows;
  }
  return out;
}

// 这些节点的进出边。call 边单独归类：回答「谁在调用它」只需要 call，
// 且必须带上边自己的行号（节点行号是定义处，不是调用处）。
function linksOf(db, ids, limit) {
  if (!ids.length) return { links: [], callers: [], callees: [] };
  const marks = ids.map(() => "?").join(",");
  let rows;
  try {
    rows = db.prepare(
      "SELECT e.type, e.src, e.dst, e.line, " +
      "  s.kind srcKind, s.name srcName, s.file srcFile, s.line srcLine, " +
      "  d.kind dstKind, d.name dstName, d.file dstFile, d.line dstLine " +
      `FROM edges e JOIN nodes s ON s.id = e.src JOIN nodes d ON d.id = e.dst WHERE e.src IN (${marks}) OR e.dst IN (${marks}) LIMIT ?`
    ).all(...ids, ...ids, limit);
  } catch (e) {
    // 老库没有 line 列：退回不带行号的查询，联动降级但仍可用
    rows = db.prepare(
      "SELECT e.type, e.src, e.dst, 0 AS line, " +
      "  s.kind srcKind, s.name srcName, s.file srcFile, s.line srcLine, " +
      "  d.kind dstKind, d.name dstName, d.file dstFile, d.line dstLine " +
      `FROM edges e JOIN nodes s ON s.id = e.src JOIN nodes d ON d.id = e.dst WHERE e.src IN (${marks}) OR e.dst IN (${marks}) LIMIT ?`
    ).all(...ids, ...ids, limit);
  }
  const idSet = new Set(ids);
  const links = [];
  const callers = [];
  const callees = [];
  for (const r of rows) {
    const from = { kind: r.srcKind, name: r.srcName, file: r.srcFile, line: r.srcLine };
    const to = { kind: r.dstKind, name: r.dstName, file: r.dstFile, line: r.dstLine };
    links.push({ type: r.type, from, to, line: r.line });
    if (r.type !== "call") continue;
    // 焦点是被调用方 → 这条边记录的是「谁在哪儿调了它」。
    // fn 是调用点所在的函数；顶层语句调用时 src 是文件节点，这里为 null。
    if (idSet.has(r.dst)) callers.push({ fn: r.srcKind === "function" ? r.srcName : null, file: r.srcFile, line: r.line, target: r.dstName });
    else callees.push({ name: r.dstName, file: r.dstFile, line: r.dstLine });
  }
  return { links, callers, callees };
}

// 主入口：给检索的命中路径，返回可读的代码结构。
// 返回 null 表示图谱不可用或没有任何可联动内容（调用方原样返回检索结果，不降级报错）。
export async function linkSearchHits(targetPath, query, hitPaths, { limit = 40, perFile = 12 } = {}) {
  const dbPath = await graphDbPath(targetPath);
  const db = openReadOnly(dbPath);
  if (!db) return null;
  try {
    const named = findByName(db, identifiers(query), 5);
    const byFile = entitiesOfFiles(db, hitPaths, perFile);
    // 展开范围：名字直接命中的节点 + 命中文件里定义的前若干个实体。
    // 全展开会把结果撑成几百条，反而看不出重点。
    const focusIds = named.map((r) => r.id);
    if (hitPaths.length) {
      const extra = db.prepare(
        "SELECT id FROM nodes WHERE kind != 'file' AND file IN (" +
        hitPaths.map(() => "?").join(",") + ") LIMIT 10"
      ).all(...hitPaths);
      for (const r of extra) if (!focusIds.includes(r.id)) focusIds.push(r.id);
    }
    const { links, callers, callees } = linksOf(db, focusIds, limit);
    if (!named.length && !Object.keys(byFile).length && !links.length) return null;
    // 按被调方分组：把一堆不同函数的调用者混成一个列表，读的人分不清谁是谁
    const callersByTarget = {};
    for (const c of callers) {
      if (!callersByTarget[c.target]) callersByTarget[c.target] = [];
      if (callersByTarget[c.target].length < 10) callersByTarget[c.target].push({ fn: c.fn, file: c.file, line: c.line });
    }
    return {
      named: named.map(({ id, ...r }) => r).slice(0, limit),
      byFile,
      callersByTarget,
      callees: callees.slice(0, 20),
      links: links.slice(0, limit),
    };
  } catch (e) {
    return null; // 结构不匹配等：联动是增强，静默降级
  } finally {
    try { db.close(); } catch (e) { /* 已关闭 */ }
  }
}
