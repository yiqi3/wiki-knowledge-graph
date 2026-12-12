// test/safe-path.test.mjs —— lib/safe-path.mjs 的安全边界回归测试
//
// 这组用例的核心目的不是覆盖率，而是把「已知可绕过的方式」逐个钉死：
// 路径穿越、绝对路径、反斜杠、符号链接逃逸、类型白名单。
// 每个用例都建在临时目录里，测完清理，不碰真实知识库。
import { test } from "node:test";
import assert from "node:assert/strict";
import fs from "node:fs";
import os from "node:os";
import path from "node:path";
import { safeReadUnder } from "../lib/safe-path.mjs";

// 造一个临时知识库：root/knowledge/a.md、root/knowledge/sub/b.md、root/outside/secret.md
function makeFixture() {
  const base = fs.mkdtempSync(path.join(os.tmpdir(), "safe-path-"));
  const root = path.join(base, "wiki");
  fs.mkdirSync(path.join(root, "knowledge", "sub"), { recursive: true });
  fs.writeFileSync(path.join(root, "knowledge", "a.md"), "# A\n内容A");
  fs.writeFileSync(path.join(root, "knowledge", "sub", "b.md"), "# B\n内容B");
  fs.writeFileSync(path.join(root, "knowledge", "x.txt"), "纯文本");
  // 仓库外的秘密文件，用来验证越界读取必须失败
  fs.mkdirSync(path.join(base, "outside"), { recursive: true });
  fs.writeFileSync(path.join(base, "outside", "secret.md"), "TOP SECRET");
  return { base, root };
}

function cleanup(base) {
  fs.rmSync(base, { recursive: true, force: true });
}

test("正常知识文档可读取", async () => {
  const { base, root } = makeFixture();
  try {
    const r = await safeReadUnder(root, "knowledge/a.md");
    assert.equal(r.ok, true);
    assert.match(r.content, /内容A/);
  } finally { cleanup(base); }
});

test("正常嵌套目录可读取", async () => {
  const { base, root } = makeFixture();
  try {
    const r = await safeReadUnder(root, "knowledge/sub/b.md");
    assert.equal(r.ok, true);
    assert.match(r.content, /内容B/);
  } finally { cleanup(base); }
});

test("路径穿越 ../../etc/passwd 被拒绝", async () => {
  const { base, root } = makeFixture();
  try {
    const r = await safeReadUnder(root, "../../../../etc/passwd");
    assert.equal(r.ok, false);
    assert.equal(r.code, "OUT_OF_ROOT");
  } finally { cleanup(base); }
});

test("knowledge/../../ 穿越被拒绝", async () => {
  const { base, root } = makeFixture();
  try {
    const r = await safeReadUnder(root, "knowledge/../../outside/secret.md");
    assert.equal(r.ok, false);
    assert.equal(r.code, "OUT_OF_ROOT");
  } finally { cleanup(base); }
});

test("绝对路径被拒绝", async () => {
  const { base, root } = makeFixture();
  try {
    const r = await safeReadUnder(root, "/etc/passwd");
    assert.equal(r.ok, false);
    assert.equal(r.code, "INVALID_PATH");
  } finally { cleanup(base); }
});

test("反斜杠穿越被拒绝", async () => {
  const { base, root } = makeFixture();
  try {
    // Windows 风格分隔符在 Linux 上不是分隔符，但一旦拼接后仍可能被解释，
    // 这里断言的是「结果不得是成功读取到仓库外文件」
    const r = await safeReadUnder(root, "..\\..\\outside\\secret.md");
    assert.equal(r.ok, false);
  } finally { cleanup(base); }
});

test("空字符串被拒绝", async () => {
  const { base, root } = makeFixture();
  try {
    const r = await safeReadUnder(root, "");
    assert.equal(r.ok, false);
    assert.equal(r.code, "INVALID_PATH");
  } finally { cleanup(base); }
});

test("非字符串参数被拒绝", async () => {
  const { base, root } = makeFixture();
  try {
    for (const bad of [null, undefined, 123, {}, []]) {
      const r = await safeReadUnder(root, bad);
      assert.equal(r.ok, false);
      assert.equal(r.code, "INVALID_PATH");
    }
  } finally { cleanup(base); }
});

test("含 NUL 字节的路径被拒绝", async () => {
  const { base, root } = makeFixture();
  try {
    const r = await safeReadUnder(root, "knowledge/a.md\0.png");
    assert.equal(r.ok, false);
    assert.equal(r.code, "INVALID_PATH");
  } finally { cleanup(base); }
});

test("符号链接指向仓库外被拒绝（realpath 层拦截）", async () => {
  const { base, root } = makeFixture();
  try {
    // Windows 建符号链接要管理员或开发者模式（否则 EPERM），改用 junction：
    // junction 免提权，指向仓库外的目录后拼上文件名，一样是「链接指向外部」，
    // 第 4 层 fs.realpath 拦下它的路径与普通 symlink 完全相同。
    let rel;
    if (process.platform === "win32") {
      fs.symlinkSync(path.join(base, "outside"), path.join(root, "knowledge", "escape-dir"), "junction");
      rel = "knowledge/escape-dir/secret.md";
    } else {
      fs.symlinkSync(path.join(base, "outside", "secret.md"), path.join(root, "knowledge", "escape.md"));
      rel = "knowledge/escape.md";
    }
    const r = await safeReadUnder(root, rel);
    assert.equal(r.ok, false);
    // 字符串层看不出问题（link 就在 root 下），必须由 realpath 层拦下
    assert.equal(r.code, "OUT_OF_ROOT");
  } finally { cleanup(base); }
});

test("扩展名白名单：.txt 被拒绝", async () => {
  const { base, root } = makeFixture();
  try {
    const r = await safeReadUnder(root, "knowledge/x.txt");
    assert.equal(r.ok, false);
    assert.equal(r.code, "DISALLOWED_TYPE");
  } finally { cleanup(base); }
});

test("不存在的文件返回 NOT_FOUND", async () => {
  const { base, root } = makeFixture();
  try {
    const r = await safeReadUnder(root, "knowledge/nope.md");
    assert.equal(r.ok, false);
    assert.equal(r.code, "NOT_FOUND");
  } finally { cleanup(base); }
});

test("根目录不存在时返回 NOT_FOUND 而不是抛错", async () => {
  const base = fs.mkdtempSync(path.join(os.tmpdir(), "safe-path-"));
  try {
    const r = await safeReadUnder(path.join(base, "nope"), "a.md");
    assert.equal(r.ok, false);
    assert.equal(r.code, "NOT_FOUND");
  } finally { cleanup(base); }
});
