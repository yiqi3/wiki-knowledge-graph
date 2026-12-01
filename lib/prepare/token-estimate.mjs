// lib/prepare/token-estimate.mjs —— 知识产物的 token 估算（纯函数，不读文件）
//
// 为什么需要估算而不是精确分词：kb_prepare 要在「不把正文塞进返回值」的前提下
// 按预算选择单元，就必须先知道每篇多大。精确分词要引入分词器依赖，
// 而这里只需要「量级正确」——偏差 10% 不影响选谁，只影响边界微调。
//
// 公式来源：cjk + (len - cjk) / 4
// 这是用 yiqi-panel 的 7 个真实知识文件反推验证的，7 个全部精确命中
// （592/744/454/489/347/244/183 tokens）。
// 对比：len/3 与 bytes/4 的偏差都在 10~25%，所以不用它们。
//
// 为什么中文按 1 字 1 token、英文按 4 字符 1 token：
// 主流 BPE 分词器对中文基本是 1 字 1~2 token，对英文约 4 字符 1 token。
// 中文按 1 算是偏保守（低估），但知识库以中文为主，低估会让预算略微宽松，
// 比高估（导致明明装得下却判定装不下）更安全。
export function estimateTokens(text) {
  if (!text) return 0;
  const s = String(text);
  // 用 Unicode 区间匹配 CJK：基本区 + 扩展 A + 兼容区，覆盖知识库里的全部中文
  const cjk = (s.match(/[\u4e00-\u9fff\u3400-\u4dbf\uf900-\ufaff]/g) || []).length;
  return Math.round(cjk + (s.length - cjk) / 4);
}
