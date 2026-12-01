// lib/move-detect.mjs —— 文件移动识别（零新增数据结构：快照里已有内容 hash）
//
// 为什么不用 git：hash 配对是纯快照内计算，零依赖、零子进程，对非 git 目录同样有效；
// 而 git --name-status 只看已提交历史——agent 改完还没 commit 时根本看不见
// （docs/AUDIT-AUTOUPDATE.md §3.1 的取舍结论）。
//
// 配对的边界（同节原文，宁可把一次移动报成 added+removed，也不臆造配对）：
//   hash 为 null（迁移期未算 / 空文件被跳过）→ 不配对，退回 added/removed
//   多对多（同内容文件被同时移动）→ 按路径相似度（最长公共后缀）优先配对；
//   相似度为 0 且两侧存在多个候选 = 无法确定归属 → 不配对
// 只有 1:1 且 hash 相同才无条件配对：此时内容相同 + 一删一增，就是移动。

// 路径相似度 = 公共路径段后缀长度（lib/a/b.mjs 与 lib/c/b.mjs → 1 段 b.mjs）
export function suffixScore(from, to) {
  const a = String(from).split("/").reverse();
  const b = String(to).split("/").reverse();
  let n = 0;
  while (n < a.length && n < b.length && a[n] === b[n]) n++;
  return n;
}

// 按 hash 分组：hash -> { froms: [...], tos: [...] }
function groupByHash(removed, added, oldSnap, newSnap) {
  const groups = new Map();
  const put = (list, snap, key) => {
    for (const f of list) {
      const h = snap?.[f]?.hash;
      if (!h) continue;
      if (!groups.has(h)) groups.set(h, { froms: [], tos: [] });
      groups.get(h)[key].push(f);
    }
  };
  put(removed, oldSnap, "froms");
  put(added, newSnap, "tos");
  return groups;
}

// 主入口：返回 { moved: [{from, to}], removed, added }，后两者已剔除配对成功的文件
export function detectMoves(removed, added, oldSnap, newSnap) {
  const groups = groupByHash(removed, added, oldSnap, newSnap);
  const moved = [];
  const pairedFrom = new Set();
  const pairedTo = new Set();

  for (const g of groups.values()) {
    if (g.froms.length === 0 || g.tos.length === 0) continue;
    const ambiguous = g.froms.length > 1 || g.tos.length > 1;
    const pairs = [];
    for (const from of g.froms) {
      for (const to of g.tos) pairs.push({ from, to, score: suffixScore(from, to) });
    }
    // 相似度高者优先；同分时按字典序，保证同一输入同一输出（evidence 可复现）
    pairs.sort((x, y) => y.score - x.score || (x.from + x.to < y.from + y.to ? -1 : 1));
    for (const p of pairs) {
      if (pairedFrom.has(p.from) || pairedTo.has(p.to)) continue;
      if (ambiguous && p.score === 0) continue;
      pairedFrom.add(p.from);
      pairedTo.add(p.to);
      moved.push({ from: p.from, to: p.to });
    }
  }

  moved.sort((a, b) => (a.from < b.from ? -1 : a.from > b.from ? 1 : 0));
  return {
    moved,
    removed: removed.filter((f) => !pairedFrom.has(f)),
    added: added.filter((f) => !pairedTo.has(f)),
  };
}
