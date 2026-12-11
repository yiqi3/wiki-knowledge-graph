// test/vector-perf.test.mjs —— 检索热路径与重建提速的回归测试
//
// 断言用「计数」而不是「耗时」：耗时断言在慢机器上必然误报。
// 守的缺陷：每次检索重解析全库词频表；force 重建时无条件重算所有向量。
import { test } from "node:test";
import assert from "node:assert/strict";
import fs from "node:fs";
import os from "node:os";
import path from "node:path";
import { DatabaseSync } from "node:sqlite";
import { ensureFresh } from "../lib/vector-index.mjs";
import { corpusFor, invalidateCorpusCache } from "../lib/vector-corpus-cache.mjs";

function tmpRepo() {
  const base = fs.mkdtempSync(path.join(os.tmpdir(), "wiki-perf-"));
  fs.mkdirSync(path.join(base, "src"), { recursive: true });
  fs.writeFileSync(path.join(base, "src", "a.js"), "export const alphaToken = 1;\n");
  fs.writeFileSync(path.join(base, "src", "b.js"), "export const betaToken = 2;\n");
  return base;
}

const dbPath = (base) => path.join(base, "wiki", "index", "vector", "v5", "index.db");

test("语料缓存：同一份索引文件重复取用只解析一次", async () => {
  const base = tmpRepo();
  await ensureFresh(base, { force: true });
  invalidateCorpusCache(dbPath(base));
  const db = new DatabaseSync(dbPath(base), { readOnly: true });
  const rows = db.prepare("SELECT path, kind, tokens, vec FROM chunks").all();
  db.close();
  assert.ok(rows.length >= 2, "索引里应有至少两条");

  const a = corpusFor(dbPath(base), null, rows);
  const b = corpusFor(dbPath(base), null, rows);
  // 命中缓存时必须返回同一个对象：重新构建会产出新对象
  assert.equal(a.parsed, b.parsed, "第二次取用应复用同一份解析结果，而不是重新解析");
  assert.equal(a.N, rows.length);
  assert.ok(a.df.size > 0, "词项统计不能为空");
});

test("语料缓存：索引文件变化后必须自动作废（不得读到旧统计）", async () => {
  const base = tmpRepo();
  await ensureFresh(base, { force: true });
  invalidateCorpusCache(dbPath(base));
  const read = () => {
    const db = new DatabaseSync(dbPath(base), { readOnly: true });
    const rows = db.prepare("SELECT path, kind, tokens, vec FROM chunks").all();
    db.close();
    return rows;
  };
  // 只数源码条目：索引里还会带一条全局记忆（用户级 GLOBAL.md），它不属于本仓库
  const sources = (rows) => rows.filter((r) => r.kind === "source");
  const first = corpusFor(dbPath(base), "source", sources(read()));
  assert.equal(first.N, 2);

  // 加一个文件再重建：文件 mtime/size 必变，缓存必须失效
  fs.writeFileSync(path.join(base, "src", "c.js"), "export const gammaToken = 3;\n");
  await ensureFresh(base, { force: true });
  const second = corpusFor(dbPath(base), "source", sources(read()));
  assert.equal(second.N, 3, "重建后必须重新解析，不能沿用旧的 2 条");
});

test("语料缓存：不同 kind 分开缓存（IDF 分母不得串用）", async () => {
  const base = tmpRepo();
  await ensureFresh(base, { force: true });
  invalidateCorpusCache(dbPath(base));
  const db = new DatabaseSync(dbPath(base), { readOnly: true });
  const all = db.prepare("SELECT path, kind, tokens, vec FROM chunks").all();
  const only = db.prepare("SELECT path, kind, tokens, vec FROM chunks WHERE kind = ?").all("source");
  db.close();
  const a = corpusFor(dbPath(base), null, all);
  const b = corpusFor(dbPath(base), "source", only);
  assert.notEqual(a.parsed, b.parsed, "kind 过滤后的语料必须单独算一份");
  assert.ok(b.N <= a.N, "子集的文档数不能超过全集");
});

test("重建：文件内容没变时复用旧向量，不重新推理", async () => {
  const base = tmpRepo();
  await ensureFresh(base, { force: true });
  const first = await ensureFresh(base, { force: true });
  // 第二次 force：内容未变，应全部命中复用（有 embedding 时）
  if (first.embedding && first.embedding.enabled) {
    assert.equal(first.vectorized || 0, 0, "第二次重建不该再向量化任何条目");
    assert.ok((first.vectorReused || 0) >= 2, "内容未变的条目应复用旧向量");
  }
  // 无 embedding 环境下退化为纯词袋，这两项都应为 0/undefined——不得报错
  assert.ok(first.ok);
});

test("重建：文件内容变了必须重新向量化，不能沿用旧向量", async () => {
  const base = tmpRepo();
  const first = await ensureFresh(base, { force: true });
  if (!(first.embedding && first.embedding.enabled)) return; // 无 embedding 时不适用
  // 改掉 a.js 的内容：tokens 必变，旧向量必须作废
  fs.writeFileSync(path.join(base, "src", "a.js"), "export const changedToken = 99;\n");
  const second = await ensureFresh(base, { force: true });
  assert.ok((second.vectorized || 0) >= 1, "内容变化的文件必须重新向量化");
  const db = new DatabaseSync(dbPath(base), { readOnly: true });
  const row = db.prepare("SELECT tokens FROM chunks WHERE path = ?").get("src/a.js");
  db.close();
  assert.ok(row.tokens.includes("changedtoken"), "索引里应存的是新内容");
  assert.ok(!row.tokens.includes("alphatoken"), "旧内容的词项不得残留");
});
