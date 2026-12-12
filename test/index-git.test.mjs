// test/index-git.test.mjs —— git 联动：只问「上次建索引到现在改了什么」，不扫全仓
//
// 守的缺陷：git 工具写好了却没人调用，等于没有；而直接接进去会用错口径——
// 只看最后一次提交，前几次改的文件全漏（实测三次提交的仓库只报出最后一个文件）。
import { test } from "node:test";
import assert from "node:assert/strict";
import fs from "node:fs";
import os from "node:os";
import path from "node:path";
import { spawnSync } from "node:child_process";
import { DatabaseSync } from "node:sqlite";
import { ensureFresh } from "../lib/vector-index.mjs";
import { indexPath } from "../vector.js";
import { diffSince, headCommit, isGitRepo } from "../lib/git-changes.mjs";

function git(root, ...args) {
  const r = spawnSync("git", args, { cwd: root, encoding: "utf8" });
  if (r.status !== 0) throw new Error("git " + args.join(" ") + " 失败: " + r.stderr);
  return r.stdout.trim();
}

function makeGitRepo() {
  const base = fs.mkdtempSync(path.join(os.tmpdir(), "gitidx-"));
  git(base, "init", "-q", ".");
  git(base, "config", "user.email", "t@t");
  git(base, "config", "user.name", "t");
  fs.mkdirSync(path.join(base, "src"), { recursive: true });
  for (const n of ["a", "b", "c"]) {
    fs.writeFileSync(path.join(base, "src", n + ".js"), "export const " + n + "Fn = 1;\n");
  }
  git(base, "add", "-A");
  git(base, "commit", "-qm", "init");
  return base;
}

function chunks(base) {
  const db = new DatabaseSync(indexPath(base), { readOnly: true });
  const rows = db.prepare("SELECT path, mtime FROM chunks WHERE kind = 'source' ORDER BY path").all();
  db.close();
  return new Map(rows.map((r) => [r.path, r.mtime]));
}

test("diffSince 覆盖多次提交，不是只看最后一次", () => {
  const base = makeGitRepo();
  try {
    const first = headCommit(base);
    assert.ok(first, "应能取到提交号");
    fs.writeFileSync(path.join(base, "src", "d.js"), "export const dFn = 1;\n");
    git(base, "add", "-A");
    git(base, "commit", "-qm", "second");
    fs.writeFileSync(path.join(base, "src", "e.js"), "export const eFn = 1;\n");
    git(base, "add", "-A");
    git(base, "commit", "-qm", "third");

    const changed = diffSince(base, first);
    assert.deepEqual(changed.sort(), ["src/d.js", "src/e.js"], "两次提交的改动都要列出");
  } finally { fs.rmSync(base, { recursive: true, force: true }); }
});

test("建索引后记下提交号；只提交一个新文件时只重建那一条", async () => {
  const base = makeGitRepo();
  try {
    const first = await ensureFresh(base, { force: true });
    assert.equal(first.ok, true);
    const db = new DatabaseSync(indexPath(base), { readOnly: true });
    const saved = db.prepare("SELECT value FROM meta WHERE key = 'indexed_commit'").get();
    db.close();
    assert.ok(saved && saved.value, "建完索引必须记下停在哪个提交");

    const before = chunks(base);
    await new Promise((r) => setTimeout(r, 20));
    fs.writeFileSync(path.join(base, "src", "f.js"), "export const fFn = 1;\n");
    git(base, "add", "-A");
    git(base, "commit", "-qm", "add f");

    // 不点名任何文件：应当由 git 判断出只改了 f.js
    const r = await ensureFresh(base, { force: true });
    assert.equal(r.ok, true);
    assert.ok(r.gitIncremental, "应走 git 增量并透出依据的提交号，实际：" + JSON.stringify(r));
    assert.equal(r.gitIncremental.files, 1, "只应识别出 1 个改动文件");

    const after = chunks(base);
    assert.ok(after.has("src/f.js"), "新文件必须进索引");
    assert.equal(after.get("src/a.js"), before.get("src/a.js"), "没动的文件不得被重建");
  } finally { fs.rmSync(base, { recursive: true, force: true }); }
});

test("非 git 仓库照常工作（退回全量比对，不报错）", async () => {
  const base = fs.mkdtempSync(path.join(os.tmpdir(), "nogit-"));
  try {
    fs.mkdirSync(path.join(base, "src"), { recursive: true });
    fs.writeFileSync(path.join(base, "src", "a.js"), "export const aFn = 1;\n");
    assert.equal(isGitRepo(base), false, "前提：这不是 git 仓库");
    const r = await ensureFresh(base, { force: true });
    assert.equal(r.ok, true, "没有 git 仓库也必须能建索引");
    assert.equal(r.gitIncremental, undefined, "非 git 仓库不得报告 git 增量");
    assert.equal(chunks(base).size, 1, "文件仍要正常进索引");
  } finally { fs.rmSync(base, { recursive: true, force: true }); }
});
