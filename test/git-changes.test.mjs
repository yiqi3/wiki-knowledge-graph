// test/git-changes.test.mjs —— 从 git 取变更文件的契约
//
// 守三件事，都是「看起来能用、实际会静默出错」的地方：
//   1. 重命名：git status 的重命名条目占两个字段，只取第一个会把旧路径当成新路径
//   2. 未跟踪文件：默认 --untracked-files=normal 只给目录，会给漏；必须 all
//   3. 非 git 仓库必须返回 null（让调用方退回 mtime 比对），不能返回空数组
//      ——空数组会被读成「没有变更」，等于静默不刷新
import { test } from "node:test";
import assert from "node:assert/strict";
import fs from "node:fs";
import os from "node:os";
import path from "node:path";
import { spawnSync } from "node:child_process";
import { isGitRepo, commitFiles, workingFiles, changedFiles } from "../lib/git-changes.mjs";

function git(cwd, ...args) {
  const r = spawnSync("git", args, { cwd, encoding: "utf8" });
  if (r.status !== 0) throw new Error(`git ${args.join(" ")} 失败：${r.stderr}`);
  return r.stdout;
}

function makeRepo() {
  const base = fs.mkdtempSync(path.join(os.tmpdir(), "gitchg-"));
  git(base, "init", "-q");
  git(base, "config", "user.email", "t@t.t");
  git(base, "config", "user.name", "t");
  fs.writeFileSync(path.join(base, "a.js"), "export const a = 1;\n");
  fs.writeFileSync(path.join(base, "b.js"), "export const b = 2;\n");
  git(base, "add", "-A");
  git(base, "commit", "-q", "-m", "init");
  return base;
}

test("非 git 仓库返回 null（不是空数组）", async () => {
  const dir = fs.mkdtempSync(path.join(os.tmpdir(), "notgit-"));
  try {
    assert.equal(isGitRepo(dir), false);
    assert.equal(commitFiles(dir), null);
    assert.equal(workingFiles(dir), null);
    assert.equal(changedFiles(dir), null, "必须返回 null 让调用方退回 mtime 比对，空数组会被读成「无变更」");
  } finally {
    fs.rmSync(dir, { recursive: true, force: true });
  }
});

test("commitFiles 返回这次提交改动的文件", async () => {
  const base = makeRepo();
  try {
    fs.writeFileSync(path.join(base, "a.js"), "export const a = 11;\n");
    git(base, "add", "-A");
    git(base, "commit", "-q", "-m", "change a");
    assert.deepEqual(commitFiles(base), ["a.js"]);
  } finally {
    fs.rmSync(base, { recursive: true, force: true });
  }
});

test("workingFiles 覆盖未跟踪、已修改、已删除文件", async () => {
  const base = makeRepo();
  try {
    fs.writeFileSync(path.join(base, "new.js"), "export const n = 1;\n");     // 未跟踪
    fs.writeFileSync(path.join(base, "b.js"), "export const b = 22;\n");      // 已修改
    fs.rmSync(path.join(base, "a.js"));                                        // 已删除
    const files = workingFiles(base);
    assert.ok(files.includes("new.js"), "未跟踪文件必须被发现（--untracked-files=all）");
    assert.ok(files.includes("b.js"), "已修改文件必须被发现");
    assert.ok(files.includes("a.js"), "已删除文件必须在列——否则它的 chunk 永远删不掉");
  } finally {
    fs.rmSync(base, { recursive: true, force: true });
  }
});

test("重命名时新旧两个路径都要在列（旧的删 chunk、新的建 chunk）", async () => {
  const base = makeRepo();
  try {
    fs.renameSync(path.join(base, "a.js"), path.join(base, "a2.js"));
    git(base, "add", "-A");  // 暂存后 git 才会识别为重命名（R）
    const files = workingFiles(base);
    assert.ok(files.includes("a2.js"), "重命名后的新路径必须在列，否则新文件进不了索引");
    assert.ok(files.includes("a.js"), "重命名的旧路径也必须在列，否则旧 chunk 永久残留、仍能被搜到");
  } finally {
    fs.rmSync(base, { recursive: true, force: true });
  }
});

test("changedFiles 合并已提交与未提交，且去重", async () => {
  const base = makeRepo();
  try {
    fs.writeFileSync(path.join(base, "a.js"), "export const a = 111;\n");
    git(base, "add", "-A");
    git(base, "commit", "-q", "-m", "change a");
    fs.writeFileSync(path.join(base, "a.js"), "export const a = 222;\n"); // 同一文件又有未提交改动
    fs.writeFileSync(path.join(base, "c.js"), "export const c = 3;\n");
    const files = changedFiles(base);
    assert.equal(files.filter((f) => f === "a.js").length, 1, "同一文件只应出现一次");
    assert.ok(files.includes("c.js"), "未跟踪的新文件也要在列");
  } finally {
    fs.rmSync(base, { recursive: true, force: true });
  }
});
