// lib/vector-text.mjs —— 检索用的文本处理：分词与词频
//
// 为什么单独拆：分词是「文本 → 词项」的纯函数，与索引存储、打分排序无关；
// 拆出来让 vector.js 只保留索引维护与检索打分两条流程。
// 分词规则：CJK 段按单字 + 二元组（中文无空格，单字+二元组已够召回），
// ASCII 段按单词（下划线保留，便于命中 snake_case 标识符）。

// FNV-1a 哈希：保留给哈希向量特征（当前主流程用 TF-IDF，未参与打分）
export function fnv1a(str) {
  let h = 0x811c9dc5;
  for (let i = 0; i < str.length; i++) {
    h ^= str.charCodeAt(i);
    h = Math.imul(h, 0x01000193);
  }
  return h >>> 0;
}

export function tokenize(text) {
  const norm = text.toLowerCase();
  const tokens = [];
  const cjkSegs = norm.match(/[\u4e00-\u9fff]+/g) || [];
  for (const seg of cjkSegs) {
    for (const ch of seg) tokens.push(ch);
    for (let i = 0; i < seg.length - 1; i++) tokens.push(seg.slice(i, i + 2));
  }
  const words = norm.match(/[a-z0-9_]{2,}/g) || [];
  tokens.push(...words);
  return tokens;
}

// 词项 → 词频
export function termFreq(tokens) {
  const tf = new Map();
  for (const t of tokens) tf.set(t, (tf.get(t) || 0) + 1);
  return tf;
}
