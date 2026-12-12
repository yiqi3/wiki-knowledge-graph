// lib/vector-codec.mjs —— 索引存储的编解码：float32 向量 + 预计算词频
//
// 向量为什么不能继续用 JSON 文本：全库解析一次 20ms，而二进制读出来就是数组；
// 这不是压缩，是换格式——二进制不需要解压，直接可用。
// 老库里的 JSON 文本向量必须继续可读：检索只读路径不得因格式升级而失效。
// 词频为什么预计算：df/avgdl 与查询无关，逐词重新计数是每次检索的纯浪费。

// 向量 → float32 BLOB（每条 512 维 = 2048 字节，JSON 文本是 10790 字节）
export function encodeVec(vec) {
  const f = new Float32Array(vec.length);
  for (let i = 0; i < vec.length; i++) f[i] = vec[i];
  return Buffer.from(f.buffer, f.byteOffset, f.byteLength);
}

// 任意存储形态 → number[]：二进制 BLOB、老库 JSON 文本、已解码的数组都要认。
// 认不出就返回 null，由调用方按「这条没有向量」降级，绝不抛错。
export function decodeVec(raw) {
  if (!raw) return null;
  if (Array.isArray(raw)) return raw.length ? raw : null;
  if (typeof raw === "string") {
    try {
      const v = JSON.parse(raw);
      return Array.isArray(v) && v.length ? v : null;
    } catch (e) { return null; }
  }
  if (raw instanceof Uint8Array) {
    const bytes = raw.byteLength - (raw.byteLength % 4);
    if (!bytes) return null;
    // 必须是视图而不是拷贝：转成普通数组等于把 JSON.parse 的开销原样搬回来
    // （实测 211×512 维：视图 0.05ms，转数组 22ms）。调用方只按下标读，兼容。
    if (raw.byteOffset % 4 === 0) return new Float32Array(raw.buffer, raw.byteOffset, bytes / 4);
    return new Float32Array(raw.buffer.slice(raw.byteOffset, raw.byteOffset + bytes));
  }
  return null;
}

// 词频 → 扁平 JSON [词, 次数, 词, 次数, ...]。
// 不用 [[词,次数],...]：实测 211 条扁平 60ms / 嵌套 88ms，嵌套多一层数组的解析开销。
// 必须保持首次出现顺序：TF-IDF 的浮点累加顺序会影响末位，换顺序会让并列时排序抖动。
export function packTf(tf) {
  const flat = new Array(tf.size * 2);
  let i = 0;
  for (const [w, c] of tf) { flat[i++] = w; flat[i++] = c; }
  return JSON.stringify(flat);
}

export function unpackTf(raw) {
  if (!raw) return null;
  try {
    const flat = JSON.parse(raw);
    if (!Array.isArray(flat) || flat.length < 2) return null;
    const tf = new Map();
    for (let i = 0; i + 1 < flat.length; i += 2) {
      if (typeof flat[i] === "string" && typeof flat[i + 1] === "number") tf.set(flat[i], flat[i + 1]);
    }
    return tf.size ? tf : null;
  } catch (e) { return null; }
}

// 文档长度 = 词频之和 = token 总数，BM25 的 avgdl 用它
export function lenOf(tf) {
  let n = 0;
  for (const c of tf.values()) n += c;
  return n;
}
