// lib/snapshot.mjs —— 变更检测：源码快照（size/mtime/内容 hash）与前后比对
//
// 快照 = { 文件: { size, mtime, hash } }
//   hash 用于内容级复核：mtime/size 变化时排除 touch/checkout 等抖动误报，
//   也能捕获「内容变了但 size 未变」的修改。首轮建基线全量算 hash，旧快照无 hash 时平滑迁移。
// 忽略目录（node_modules/dist/wiki/...）统一来自 lib/ignore.mjs，本模块不维护本地副本。
import { createHash } from "crypto";
import fs from "fs/promises";
import path from "path";
import fg from "fast-glob";
import { ignoreGlobs } from "./ignore.mjs";

export async function hashFile(filePath) {
  const buf = await fs.readFile(filePath);
  return createHash("sha256").update(buf).digest("hex");
}

export async function buildSnapshot(targetPath, scope = null, oldSnap = null) {
  const include = scope && scope.length ? scope : ["**/*"];
  const files = await fg(include, {
    cwd: targetPath,
    ignore: ignoreGlobs(["**/.git/**"]),
    onlyFiles: true,
    dot: true,
    unique: true,
  });
  const snapshot = {};
  for (const f of files) {
    const abs = path.join(targetPath, f);
    try {
      const st = await fs.stat(abs);
      // 从旧快照继承 hash：未变文件直接沿用，变更文件在 compareSnapshots 复核时重算写回，保证写盘快照 hash 不丢失
      snapshot[f] = { size: st.size, mtime: st.mtimeMs, hash: oldSnap?.[f]?.hash ?? null };
    } catch (e) { /* 忽略消失文件 */ }
  }
  return snapshot;
}

// 为快照全部文件补算内容 hash（首轮建基线时调用，让后续检测具备内容级复核能力）
export async function hashAll(snapshot, targetPath) {
  for (const [f, meta] of Object.entries(snapshot)) {
    try { meta.hash = await hashFile(path.join(targetPath, f)); } catch (e) { meta.hash = null; }
  }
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
