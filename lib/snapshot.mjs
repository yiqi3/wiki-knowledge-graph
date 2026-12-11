// lib/snapshot.mjs —— 变更检测：源码快照（size/mtime/内容 hash）与前后比对
//
// 快照 = { 文件: { size, mtime, hash } }
//   hash 用于内容级复核：mtime/size 变化时排除 touch/checkout 等抖动误报，
//   也能捕获「内容变了但 size 未变」的修改。首轮建基线全量算 hash，旧快照无 hash 时平滑迁移。
// 忽略目录（node_modules/dist/wiki/...）统一来自 lib/ignore.mjs，本模块不维护本地副本。
import { createHash } from "crypto";
import fs from "fs/promises";
import path from "path";
import { collectSourceSet } from "./source-set.mjs";
import { globToRegExp } from "./glob.mjs";
import { mapPool, FS_CONCURRENCY } from "./concurrency.mjs";

export async function hashFile(filePath) {
  const buf = await fs.readFile(filePath);
  return createHash("sha256").update(buf).digest("hex");
}

// scope 过滤：scope 只决定「看哪些文件」，不决定「什么算源码」。
// 用 globToRegExp 与 kb_check_changes 的 inScope 保持同一套 glob 语义
// （此前 scope 直接当 fast-glob 的 include 用，两处语义不同：那边是正则匹配
// 已扫出的路径，这边是 glob 扫描模式，同一个 scope 值在两边会选出不同集合）。
function filterByScope(files, scope) {
  const res = scope.map((s) => globToRegExp(s));
  return files.filter((f) => res.some((re) => re.test(f)));
}

export async function buildSnapshot(targetPath, scope = null, oldSnap = null) {
  // 文件集合走 lib/source-set.mjs 的单一来源（目录忽略 + 扩展名白名单 + 敏感路径）。
  //
  // 为什么不再用 fg(["**/*"]) + ignoreGlobs()：
  // 实测后果（api.yiqion.cn，2026-12-01）：只按目录名忽略，runtime/ 不在 IGNORE_DIRS 里，
  // 于是 runtime/.gocache 的 7857 个 Go 编译缓存（无扩展名）全进了基线，
  // 快照 8804 条里真实源码只有 882 条。基线被垃圾灌满后，
  // 后续每次检测都在比对一堆二进制缓存，真实变更淹没在噪音里。
  //
  // scope 语义不变：显式传 scope 时按调用方给的 glob 扫，但**仍要过同一套过滤**——
  // 否则 scope 成了绕过过滤的后门（点名 runtime/** 又能把缓存塞进基线）。
  const files = await collectSourceSet(targetPath);
  const keep = scope && scope.length ? filterByScope(files, scope) : files;
  const snapshot = {};
  // 并发 stat：串行时每个文件一轮事件循环往返，实测 1566 个文件串行 462ms、
  // 32 路并发 58ms。见 lib/concurrency.mjs 的说明。
  await mapPool(keep, FS_CONCURRENCY, async (f) => {
    const abs = path.join(targetPath, f);
    try {
      const st = await fs.stat(abs);
      // 从旧快照继承 hash：未变文件直接沿用，变更文件在 compareSnapshots 复核时重算写回，保证写盘快照 hash 不丢失
      snapshot[f] = { size: st.size, mtime: st.mtimeMs, hash: oldSnap?.[f]?.hash ?? null };
    } catch (e) { /* 忽略消失文件 */ }
  });
  return snapshot;
}

// 为快照全部文件补算内容 hash（首轮建基线时调用，让后续检测具备内容级复核能力）
// 同样并发：首轮要读完全部源码，串行读 1566 个文件实测 420ms，32 路 58ms。
export async function hashAll(snapshot, targetPath) {
  await mapPool(Object.entries(snapshot), FS_CONCURRENCY, async ([f, meta]) => {
    try { meta.hash = await hashFile(path.join(targetPath, f)); } catch (e) { meta.hash = null; }
  });
}

export async function compareSnapshots(oldSnap, newSnap, targetPath) {
  const changed = [], added = [], removed = [];
  for (const [f, meta] of Object.entries(newSnap)) {
    const old = oldSnap[f];
    if (!old) { added.push(f); continue; }
    if (old.size !== meta.size || Math.abs(old.mtime - meta.mtime) > 1) {
      // 内容级复核：无条件重算 hash 并写回（快照保持新鲜；旧快照无 hash 时迁移期自动补 hash）
      let h = null;
      try { h = await hashFile(path.join(targetPath, f)); meta.hash = h; } catch (e) { }
      // 有旧 hash 且内容相同 → 只是 touch/checkout 抖动；size 变化必为真变更，不豁免
      if (old.hash && h && h === old.hash && old.size === meta.size) continue;
      changed.push(f);
    }
  }
  for (const f of Object.keys(oldSnap)) {
    if (!newSnap[f]) removed.push(f);
  }
  return { changed, added, removed };
}
