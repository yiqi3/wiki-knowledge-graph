// test/vector-bm25.test.mjs —— BM25 打分、算法切换与 RRF 混合的回归测试
//
// 要钉死的三件事：
//   1. BM25 公式本身正确（手工算的小例子对得上，防止后续「优化」把公式改坏）
//   2. 长度归一化真的生效（短文档不再无条件胜出，这是审计 §4.3 的核心诉求）
//   3. algorithm 默认 tfidf，既有调用方（lib/prepare/candidates-levels.mjs）行为不变
import { test } from "node:test";
import assert from "node:assert/strict";
import fs from "node:fs";
import os from "node:os";
import path from "node:path";
import { tokenize, termFreq } from "../lib/vector-text.mjs";
import { bm25Scores, rrfFuse, BM25_K1, BM25_B, RRF_K } from "../lib/vector-bm25.mjs";
import { rankRows, buildCorpus, rankTfidf, rankBm25, rankHybrid } from "../lib/vector-rank.mjs";
import { search } from "../vector.js";
import { refresh } from "../pipeline.js";

// 造一个 chunk 行：tokens 是 tokenize 后的 JSON 字符串（与索引存储格式一致）
function row(path, text, kind = "wiki") {
  return { path, kind, tokens: JSON.stringify(tokenize(text)) };
}

// 手工搓语料统计（不经过 buildCorpus，用来独立校验 bm25Scores 的输入契约）
function corpusOf(rows, query) {
  const qTf = termFreq(tokenize(query));
  const qSet = new Set(qTf.keys());
  const df = new Map();
  const cands = [];
  let N = 0, total = 0;
  for (const r of rows) {
    const toks = JSON.parse(r.tokens);
    const tf = termFreq(toks);
    N++; total += toks.length;
    for (const t of tf.keys()) df.set(t, (df.get(t) || 0) + 1);
    if ([...qSet].some((t) => tf.has(t))) cands.push({ path: r.path, kind: r.kind, tf, len: toks.length });
  }
  return { qTf, N, df, cands, avgdl: total / N };
}

test("BM25 公式：手工算的小例子逐位对上", () => {
  // 语料：d1 长 3、d2 长 6，查询词项 "aa" 在 d1 出现 1 次、d2 出现 2 次
  // N=3、df(aa)=2、avgdl=(3+6+4)/3=13/3
  //   idf = ln((3+1)/(2+1)) + 1 = 1.2876820724517808
  //   d1: tf=1, dl=3 → 1.2876820724517808 * (1*2.2) / (1 + 1.2*(0.25 + 0.75*3/(13/3)))
  //   d2: tf=2, dl=6 → 同理
  const rows = [row("d1.md", "aa bb cc"), row("d2.md", "aa aa dd ee ff gg"), row("d3.md", "zz yy xx ww")];
  const corpus = corpusOf(rows, "aa");
  assert.equal(corpus.N, 3);
  assert.equal(corpus.df.get("aa"), 2);
  assert.ok(Math.abs(corpus.avgdl - 13 / 3) < 1e-12);

  const out = bm25Scores(corpus, corpus.qTf);
  const idf = Math.log((3 + 1) / (2 + 1)) + 1;
  const k1 = 1.2, b = 0.75, avg = 13 / 3;
  const expect = (tf, dl) => (idf * (tf * (k1 + 1))) / (tf + k1 * (1 - b + (b * dl) / avg));

  assert.equal(out.length, 2, "只有含查询词项的文档进入结果");
  assert.equal(out[0].path, "d2.md", "tf 更大的 d2 排第一");
  assert.ok(Math.abs(out[0].score - expect(2, 6)) < 1e-12, "d2 分数必须等于手工值");
  assert.ok(Math.abs(out[1].score - expect(1, 3)) < 1e-12, "d1 分数必须等于手工值");
});

test("BM25 参数用通用默认值 k1=1.2 / b=0.75，不自行发明", () => {
  assert.equal(BM25_K1, 1.2);
  assert.equal(BM25_B, 0.75);
  assert.equal(RRF_K, 60);
});

test("长度归一化生效：同 tf 时短文档不再无条件胜出", () => {
  // 两个文档查询词项频次完全相同（各 2 次），只有长度不同。
  // 余弦看不出差别（tf 相同、归一化后一样），BM25 必须把长文档压下去。
  const shortText = "aa aa";
  const longText = "aa aa " + Array.from({ length: 60 }, (_, i) => "w" + i).join(" ");
  const rows = [row("short.md", shortText), row("long.md", longText)];
  const corpus = corpusOf(rows, "aa");

  const bm = bm25Scores(corpus, corpus.qTf);
  assert.equal(bm[0].path, "short.md");
  assert.ok(bm[0].score > bm[1].score, "短文档分数必须更高（长度惩罚生效）");
  // 反例对照：把 b 设为 0（关掉长度归一）时两文档应当同分——证明差异确实来自 b
  const noNorm = bm25Scores(corpus, corpus.qTf, { b: 0 });
  assert.ok(Math.abs(noNorm[0].score - noNorm[1].score) < 1e-12,
    "b=0 时长度归一关闭，同 tf 文档必须同分；若不同说明分数还受了别的因素影响");
});

test("反向验证：短文档含关键词但无实质内容，BM25 下不再排第一", () => {
  // 复现审计 §4.3 的场景：50 token 的元数据式短文件 vs 900 token 的真正文。
  // 短文档关键词密度 56.6%，正文 19.1%——正是余弦被 corr=0.899 那条直线支配的形态。
  const filler = "数据库连接池 缓存淘汰策略 日志轮转 错误重试 限流算法 配置热更新 权限校验 健康检查 灰度发布 指标采集 服务注册 熔断降级 ";
  const shortText = "定时任务 调度 定时任务 调度 定时任务 调度 数据库 缓存 日志 权限 配置 模块 导航";
  const longText = ("定时任务调度 定时任务 调度 " + filler).repeat(8);
  const rows = [
    row("wiki/knowledge/zh/定时任务/技术栈.md", shortText),
    row("wiki/knowledge/zh/定时任务/概述.md", longText),
  ];

  // 先确认 fixture 真的复现了「短文档霸榜」：TF-IDF 下短文档第一
  const tf = rankRows(rows, "定时任务 调度", "tfidf");
  assert.equal(tf[0].path, "wiki/knowledge/zh/定时任务/技术栈.md",
    "fixture 必须先在 TF-IDF 下复现短文档霸榜，否则这个反向验证没有意义");

  // 再断言 BM25 下短文档不再第一
  const bm = rankRows(rows, "定时任务 调度", "bm25");
  assert.equal(bm[0].path, "wiki/knowledge/zh/定时任务/概述.md",
    "BM25 必须让有实质内容的正文排第一，实际 top1=" + bm[0].path);
  assert.ok(bm[1].score > 0, "被压下去的短文档仍应留在结果里，不能被直接丢弃");
});

test("RRF 融合：两套都命中的文档分数严格高于单套命中", () => {
  const a = [{ path: "x.md", kind: "wiki", score: 0.9 }, { path: "y.md", kind: "wiki", score: 0.5 }];
  const b = [{ path: "y.md", kind: "wiki", score: 30 }, { path: "z.md", kind: "wiki", score: 10 }];
  const fused = rrfFuse(a, b);
  const byPath = new Map(fused.map((h) => [h.path, h.score]));

  // y 在两套里都命中（a 第 2、b 第 1）→ 1/(60+2) + 1/(60+1)
  assert.ok(Math.abs(byPath.get("y.md") - (1 / 62 + 1 / 61)) < 1e-12);
  // x 只在 a 命中（第 1）→ 1/61；z 只在 b 命中（第 2）→ 1/62
  assert.ok(Math.abs(byPath.get("x.md") - 1 / 61) < 1e-12);
  assert.ok(Math.abs(byPath.get("z.md") - 1 / 62) < 1e-12);
  assert.equal(fused[0].path, "y.md", "双路命中的文档必须排第一");
  assert.ok(byPath.get("y.md") > byPath.get("x.md"), "双路分数必须高于任一路的单项分数");
});

test("RRF 免疫量纲：分数相差 1000 倍也不影响排名结果", () => {
  // 同一份排名，把其中一套的分数整体放大 1000 倍，融合结果必须一模一样
  const a = [{ path: "p1", kind: "wiki", score: 0.01 }, { path: "p2", kind: "wiki", score: 0.5 }];
  const b = [{ path: "p2", kind: "wiki", score: 20 }, { path: "p1", kind: "wiki", score: 1 }];
  const bScaled = b.map((h) => ({ ...h, score: h.score * 1000 }));
  assert.deepEqual(rrfFuse(a, b), rrfFuse(a, bScaled));
});

test("三种算法都能产出结果，且算法名未知时回落 tfidf", () => {
  const rows = [
    row("a.md", "配置加载 配置解析 配置文件"),
    row("b.md", "登录 鉴权 认证 令牌"),
    row("c.md", "定时任务 调度 队列"),
  ];
  for (const algo of ["tfidf", "bm25", "hybrid"]) {
    const out = rankRows(rows, "配置加载", algo);
    assert.ok(Array.isArray(out) && out.length > 0, algo + " 必须返回结果");
    assert.ok(out.every((h) => typeof h.score === "number" && Number.isFinite(h.score)), algo + " 分数必须是有限数");
    assert.equal(out[0].path, "a.md", algo + " 的 top1 应是含查询词项的 a.md");
  }
  // 未知算法回落 tfidf：与显式传 tfidf 结果逐位相同
  assert.deepEqual(rankRows(rows, "配置加载", "nonsense"), rankRows(rows, "配置加载", "tfidf"));
});

test("查询无有效词项时三种算法都返回 null（与改动前语义一致）", () => {
  const rows = [row("a.md", "配置加载")];
  for (const algo of ["tfidf", "bm25", "hybrid"]) {
    assert.equal(rankRows(rows, "", algo), null);
    assert.equal(rankRows(rows, "  ", algo), null);
  }
  // 空库同样返回 null
  assert.equal(rankRows([], "配置加载", "tfidf"), null);
  assert.equal(rankRows([], "配置加载", "bm25"), null);
  assert.equal(rankRows([], "配置加载", "hybrid"), null);
});

test("rankTfidf 与 rankBm25 共享同一份语料统计（A/B 的唯一变量是排序函数）", () => {
  const rows = [row("a.md", "aa aa bb"), row("b.md", "aa cc cc cc dd"), row("c.md", "zz")];
  const corpus = buildCorpus(rows, "aa");
  assert.ok(corpus, "语料统计不能为空");
  // 两套算法都只处理「与查询共享词项」的候选，候选集合必须一致
  assert.deepEqual(rankTfidf(corpus).map((h) => h.path).sort(), rankBm25(corpus).map((h) => h.path).sort());
  // hybrid 的候选并集等于两套并集
  const hybridPaths = new Set(rankHybrid(corpus).map((h) => h.path));
  for (const p of rankTfidf(corpus).map((h) => h.path)) assert.ok(hybridPaths.has(p));
});

test("search 端到端：不传 algorithm 与传 tfidf 结果逐位相同（向后兼容）", async () => {
  const base = fs.mkdtempSync(path.join(os.tmpdir(), "bm25search-"));
  try {
    const K = path.join(base, "wiki", "knowledge", "zh", "定时任务");
    fs.mkdirSync(K, { recursive: true });
    fs.writeFileSync(path.join(base, "unrelated.go"), "package x");
    fs.writeFileSync(path.join(K, "概述.md"), "# 定时任务\n定时任务调度负责按 cron 触发任务，调度器维护任务队列。\n");
    fs.writeFileSync(path.join(K, "技术栈.md"), "# 技术栈\n定时任务 调度\n");
    await refresh(base, { force: true });

    const dflt = await search(base, "定时任务 调度", { topN: 5, kind: "wiki" });
    const tf = await search(base, "定时任务 调度", { topN: 5, kind: "wiki", algorithm: "tfidf" });
    assert.ok(dflt.ok, "默认检索必须成功");
    assert.deepEqual(dflt.hits, tf.hits, "不传 algorithm 必须与 tfidf 逐位一致");
    // 返回结构不变：ok/total/hits + embedding 状态字段
    assert.equal(typeof dflt.total, "number");
    assert.ok(dflt.embedding && typeof dflt.embedding.enabled === "boolean");

    // bm25 / hybrid 走同一条只读通道，返回结构一致
    for (const algorithm of ["bm25", "hybrid"]) {
      const r = await search(base, "定时任务 调度", { topN: 5, kind: "wiki", algorithm });
      assert.ok(r.ok, algorithm + " 必须成功");
      assert.ok(r.hits.length > 0, algorithm + " 必须有命中");
      assert.equal(Object.keys(r).sort().join(","), Object.keys(dflt).sort().join(","),
        algorithm + " 的返回结构必须与默认一致");
    }
  } finally { fs.rmSync(base, { recursive: true, force: true }); }
});

