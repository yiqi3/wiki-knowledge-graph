// test/index-version.test.mjs —— 索引标准版本：代码改了标准，旧库自动按新标准复核（不删库）
//
// 守的缺陷：分词/抽取/过滤口径改了之后，旧索引仍是旧标准的产物，
// 但没有任何机制发现这件事——检索结果无声地按过期标准返回。
import { test } from "node:test";
import assert from "node:assert/strict";
import fs from "node:fs";
import os from "node:os";
import path from "node:path";
import { DatabaseSync } from "node:sqlite";
import { ensureFresh } from "../lib/vector-index.mjs";
import { buildGraph } from "../lib/graph/build.mjs";
import { graphDbPath } from "../lib/graph/db.mjs";
import { indexPath } from "../vector.js";

function makeRepo() {
  const base = fs.mkdtempSync(path.join(os.tmpdir(), "ver-"));
  fs.mkdirSync(path.join(base, "src"), { recursive: true });
  fs.writeFileSync(path.join(base, "src", "a.js"), "export function alphaFn() { return 1; }\n");
  fs.writeFileSync(path.join(base, "src", "b.js"), "export class BetaClass {}\n");
  return base;
}

function readMeta(dbPath, key) {
  const db = new DatabaseSync(dbPath, { readOnly: true });
  const row = db.prepare("SELECT value FROM meta WHERE key = ?").get(key);
  db.close();
  return row ? row.value : null;
}

function clearMeta(dbPath, key) {
  const db = new DatabaseSync(dbPath);
  db.prepare("DELETE FROM meta WHERE key = ?").run(key);
  db.close();
}

test("建索引后记下标准版本", async () => {
  const base = makeRepo();
  try {
    await ensureFresh(base, { force: true });
    assert.ok(readMeta(indexPath(base), "vector_index_version"), "向量索引必须记下标准版本");
  } finally { fs.rmSync(base, { recursive: true, force: true }); }
});

test("标准版本对不上时全库复核，但已有向量照样复用（不是删除重建）", async () => {
  const base = makeRepo();
  try {
    await ensureFresh(base, { force: true });
    // 模拟「代码改了标准」：把库里的版本号抹掉，等同老库
    clearMeta(indexPath(base), "vector_index_version");

    const r = await ensureFresh(base, { force: true, files: ["src/a.js"] });
    assert.ok(r.versionRefreshed, "标准不一致必须被识别出来并透出");
    // 增量请求被升级为全量复核：只点名 a.js 也不够，口径变了要全库看一遍
    assert.equal(r.incremental, undefined, "版本升级时不能只处理点名的文件");
    if (r.embedding && r.embedding.enabled) {
      assert.equal(r.vectorized || 0, 0, "内容未变的条目必须复用旧向量，不重新推理");
      assert.ok((r.vectorReused || 0) >= 2, "应有条目命中向量复用");
    }
    assert.ok(readMeta(indexPath(base), "vector_index_version"), "复核完必须把新版本记下来");
  } finally { fs.rmSync(base, { recursive: true, force: true }); }
});

test("图谱抽取规则版本变了必须重算，不能因「文件没动」跳过", async () => {
  const base = makeRepo();
  try {
    const first = await buildGraph(base);
    assert.ok(first.nodes > 0);

    // 抹掉版本号 = 模拟抽取规则升级后的老库
    const p = await graphDbPath(base);
    clearMeta(p, "graph_extractor_version");

    const again = await buildGraph(base);
    assert.ok(again.versionRefreshed, "抽取规则版本不一致必须触发重算");
    assert.ok(again.nodes > 0, "重算后节点数不能是 0");
    assert.equal(again.nodes, first.nodes, "同样的源码用同一套规则重算，结果应一致");
    assert.ok(readMeta(p, "graph_extractor_version"), "重算完必须记下新版本");
  } finally { fs.rmSync(base, { recursive: true, force: true }); }
});
