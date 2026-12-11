// lib/prepare/token-estimate.mjs —— 知识产物的 token 估算（纯函数，不读文件）
// 公式 cjk + (len - cjk) / 4：中文 1 字 1 token、英文 4 字符 1 token，只求量级正确。
// 中文按 1 字算是偏保守（低估）：低估让预算略宽松，比高估（装得下却判装不下）安全。
export function estimateTokens(text) {
  if (!text) return 0;
  const s = String(text);
  // CJK 区间：基本区 + 扩展 A + 兼容区，覆盖知识库里的全部中文
  const cjk = (s.match(/[\u4e00-\u9fff\u3400-\u4dbf\uf900-\ufaff]/g) || []).length;
  return Math.round(cjk + (s.length - cjk) / 4);
}
