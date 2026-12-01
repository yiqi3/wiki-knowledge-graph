// lib/vector-bm25.mjs —— BM25 打分与 RRF 融合（词法检索的第二套排序函数）
//
// 为什么单独拆：vector.js 已 184 行，BM25 公式 + RRF + 参数校验塞进去会破 240 行死线。
// 拆的边界是「纯计算」：本文件不碰数据库、不做 IO、不认识任何路径语义，
// 只把 (词频, 文档长度, 全库统计) 变成分数，便于单测直接手工验算。
//
// 为什么要 BM25（依据 docs/AUDIT-RETRIEVAL.md §4.3）：
// 现有 TF-IDF 余弦的分数 90% 由「查询词项占文档长度的比例」决定
// （实测 corr(占比, 分数) = 0.899，n = 186）。分母 ‖d‖ 让 50 token 的
// _module.yaml 稳定压过 588 token 的正文。BM25 的 b 参数就是为长度归一化设计的：
// 文档越长，分母里的长度项越大，短文档不再无条件占优。
//
// 参数用 BM25 的通用默认值（k1=1.2, b=0.75），不自行调参——
// 审计明确要求「必须先用 GT 做 A/B，不能凭直觉调参」。

export const BM25_K1 = 1.2;
export const BM25_B = 0.75;
export const RRF_K = 60;

// BM25 单文档分数（对查询词项求和）：
//   score(d) = Σ_{t∈q} idf(t) * (tf * (k1+1)) / (tf + k1 * (1 - b + b * dl/avgdl))
//
// idf 与 TF-IDF 侧保持同一形式 log((N+1)/(df+1))+1：
// 这样 A/B 的唯一变量是「tf 饱和 + 长度归一」，不是 idf 口径。
// 否则分数一变就分不清是长度归一带来的还是 idf 换公式带来的。
//
// corpus 结构（由 vector-rank.mjs 的 loadCorpus 产出）：
//   { N: 有效文档数, df: Map<词项, 文档频率>, cands: [{path, kind, tf, len}], avgdl: 平均长度 }
// weight：记忆权重分层（项目记忆 ×3 / 全局记忆 ×0.2），与 TF-IDF 侧保持一致；
//        必须在排序前乘，否则两套排名对记忆的待遇不同，RRF 融合会失真。
export function bm25Scores(corpus, qTf, { k1 = BM25_K1, b = BM25_B, weight = null } = {}) {
  const { N, df, cands, avgdl } = corpus;
  // 全库无 token 时 avgdl 为 0，除以 0 会得到 Infinity/NaN；用 1 兜底（此时也没有候选）
  const avg = avgdl > 0 ? avgdl : 1;
  const scored = [];
  for (const d of cands) {
    let s = 0;
    for (const t of qTf.keys()) {
      const c = d.tf.get(t);
      if (!c) continue;
      const idf = Math.log((N + 1) / ((df.get(t) || 0) + 1)) + 1;
      // 长度归一化项：dl/avgdl 越大分母越大、分数越低（b=0 退化为不做归一）
      const denom = c + k1 * (1 - b + (b * d.len) / avg);
      s += (idf * (c * (k1 + 1))) / denom;
    }
    if (!(s > 0)) continue;
    scored.push({ path: d.path, kind: d.kind, score: weight ? s * weight(d.path) : s });
  }
  scored.sort((x, y) => y.score - x.score);
  return scored;
}

// RRF（Reciprocal Rank Fusion）：score(d) = Σ 1 / (k + rank_i(d))，k = 60
//
// 为什么用 RRF 而不是分数相加：两套分数的量纲根本不可比——
// TF-IDF 余弦在 [0,1] 且被记忆权重 ×3 撑破值域（审计 P1-4），BM25 无上界。
// RRF 只用排名，天然免疫量纲差异与语料规模漂移（审计 §6.6 第 2 条）。
// 两套都命中的文档必然拿到两项之和，因此分数严格高于只被单套命中的同排名文档。
export function rrfFuse(listA, listB, k = RRF_K) {
  const acc = new Map();
  const add = (list) => {
    for (let i = 0; i < list.length; i++) {
      const h = list[i];
      const inc = 1 / (k + i + 1);
      const cur = acc.get(h.path);
      if (cur) cur.score += inc;
      else acc.set(h.path, { path: h.path, kind: h.kind, score: inc });
    }
  };
  add(listA);
  add(listB);
  // Array.prototype.sort 是稳定排序：同分时保持「先出现在 listA」的顺序
  return [...acc.values()].sort((x, y) => y.score - x.score);
}
