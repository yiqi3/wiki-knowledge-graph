// lib/vector-verify.mjs —— 索引一致性校验（kb_index 的 verify 模式）
//
// 为什么单独拆：vector.js 已到 187 行，塞进 verify 会越过 240 行死线；
// 而「校验」与「构建」是两件事——前者只读，后者只写，混在一起容易出现
// 「校验顺手写库」的回退（lib/vector-db.mjs 的文件头记录过同类事故）。
//
// 本模块只读打开索引库（openDbReadOnly），绝不建表/去重/建索引。
import { openDbReadOnly } from "./vector-db.mjs";
import { collectFiles, skipReason } from "./vector-collect.mjs";
import { indexPath } from "../vector.js";

// 一致性校验（kb_index verify）：比对「索引库」与「磁盘快照」，只读不写。
//
// 三类不一致，语义各不相同（修复动作也不同，所以必须分开报）：
//   orphanChunks  索引里有、磁盘上已没有 → 删代码/改文件名后的残留，检索会命中幽灵文件
//   missingChunks 磁盘上有、索引里没有   → 漏索引（索引刷新被跳过/中途失败），检索查不到
//   staleChunks   两边都有但 mtime 对不上 → 陈旧索引（内容变了没重建），检索返回旧词袋
// 判据与 ensureFresh 的 mtime 粗筛完全一致（Math.abs 差 < 1 视为一致），
// 否则会出现「verify 说陈旧、ensureFresh 说不用更新」的自相矛盾。
//
// ⚠ 关于「比对快照」的一处实现取舍：期望集合来自 collectFiles（索引语料口径），
// 而不是 wiki/.meta/file-snapshot.json。原因是两者的文件集合本来就不同——
// 变更快照按 lib/ignore.mjs 忽略 wiki/ 与仓库外的全局记忆目录，
// 而这两个恰恰是索引的主要语料（卡片/页面/记忆）。拿快照当基准，
// 会让每一次 verify 都报出一批「索引里有、快照里没有」的假孤儿，
// 使校验结论永远为「不一致」→ 工具直接失去意义（实测确认：2 条假孤儿）。
// 真正该比的是「按索引语料规则应该被索引的文件」与「索引里实际有的文件」，
// 这正是 collectFiles 的定义，也是 ensureFresh 写库时的唯一输入。
export async function verifyIndex(targetPath) {
  const opened = openDbReadOnly(indexPath(targetPath));
  if (!opened.ok) return opened;
  const db = opened.db;
  let rows;
  try {
    rows = db.prepare("SELECT path, mtime FROM chunks").all();
  } catch (e) {
    db.close();
    return { ok: false, error: { code: "index_schema_mismatch", message: "索引结构不匹配，请运行 kb_index 重建" } };
  } finally {
    db.close();
  }
  const files = await collectFiles(targetPath);
  const inIndex = new Map(rows.map((r) => [r.path, r.mtime]));
  // collectFiles 已按自己的策略过滤（敏感文件/扩展名/忽略目录）；再用 skipReason 过一遍，
  // 保证「增量索引」（kb_index files）与「全量索引」对同一条路径给出同一个结论——
  // 两套口径不一致会让 verify 反复报同一批假不一致。
  const expected = new Map();
  for (const f of files) {
    if (skipReason(f.rel)) continue;
    expected.set(f.rel, f.mtime);
  }
  const orphanChunks = [];
  const missingChunks = [];
  const staleChunks = [];
  for (const [rel, mtime] of inIndex) {
    if (!expected.has(rel)) orphanChunks.push(rel);
    else if (Math.abs(expected.get(rel) - mtime) >= 1) {
      staleChunks.push({ path: rel, indexMtime: mtime, diskMtime: expected.get(rel) });
    }
  }
  for (const rel of expected.keys()) {
    if (!inIndex.has(rel)) missingChunks.push(rel);
  }
  const sortStr = (a, b) => (a < b ? -1 : a > b ? 1 : 0);
  orphanChunks.sort(sortStr);
  missingChunks.sort(sortStr);
  staleChunks.sort((a, b) => sortStr(a.path, b.path));
  return {
    ok: true,
    consistent: orphanChunks.length === 0 && missingChunks.length === 0 && staleChunks.length === 0,
    checked: { snapshotFiles: expected.size, indexChunks: inIndex.size },
    orphanChunks,
    missingChunks,
    staleChunks,
    hint: orphanChunks.length + missingChunks.length + staleChunks.length === 0
      ? "索引与快照一致"
      : "存在不一致：运行 kb_index 全量重建可修复（增量模式只覆盖本次点名的文件）",
  };
}

