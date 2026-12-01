// test/index-incremental.test.mjs —— kb_index 的 files（增量）与 verify（一致性校验）
//
// 这两项都建立在「存储层本就幂等」的前提上（path 唯一索引 + INSERT OR REPLACE），
// 缺的只是入口。所以测试重点不是「能不能写」，而是：
//   增量：只动点名的文件，其余 chunk 必须原样不动（这是它相对全量的唯一价值）
//   verify：三类不一致必须分开报，且不误报「快照有、索引本就不该有」的文件
import { test } from "node:test";
import assert from "node:assert/strict";
import fs from "node:fs";
import os from "node:os";
import path from "node:path";
import { DatabaseSync } from "node:sqlite";

const searchMod = await import("../lib/tools/search.mjs");
// 直接调 kb_index 的处理器：它是索引的唯一入口（verify 与增量都挂在它下面）

function makeProject() {
  const base = fs.mkdtempSync(path.join(os.tmpdir(), "idx-"));
  fs.mkdirSync(path.join(base, "src"), { recursive: true });
  fs.mkdirSync(path.join(base, "wiki", "memory"), { recursive: true });
  fs.writeFileSync(path.join(base, "src", "a.js"), "export const alpha = 1;\n");
  fs.writeFileSync(path.join(base, "src", "b.js"), "export const beta = 2;\n");
  fs.writeFileSync(path.join(base, "wiki", "memory", "PROJECT.md"), "## 约定\n- 记住这条\n");
  return base;
}

const indexDb = (base) => path.join(base, "wiki", "index", "vector", "v5", "index.db");

function readChunks(base) {
  const db = new DatabaseSync(indexDb(base), { readOnly: true });
  const rows = db.prepare("SELECT path, mtime, tokens FROM chunks").all();
  db.close();
  return new Map(rows.map((r) => [r.path, r]));
}

async function callIndex(args) {
  const res = await searchMod.handle("kb_index", args);
  return { res, out: JSON.parse(res.text) };
}

const sleep = (ms) => new Promise((r) => setTimeout(r, ms));

test("kb_index files：只重建点名的文件，其他 chunk 原样不动", async () => {
  const base = makeProject();
  try {
    // 先全量建索引
    const full = await callIndex({ targetPath: base });
    assert.equal(full.out.vector.ok, true);
    const before = readChunks(base);
    assert.ok(before.has("src/a.js") && before.has("src/b.js"));
    const bBefore = before.get("src/b.js");

    // 只改 a.js 并增量重建它
    await sleep(10);
    fs.writeFileSync(path.join(base, "src", "a.js"), "export const alphaRenamed = 111;\n");
    const inc = await callIndex({ targetPath: base, files: ["src/a.js"] });
    assert.equal(inc.out.mode, "incremental");
    assert.equal(inc.out.vector.incremental, true);
    assert.equal(inc.out.vector.updated, 1, "点名的文件应被重建");
    assert.equal(inc.out.vector.added, 0);

    const after = readChunks(base);
    // a.js 的 chunk 变了（tokens 含新标识符；分词会转小写，这里按小写断言）
    assert.ok(after.get("src/a.js").tokens.includes("alpharenamed"),
      "点名的文件必须真的重建");
    assert.ok(!after.get("src/a.js").tokens.includes("\"alpha\""),
      "旧内容不得残留在重建后的 chunk 里");
    // b.js 的 chunk 一字未动（mtime 与 tokens 都相同）——这是增量的核心价值
    assert.equal(after.get("src/b.js").mtime, bBefore.mtime, "未点名的文件 mtime 不得变化");
    assert.equal(after.get("src/b.js").tokens, bBefore.tokens, "未点名的文件 tokens 不得变化");
  } finally { fs.rmSync(base, { recursive: true, force: true }); }
});

test("kb_index files：点名的文件已不存在 → 删除其 chunk（增量也要能清理）", async () => {
  const base = makeProject();
  try {
    await callIndex({ targetPath: base });
    assert.ok(readChunks(base).has("src/a.js"));
    fs.rmSync(path.join(base, "src", "a.js"));
    const inc = await callIndex({ targetPath: base, files: ["src/a.js"] });
    assert.equal(inc.out.vector.removed, 1);
    assert.equal(readChunks(base).has("src/a.js"), false, "已删除文件的 chunk 必须清掉");
  } finally { fs.rmSync(base, { recursive: true, force: true }); }
});

test("kb_index files：不可索引的路径被跳过并回报原因（敏感文件绝不写库）", async () => {
  const base = makeProject();
  try {
    fs.writeFileSync(path.join(base, "src", "config.yaml"), "token: super-secret\n");
    await callIndex({ targetPath: base });
    const inc = await callIndex({ targetPath: base, files: ["src/config.yaml"] });
    const skipped = inc.out.vector.skipped.find((s) => s.path === "src/config.yaml");
    assert.ok(skipped, "敏感文件必须被跳过并回报");
    assert.equal(skipped.reason, "sensitive_file");
    assert.equal(readChunks(base).has("src/config.yaml"), false, "敏感文件绝不能进索引库");
  } finally { fs.rmSync(base, { recursive: true, force: true }); }
});

test("kb_index verify：发现孤儿 chunk（索引有、磁盘已没有）", async () => {
  const base = makeProject();
  try {
    await callIndex({ targetPath: base });
    assert.ok(readChunks(base).has("src/b.js"));
    // 直接删磁盘文件，不重建索引 → 索引里留下孤儿
    fs.rmSync(path.join(base, "src", "b.js"));
    const v = await callIndex({ targetPath: base, verify: true });
    assert.equal(v.out.ok, true);
    assert.equal(v.out.verify.consistent, false);
    assert.ok(v.out.verify.orphanChunks.includes("src/b.js"),
      "索引里有但磁盘没有 → 必须报 orphanChunks");
  } finally { fs.rmSync(base, { recursive: true, force: true }); }
});

test("kb_index verify：发现漏索引（磁盘有、索引里没有）", async () => {
  const base = makeProject();
  try {
    await callIndex({ targetPath: base });
    // 新增文件但不重建索引 → 漏索引
    fs.writeFileSync(path.join(base, "src", "c.js"), "export const gamma = 3;\n");
    const v = await callIndex({ targetPath: base, verify: true });
    assert.equal(v.out.verify.consistent, false);
    assert.ok(v.out.verify.missingChunks.includes("src/c.js"),
      "磁盘有但索引没有 → 必须报 missingChunks");
  } finally { fs.rmSync(base, { recursive: true, force: true }); }
});

test("kb_index verify：发现陈旧索引（mtime 不一致）", async () => {
  const base = makeProject();
  try {
    await callIndex({ targetPath: base });
    await sleep(10);
    fs.writeFileSync(path.join(base, "src", "a.js"), "export const alphaChanged = 42;\n");
    const v = await callIndex({ targetPath: base, verify: true });
    const stale = v.out.verify.staleChunks.find((s) => s.path === "src/a.js");
    assert.ok(stale, "内容变了但索引没重建 → 必须报 staleChunks");
    assert.ok(stale.diskMtime > stale.indexMtime, "证据必须自证：磁盘 mtime 更新");
  } finally { fs.rmSync(base, { recursive: true, force: true }); }
});

test("kb_index verify：一致时 consistent=true，且不误报知识库派生文件", async () => {
  const base = makeProject();
  try {
    await callIndex({ targetPath: base });
    const v = await callIndex({ targetPath: base, verify: true });
    assert.equal(v.out.verify.consistent, true,
      "刚全量建完索引应一致；若不一致说明 verify 把「快照有但本就不该索引」的文件误报了");
    assert.deepEqual(v.out.verify.orphanChunks, []);
    assert.deepEqual(v.out.verify.missingChunks, []);
    assert.deepEqual(v.out.verify.staleChunks, []);
  } finally { fs.rmSync(base, { recursive: true, force: true }); }
});

test("kb_index verify：不重建索引（只读校验，写权限被拒也能用）", async () => {
  const base = makeProject();
  try {
    await callIndex({ targetPath: base });
    const before = readChunks(base);
    fs.rmSync(path.join(base, "src", "b.js"));
    await callIndex({ targetPath: base, verify: true });
    const after = readChunks(base);
    assert.equal(after.size, before.size, "verify 不得增删任何 chunk");
    assert.ok(after.has("src/b.js"), "verify 不得顺手清理孤儿（那是重建的职责）");
  } finally { fs.rmSync(base, { recursive: true, force: true }); }
});

test("kb_index verify：索引不存在时返回结构化错误，不伪装成「一致」", async () => {
  const base = makeProject();
  try {
    const v = await callIndex({ targetPath: base, verify: true });
    assert.equal(v.out.ok, false, "索引不存在时 verify 必须失败");
    assert.equal(v.out.verify.error.code, "index_unavailable");
    assert.ok(!("consistent" in v.out.verify), "不得给出 consistent 字段（那会被读成「校验通过」）");
  } finally { fs.rmSync(base, { recursive: true, force: true }); }
});

test("kb_index 不传 files 仍是全量（向后兼容旧调用）", async () => {
  const base = makeProject();
  try {
    const r = await callIndex({ targetPath: base });
    assert.equal(r.out.mode, undefined, "全量模式不产出 mode 字段");
    assert.equal(r.out.vector.incremental, undefined);
    assert.equal(r.out.vector.ok, true);
    assert.equal(readChunks(base).size > 0, true);
  } finally { fs.rmSync(base, { recursive: true, force: true }); }
});
