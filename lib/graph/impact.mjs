// lib/graph/impact.mjs —— 影响集 / 依赖集：沿 call 边多跳展开，一次给出完整集合
//
// 为什么不复用 depth：depth 只答「邻居是谁」，问「改这个函数会影响哪些调用方」
// 要人一层层手动叠 depth 再自己拼。这里一次 BFS 到底，每个节点带跳数与路径。
// 方向：impact 反向取调用方（谁受我影响），deps 正向取被调方（我依赖谁）。

// 最大跳数上限与单次返回节点上限（防止误查询把整个仓库倒出来）
export const MAX_HOPS = 10;
export const MAX_NODES = 200;

// 一跳：impact 取 dst 是当前的 call 边（另一端是调用方），deps 反过来
const CALLERS = "SELECT e.line callLine, n.id, n.kind, n.name, n.file, n.line " +
  "FROM edges e JOIN nodes n ON n.id = e.src WHERE e.type = 'call' AND e.dst = ? " +
  "ORDER BY n.file, n.line";
const CALLEES = "SELECT e.line callLine, n.id, n.kind, n.name, n.file, n.line " +
  "FROM edges e JOIN nodes n ON n.id = e.dst WHERE e.type = 'call' AND e.src = ? " +
  "ORDER BY n.file, n.line";

// 路径用一行文本表示，别让调用方自己去拼：「login (src/auth.js:4) ← checkPassword」
// line 是节点定义行；箭头上的行号是调用处（这个连线发生在第几行）
function refText(row) {
  return `${row.name} (${row.file}:${row.line})`;
}

// 跳数必须夹在 1..MAX_HOPS：调用方传 0 或 999 都按边界处理，不报错也不失控
export function clampHops(maxHops) {
  const n = Number(maxHops);
  if (!Number.isFinite(n) || n < 1) return 5;
  return Math.min(Math.floor(n), MAX_HOPS);
}

// 路径文本：从起点逐跳到当前节点，每跳标出调用发生的行号
function pathText(chain) {
  return chain.map((c, i) => (i === 0 ? refText(c) : `${refText(c)} @call:${c.callLine}`)).join(" ← ");
}

// BFS 展开：visited 兼作环保护（A→B→A 不会来回打转），首次到达即最短跳数
export function collectImpact(db, root, { direction = "impact", maxHops = 5 } = {}) {
  const hops = clampHops(maxHops);
  const stmt = db.prepare(direction === "impact" ? CALLERS : CALLEES);
  const visited = new Set([root.id]);
  let frontier = [{ id: root.id, hop: 0, chain: [root] }];
  const nodes = [];
  let truncated = false;
  while (frontier.length && !truncated) {
    const next = [];
    for (const cur of frontier) {
      if (cur.hop >= hops) continue;
      for (const r of stmt.all(cur.id)) {
        // 同一函数可能被多处调用，但集合里只留一次（首次到达即最短路径）
        if (visited.has(r.id)) continue;
        visited.add(r.id);
        if (nodes.length >= MAX_NODES) { truncated = true; break; }
        const chain = cur.chain.concat([r]);
        nodes.push({ hop: cur.hop + 1, kind: r.kind, name: r.name, file: r.file, line: r.line, path: pathText(chain) });
        next.push({ id: r.id, hop: cur.hop + 1, chain });
      }
      if (truncated) break;
    }
    frontier = next;
  }
  return { mode: direction, maxHops: hops, count: nodes.length, truncated, nodes };
}
