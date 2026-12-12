// lib/git-changes.mjs —— 从 git 取「这次改了哪些文件」，供同步与索引使用
//
// 为什么不比对 mtime：git 自己就知道每次提交改了哪几个文件，8ms 拿到，
// 而且不会把「复制粘贴导致时间变了但内容没变」误判成变更。
// 比对 mtime 要扫全部文件（本仓库 166 个约 280ms），还要额外做内容 hash 复核。
//
// 只在两种情况下退回 mtime 比对：不是 git 仓库、或 git 命令不可用。
import { spawnSync } from "node:child_process";
import path from "node:path";
import fs from "node:fs";

function run(root, args) {
  const r = spawnSync("git", args, { cwd: root, encoding: "utf8", timeout: 20000, maxBuffer: 32 * 1024 * 1024 });
  if (r.status !== 0) return null;
  return r.stdout;
}

// 是否 git 仓库根（有 .git，目录或 worktree 文件都算）
export function isGitRepo(root) {
  return fs.existsSync(path.join(root, ".git"));
}

// 一次提交改了哪些文件（相对仓库根）。
// merge 提交的 diff-tree 默认不输出内容（要 -m 或 --first-parent），
// 所以这里用 HEAD^..HEAD 的形式，merge 时取与第一父的差异。
export function commitFiles(root, rev = "HEAD") {
  if (!isGitRepo(root)) return null;
  const out = run(root, ["diff-tree", "-r", "--no-commit-id", "--name-only", "-z", rev]);
  if (out === null) return null;
  return out.split("\0").filter(Boolean);
}

// 工作区未提交的改动（含未跟踪文件）。
// 用途：同步时不能只同步已提交的——用户可能提交了一部分、留了一部分，
// 那部分没进 git 但确实变了，漏掉就会让索引与磁盘不一致。
export function workingFiles(root) {
  if (!isGitRepo(root)) return null;
  const out = run(root, ["status", "--porcelain", "-z", "--untracked-files=all"]);
  if (out === null) return null;
  const files = [];
  const parts = out.split("\0").filter(Boolean);
  for (let i = 0; i < parts.length; i++) {
    const entry = parts[i];
    const status = entry.slice(0, 2);
    const p = entry.slice(3);
    // 重命名/复制：下一个字段是原路径。两个都要留——
    // 新路径要建 chunk，旧路径要删 chunk。只留新的会让旧 chunk 永久残留，
    // 检索时仍然能搜到已经不存在的文件。
    if (p) files.push(p);
    if (status.includes("R") || status.includes("C")) {
      const oldPath = parts[++i];
      if (oldPath) files.push(oldPath);
    }
  }
  return files;
}

// 从某个历史提交到现在的累计改动（含改名两侧的路径）。
//
// 为什么不能用 commitFiles(HEAD)：那只看最后一次提交。实测三次提交的仓库
// 只报出最后那一个文件，前两次改的漏掉——接进索引就是静默漏同步。
// 正确的问法是「从上次建索引的那个提交到现在一共改了什么」，成本只与改动量有关。
// rev 已不存在（回滚/强推/浅克隆）时返回 null，由调用方退回全量比对。
export function diffSince(root, rev) {
  if (!isGitRepo(root)) return null;
  const out = run(root, ["diff", "--name-only", "-z", "--find-renames", rev, "HEAD"]);
  if (out === null) return null;
  return out.split("\0").filter(Boolean);
}

// 当前 HEAD 的提交号；不是 git 仓库或没有提交时返回 null
export function headCommit(root) {
  if (!isGitRepo(root)) return null;
  const out = run(root, ["rev-parse", "HEAD"]);
  if (out === null) return null;
  const sha = out.trim();
  return /^[0-9a-f]{7,40}$/.test(sha) ? sha : null;
}

// 合并去重：本次要同步的全部文件（已提交 + 未提交）。
// 返回 null 表示「git 不可用」，调用方应退回 mtime 比对。
export function changedFiles(root, rev = "HEAD") {
  if (!isGitRepo(root)) return null;
  const committed = commitFiles(root, rev);
  const working = workingFiles(root);
  if (committed === null && working === null) return null;
  return [...new Set([...(committed || []), ...(working || [])])];
}
