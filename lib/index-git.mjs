// lib/index-git.mjs —— 用 git 判断「上次建索引到现在改了哪些文件」
//
// 为什么用 git：git 自己知道每次提交改了哪几个文件，一次 diff 只与改动量有关，
// 不需要扫全仓库。实测 1570 文件的项目：全量快照扫描 134ms，git 取变更 26ms；
// 而且 git 认得「改名」，能把新路径和旧路径一起给出（旧 chunk 才能删掉）。
//
// 但 git 不是唯一来源，两种情况必须退回快照比对：
//   1. 不是 git 仓库（用户明确说过有些项目没有仓库，这种必须能用）
//   2. 记住的提交点已不存在（回滚 / 强推 / 浅克隆）
// 所以本模块只负责「能问 git 就问，问不到就说不知道」，由调用方决定退路。
import path from "node:path";
import { diffSince, headCommit, isGitRepo, workingFiles } from "./git-changes.mjs";
import { readMeta, writeMeta } from "./index-version.mjs";

export const COMMIT_KEY = "indexed_commit";

// 上次建索引时停在哪个提交（没记录 = 首次，返回 null）
export function readIndexedCommit(db) {
  return readMeta(db, COMMIT_KEY);
}

export function writeIndexedCommit(db, targetPath) {
  const sha = headCommit(targetPath);
  if (sha) writeMeta(db, COMMIT_KEY, sha);
  return sha;
}

// 「上次建索引到现在」的改动文件（相对仓库根）。
// 返回 { mode, files, reason }：
//   mode="git"      → files 是精确清单（含改名两侧、未提交改动）
//   mode="unknown"  → 问不到（非 git 仓库 / 提交点失效），调用方应退回全量比对
// keep：过滤掉「不该进索引」的路径（索引自身、运行时产物等）。
// 过滤口径必须由调用方注入——那是收集层的规则，在这里复制一份必然走偏。
export function pendingChanges(targetPath, db, keep = null) {
  if (!isGitRepo(targetPath)) return { mode: "unknown", files: null, reason: "not_git_repo" };
  const base = readIndexedCommit(db);
  if (!base) return { mode: "unknown", files: null, reason: "no_indexed_commit" };
  const committed = diffSince(targetPath, base);
  if (committed === null) return { mode: "unknown", files: null, reason: "commit_not_found" };
  const working = workingFiles(targetPath) || [];
  let files = [...new Set([...committed, ...working])];
  // 索引库自身每建一次就变，不过滤会让每次「改动」都包含自己，增量永远退化成全量
  if (keep) files = files.filter(keep);
  return { mode: "git", files, base, reason: null };
}

// 分隔符归一：git 给的是仓库相对路径，索引里的 key 也按 / 分隔
export function normalizeGitPath(rel) {
  return String(rel).split(path.sep).join("/");
}
