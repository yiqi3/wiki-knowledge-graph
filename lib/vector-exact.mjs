// lib/vector-exact.mjs —— 精确标识符检索（路径 / 文件名 / 符号 / 配置项）
//
// 为什么必须单独一条通道：词袋 TF-IDF 在「精确标识符」场景是失效的。
// 实测（yiqi-panel）：
//   internal/filemgr/path.go → 目标排 36/97，top1 是 internal/api/handlers_files.go
//   LOAD_SERVER_CFG          → total = 0（完全搜不到）
//   rp_session               → 未命中
//
// 根因：tokenize 先 toLowerCase 再按 [a-z0-9_]{2,} 取词，
// 于是 LOAD_SERVER_CFG 变成 load_server_cfg，与源码里的 LoadServerCfg 不相等；
// 而路径 "internal/filemgr/path.go" 被切成 internal/filemgr/path/go 几个词，
// 每个词在大量文件里都出现，区分度被稀释。
//
// 而「搜函数名/路径/配置项」是代码场景最高频的查询——比同义词更该优先补。
// 这条通道的判据是**确定性字符串匹配**，不参与打分竞争，命中即置顶。
import path from "path";

// 把查询切成候选标识符：路径片段、含下划线的符号、带扩展名的文件名
export function extractIdentifiers(query) {
  const q = String(query || "");
  const out = new Set();
  // 1. 完整路径（含 /）
  for (const m of q.match(/[A-Za-z0-9_.-]+(?:\/[A-Za-z0-9_.-]+)+/g) || []) out.add(m);
  // 2. 带扩展名的文件名
  for (const m of q.match(/[A-Za-z0-9_-]+\.[a-z]{1,5}\b/g) || []) out.add(m);
  // 3. 含下划线或全大写的标识符（LOAD_SERVER_CFG / user_id / rp_session）
  for (const m of q.match(/[A-Za-z][A-Za-z0-9]*(?:_[A-Za-z0-9]+)+/g) || []) out.add(m);
  // 4. 驼峰标识符（LoadServerCfg / loadServerCfg）。
  // 首字母必须允许大写——早期只写了 [a-z]+ 开头，导致 PascalCase 一个都抽不出来。
  for (const m of q.match(/\b[A-Za-z][a-z0-9]*(?:[A-Z][a-z0-9]+)+\b/g) || []) out.add(m);
  // 5. 全大写单词（至少 4 字，避免 NO/OK 这类噪声）
  for (const m of q.match(/\b[A-Z][A-Z0-9]{3,}\b/g) || []) out.add(m);
  return [...out].filter((s) => s.length >= 3);
}

// 归一化：去下划线、转小写，用于「LOAD_SERVER_CFG ≈ LoadServerCfg」这类等价判断。
// 这是代码检索里最常见的「大小写/下划线风格不一致」问题。
function squashed(s) {
  return String(s || "").toLowerCase().replace(/[_-]/g, "");
}

// 精确匹配打分：
//   100 = 路径/文件名完全相等（后缀匹配）
//    90 = 符号归一化后完全相等（LOAD_SERVER_CFG ≈ LoadServerCfg）
//    70 = 标识符作为完整词出现在路径里
//     0 = 不命中
export function exactScore(query, hitPath, tokensText) {
  const ids = extractIdentifiers(query);
  if (ids.length === 0) return 0;
  const p = String(hitPath || "");
  const pLower = p.toLowerCase();
  const content = String(tokensText || "").toLowerCase();
  let best = 0;
  for (const id of ids) {
    const idLower = id.toLowerCase();
    // 完整路径或文件名后缀相等
    if (pLower === idLower || pLower.endsWith("/" + idLower) || pLower.endsWith(idLower)) {
      best = Math.max(best, 100);
      continue;
    }
    // 符号归一化相等（下划线/驼峰/大小写差异）
    const sq = squashed(id);
    if (sq.length >= 4 && squashed(p).includes(sq)) { best = Math.max(best, 90); continue; }
    if (sq.length >= 4 && content.includes(sq)) { best = Math.max(best, 90); continue; }
    // 标识符作为完整词出现在路径中
    if (pLower.includes(idLower)) best = Math.max(best, 70);
  }
  return best;
}

// 在候选集里做精确匹配，返回带 exact 分数的条目（按 exact 降序）
export function applyExactBoost(query, hits) {
  if (!Array.isArray(hits) || hits.length === 0) return hits;
  return hits
    .map((h) => {
      const e = exactScore(query, h.path, h._tokensText || "");
      return e > 0 ? { ...h, exact: e, score: e + (h.score || 0) * 0.01 } : h;
    })
    .sort((a, b) => (b.exact || 0) - (a.exact || 0) || (b.score || 0) - (a.score || 0));
}
