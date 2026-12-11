// lib/list-cap.mjs —— 长清单的返回体截断（只截展示，不截事实）
//
// 为什么需要：kb_check_changes 与漂移检测都会把「变更了哪些文件」原样塞进返回体。
// 实测 api.yiqion.cn（1566 个源码文件、积压 1143 处变更）：返回体 45.8KB，
// 其中 38.9KB 是文件名清单，真正有用的「哪些知识产物受影响」只有 2.4KB。
// 清单越长的项目越慢、越贵，而 agent 实际上一次只看前几十条就够动手了。
//
// 边界：**总数与截断事实必须如实给出**，不允许让调用方把「只给了 50 条」
// 误读成「一共只有 50 条变更」。这是本文件存在的唯一理由，
// 也是它与「静默丢数据」的分界线。
const DEFAULT_LIMIT = 50;

// 截断一个数组，返回 [保留部分, 被截掉的数量]
export function capList(arr, limit = DEFAULT_LIMIT) {
  const list = Array.isArray(arr) ? arr : [];
  const n = Math.max(0, limit);
  if (list.length <= n) return [list, 0];
  return [list.slice(0, n), list.length - n];
}

// 把 { changed, added, removed } 三个清单一起截断。
// 返回的字段名保持原样（旧调用方读 .changed 仍是数组，不会崩），
// 额外给出 `<name>Total` 与 `truncated`，让调用方知道「还有多少没看到」。
export function capChangeLists(changes, limit = DEFAULT_LIMIT) {
  const src = changes || {};
  const out = {};
  const cut = {};
  let truncated = false;
  for (const key of ["changed", "added", "removed"]) {
    const [kept, dropped] = capList(src[key], limit);
    out[key] = kept;
    out[key + "Total"] = (src[key] || []).length;
    if (dropped > 0) { cut[key] = dropped; truncated = true; }
  }
  if (truncated) {
    out.truncated = cut;
    out.truncatedNote = "清单已截断为前 " + limit + " 条（总数见 *Total）。"
      + "要看完整清单：调 kb_check_changes 并传 scope 缩小范围，或读快照文件。";
  }
  return out;
}

// 受影响产物（变更源码 → 知识产物）同样会随变更规模线性膨胀，用同一个上限。
// 入参结构是 { changed: {源码: [产物]}, added: {...}, removed: {...} }：
// 两个维度都要截——每个分类的源码条目数，以及每个源码被多少产物引用。
// 截断信息放在**顶层**（truncated/truncatedNote），不能放进分类对象内部：
// 分类对象是按源码路径做键的映射，塞进一个 "truncated" 键会被误读成一个叫 truncated 的源码文件。
export function capAffected(affected, limit = DEFAULT_LIMIT) {
  const src = affected && typeof affected === "object" ? affected : {};
  const out = {};
  const cut = {};
  let truncated = false;
  for (const [bucket, map] of Object.entries(src)) {
    if (!map || typeof map !== "object") { out[bucket] = map; continue; }
    const [keptEntries, droppedEntries] = capList(Object.entries(map), limit);
    const kept = {};
    let droppedInValues = 0;
    for (const [source, products] of keptEntries) {
      if (!Array.isArray(products)) { kept[source] = products; continue; }
      const [arr, dropped] = capList(products, limit);
      kept[source] = arr;
      droppedInValues += dropped;
    }
    out[bucket] = kept;
    if (droppedEntries > 0 || droppedInValues > 0) {
      cut[bucket] = { entries: droppedEntries, products: droppedInValues };
      truncated = true;
    }
  }
  if (truncated) {
    out.truncated = cut;
    out.truncatedNote = "受影响产物已截断：每个分类最多列 " + limit + " 个源码条目、每条最多 "
      + limit + " 个产物。未列出的条目仍受同一批变更影响，"
      + "可用 scope 缩小范围后重查。";
  }
  return out;
}

export { DEFAULT_LIMIT };
