// test/readonly.test.mjs —— 检索只读化回归测试
//
// 这组测试守的是两个具体故障：
//   1. 「检索即写库」：search 曾经走 openDb（含建表/去重/建索引），
//      无写权限环境下直接报 "attempt to write a readonly database"，检索全废。
//   2. 「readOnly 选项拼错静默失效」：实测 node:sqlite 认驼峰 readOnly，
//      写成小写 readonly 不报错但完全不生效——库仍可写，只读形同虚设。
// 第 2 条只能用「打开后尝试写入必须失败」来钉，不能靠读代码保证。
import { test } from "node:test";
import assert from "node:assert/strict";
import fs from "node:fs";
import os from "node:os";
import path from "node:path";
import crypto from "node:crypto";
import { DatabaseSync } from "node:sqlite";
import { openDbReadOnly, openDbForWrite } from "../lib/vector-db.mjs";

// 造一个已建好 chunks 表的临时索引库
function makeIndex() {
  const dir = fs.mkdtempSync(path.join(os.tmpdir(), "readonly-"));
  const dbPath = path.join(dir, "index.db");
  const db = openDbForWrite(dbPath);
  db.prepare("INSERT INTO chunks(path, kind, mtime, tokens) VALUES(?,?,?,?)")
    .run("a.md", "wiki", 1, JSON.stringify(["a"]));
  db.close();
  return { dir, dbPath };
}

function cleanup(dir) {
  fs.rmSync(dir, { recursive: true, force: true });
}

function fileHash(p) {
  return crypto.createHash("sha256").update(fs.readFileSync(p)).digest("hex");
}

// —— 核心守卫：只读打开后写入必须失败 ——
// 如果这条测试通过而实现把 readOnly 写成小写，会变成「写入成功」→ 测试失败，
// 从而在 CI 里立刻暴露，而不是等到生产环境只读部署才发现。
test("openDbReadOnly 打开的库写入必须失败（钉死 readOnly 驼峰拼写）", () => {
  const { dir, dbPath } = makeIndex();
  try {
    const opened = openDbReadOnly(dbPath);
    assert.equal(opened.ok, true, "只读打开应成功");
    let threw = false;
    try {
      opened.db.exec("INSERT INTO chunks(path, kind, mtime, tokens) VALUES('b.md','wiki',2,'[]')");
    } catch (e) {
      threw = true;
      assert.match(String(e.message), /readonly|read-only/i);
    } finally {
      opened.db.close();
    }
    assert.equal(threw, true, "只读库写入竟然成功 —— readOnly 选项失效了，检查是否写成了小写 readonly");
  } finally { cleanup(dir); }
});

test("openDbReadOnly 查询前后文件内容完全不变", () => {
  const { dir, dbPath } = makeIndex();
  try {
    const before = fileHash(dbPath);
    const opened = openDbReadOnly(dbPath);
    assert.equal(opened.ok, true);
    const rows = opened.db.prepare("SELECT path FROM chunks").all();
    opened.db.close();
    const after = fileHash(dbPath);
    assert.equal(rows.length, 1);
    assert.equal(before, after, "只读查询不得修改索引文件");
  } finally { cleanup(dir); }
});

test("索引不存在 → index_unavailable", () => {
  const dir = fs.mkdtempSync(path.join(os.tmpdir(), "readonly-"));
  try {
    const r = openDbReadOnly(path.join(dir, "nope.db"));
    assert.equal(r.ok, false);
    assert.equal(r.error.code, "index_unavailable");
  } finally { cleanup(dir); }
});

test("路径指向目录 → index_unavailable", () => {
  const dir = fs.mkdtempSync(path.join(os.tmpdir(), "readonly-"));
  try {
    const r = openDbReadOnly(dir);
    assert.equal(r.ok, false);
    assert.equal(r.error.code, "index_unavailable");
  } finally { cleanup(dir); }
});

test("空库（无 chunks 表）→ index_schema_mismatch", () => {
  const dir = fs.mkdtempSync(path.join(os.tmpdir(), "readonly-"));
  const dbPath = path.join(dir, "empty.db");
  try {
    // 建一个合法但结构不符的 sqlite 库
    const raw = new DatabaseSync(dbPath);
    raw.exec("CREATE TABLE other(a TEXT)");
    raw.close();
    const r = openDbReadOnly(dbPath);
    assert.equal(r.ok, false);
    assert.equal(r.error.code, "index_schema_mismatch");
  } finally { cleanup(dir); }
});

test("openDbForWrite 仍可正常建表写入（写路径未被破坏）", () => {
  const dir = fs.mkdtempSync(path.join(os.tmpdir(), "readonly-"));
  try {
    const dbPath = path.join(dir, "new.db");
    const db = openDbForWrite(dbPath);
    db.prepare("INSERT INTO chunks(path, kind, mtime, tokens) VALUES(?,?,?,?)")
      .run("x.md", "source", 1, JSON.stringify(["x"]));
    const n = db.prepare("SELECT COUNT(*) c FROM chunks").get().c;
    db.close();
    assert.equal(n, 1);
  } finally { cleanup(dir); }
});
