// test/vector-storage.test.mjs —— 索引存储格式：float32 向量 + 预计算词频
//
// 守的三件事（都不会报错，只会让结果无声变坏或变慢）：
//   1. 向量换成二进制后必须还能正确读回；老库的 JSON 文本必须继续可用
//   2. 预计算词频算出的 df/N/avgdl 必须与「从 tokens 现算」逐位一致
//   3. 检索路径仍然只读：搜一次，索引文件不得有任何字节变化
import { test } from "node:test";
import assert from "node:assert/strict";
import fs from "node:fs";
import os from "node:os";
import path from "node:path";
import crypto from "node:crypto";
import { DatabaseSync } from "node:sqlite";
import { encodeVec, decodeVec, packTf, unpackTf, lenOf } from "../lib/vector-codec.mjs";
import { tokenize, termFreq } from "../lib/vector-text.mjs";
import { corpusFor, invalidateCorpusCache } from "../lib/vector-corpus-cache.mjs";
import { buildCorpus } from "../lib/vector-rank.mjs";
import { ensureFresh } from "../lib/vector-index.mjs";
import { search, indexPath } from "../vector.js";

const SRC_A = "export function alphaFn() { return 1; }\n// 配置加载 与 校验\n";
const SRC_B = "export const betaToken = 2;\n// 定时任务 调度 队列\n";

function makeRepo() {
  const base = fs.mkdtempSync(path.join(os.tmpdir(), "storage-"));
  fs.mkdirSync(path.join(base, "src"), { recursive: true });
  fs.writeFileSync(path.join(base, "src", "a.js"), SRC_A);
  fs.writeFileSync(path.join(base, "src", "b.js"), SRC_B);
  return base;
}

function readRows(base, cols = "path, kind, tokens, tf, dl, vec") {
  const db = new DatabaseSync(indexPath(base), { readOnly: true });
  try { return db.prepare(`SELECT ${cols} FROM chunks`).all(); } finally { db.close(); }
}

const hash = (p) => crypto.createHash("sha256").update(fs.readFileSync(p)).digest("hex");

test("向量往返：float32 存进去取出来，数值在精度范围内一致", () => {
  const src = [0.125, -0.5, 1 / 3, 0.0009765625, 1234.5678];
  const blob = encodeVec(src);
  // 每条 512 维 = 2048 字节；这里只验格式，不验维度
  assert.equal(blob.length, src.length * 4, "float32 每条占 4 字节");
  const back = decodeVec(blob);
  assert.equal(back.length, src.length);
  for (let i = 0; i < src.length; i++) {
    // 不能要求逐位相等：float32 的有效位数只有 24 位
    assert.ok(Math.abs(back[i] - src[i]) <= Math.abs(src[i]) * 1e-6 + 1e-9, `第 ${i} 位精度超限`);
  }
});

test("向量解码：老库的 JSON 文本与新的二进制都能读，坏值返回 null 不抛错", () => {
  const v = [0.25, -0.75];
  assert.deepEqual(decodeVec(JSON.stringify(v)), v, "老库 JSON 文本必须可读（自动降级）");
  assert.deepEqual(decodeVec(v), v, "已解码的数组原样可用");
  assert.equal(decodeVec(null), null);
  assert.equal(decodeVec("not json"), null);
  assert.equal(decodeVec(""), null);
  assert.equal(decodeVec(new Uint8Array(0)), null);
  assert.equal(decodeVec(123), null);
});

test("词频编解码：顺序与次数原样保留（浮点累加顺序会影响末位）", () => {
  const tf = termFreq(tokenize("配置 配置 加载 定时任务"));
  const packed = packTf(tf);
  const back = unpackTf(packed);
  assert.deepEqual([...back], [...tf], "词项与次数必须逐项一致");
  assert.equal(lenOf(back), lenOf(tf));
  assert.equal(unpackTf(null), null);
  assert.equal(unpackTf("[]"), null);
  assert.equal(unpackTf("{"), null);
});

test("建索引后：向量是二进制、tf 与 dl 已写入", async () => {
  const base = makeRepo();
  try {
    await ensureFresh(base, { force: true });
    const rows = readRows(base).filter((r) => r.kind === "source");
    assert.equal(rows.length, 2);
    for (const r of rows) {
      assert.ok(r.tf, "每条都必须有预计算词频：" + r.path);
      assert.ok(r.dl > 0, "文档长度不能为 0：" + r.path);
      assert.equal(r.dl, lenOf(unpackTf(r.tf)), "dl 必须等于词频之和（BM25 的 avgdl 依赖它）");
      if (r.vec) assert.ok(r.vec instanceof Uint8Array, "新写入的向量必须是二进制：" + r.path);
    }
  } finally { fs.rmSync(base, { recursive: true, force: true }); }
});

test("预计算词频与从 tokens 现算：df / N / avgdl 逐位一致", async () => {
  const base = makeRepo();
  try {
    await ensureFresh(base, { force: true });
    const rows = readRows(base).filter((r) => r.kind === "source");
    invalidateCorpusCache(indexPath(base));
    const withTf = corpusFor(indexPath(base), "source", rows);
    // 抹掉 tf 列 = 模拟老库：必须退回从 tokens 现算，且结果一致
    const legacyRows = rows.map((r) => ({ ...r, tf: null }));
    invalidateCorpusCache(indexPath(base));
    const fromTokens = corpusFor(indexPath(base), "source", legacyRows);

    assert.equal(withTf.N, fromTokens.N, "文档数必须一致");
    assert.equal(withTf.avgdl, fromTokens.avgdl, "avgdl 必须逐位一致，否则 BM25 排序会变");
    assert.deepEqual([...withTf.df], [...fromTokens.df], "df 必须逐位一致");
    assert.deepEqual(withTf.parsed.map((d) => d.len), fromTokens.parsed.map((d) => d.len));
  } finally { fs.rmSync(base, { recursive: true, force: true }); }
});

test("老库（JSON 文本向量、无 tf 列）仍能检索，且重建时复用旧向量不重跑模型", async () => {
  const base = makeRepo();
  try {
    await ensureFresh(base, { force: true });
    const dbPath = indexPath(base);
    // 转成 JSON 必须在同一个打开的连接内完成：关连接后 BLOB 视图会失效
    let db = new DatabaseSync(dbPath);
    const rows = db.prepare("SELECT path, kind, mtime, tokens, vec, vec_model FROM chunks").all()
      // decodeVec 返回 Float32Array，必须转回普通数组再 JSON.stringify（否则得到的是对象）
      .map((r) => ({ ...r, vec: r.vec ? JSON.stringify(Array.from(decodeVec(r.vec))) : null }));
    db.close();
    // 重建老 schema：vec 是 TEXT，没有 tf/dl，版本号退回 2
    fs.rmSync(dbPath);
    db = new DatabaseSync(dbPath);
    db.exec("CREATE TABLE chunks(id INTEGER PRIMARY KEY, path TEXT NOT NULL, kind TEXT NOT NULL, mtime REAL NOT NULL, tokens TEXT NOT NULL, vec TEXT, vec_model TEXT)");
    db.exec("CREATE UNIQUE INDEX idx_chunks_path_uniq ON chunks(path)");
    db.exec("CREATE TABLE meta(key TEXT PRIMARY KEY, value TEXT NOT NULL)");
    const ins = db.prepare("INSERT INTO chunks(path,kind,mtime,tokens,vec,vec_model) VALUES(?,?,?,?,?,?)");
    for (const r of rows) ins.run(r.path, r.kind, r.mtime, r.tokens, r.vec, r.vec_model);
    db.prepare("INSERT OR REPLACE INTO meta(key,value) VALUES('vector_index_version','2')").run();
    db.close();

    const legacy = await search(base, "alphaFn", { topN: 3 });
    assert.equal(legacy.ok, true, "老库检索必须成功，不能因格式升级而失败");
    assert.ok(legacy.hits.length > 0, "老库检索必须有命中");

    const r = await ensureFresh(base, { force: true });
    assert.ok(r.versionRefreshed, "标准版本 +1 必须触发全库复核");
    if (r.embedding && r.embedding.enabled) {
      assert.equal(r.vectorized || 0, 0, "格式变了不等于内容变了，绝不能重跑模型");
      assert.ok((r.vectorReused || 0) >= 2, "老库的 JSON 向量必须被认出来并复用");
    }
    // 复核后老格式应已迁成二进制 + 补齐词频
    for (const row of readRows(base).filter((x) => x.kind === "source")) {
      assert.ok(row.tf, "迁移后必须有 tf 列");
      assert.ok(row.vec instanceof Uint8Array, "迁移后向量必须是二进制");
    }
  } finally { fs.rmSync(base, { recursive: true, force: true }); }
});

test("检索路径不写库：搜一次索引文件字节不变", async () => {
  const base = makeRepo();
  try {
    await ensureFresh(base, { force: true });
    const dbPath = indexPath(base);
    const before = hash(dbPath);
    const r = await search(base, "配置加载", { topN: 3 });
    assert.equal(r.ok, true);
    assert.equal(hash(dbPath), before, "检索不得修改索引文件（只读打开）");
  } finally { fs.rmSync(base, { recursive: true, force: true }); }
});

test("无 tf 列的库也能走 buildCorpus（检索端降级，不依赖预计算）", async () => {
  const base = makeRepo();
  try {
    await ensureFresh(base, { force: true });
    const rows = readRows(base, "path, kind, tokens").filter((r) => r.kind === "source");
    const corpus = buildCorpus(rows, "配置加载");
    assert.ok(corpus, "老库行（只有 tokens）必须能算出语料统计");
    assert.equal(corpus.N, 2);
    assert.ok(corpus.avgdl > 0);
    assert.ok(corpus.df.size > 0);
  } finally { fs.rmSync(base, { recursive: true, force: true }); }
});
