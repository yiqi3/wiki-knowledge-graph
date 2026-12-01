// lib/prepare/text-extract.mjs —— 从任务描述里抽取关键词与路径
//
// 从 candidates.mjs 拆出（原文件 253 行超 240 死线）。拆的边界是「文本 → 特征」：
// 本文件只做纯字符串处理，不碰文件系统、不碰索引、不碰预算，因此可独立测试。
//
// 为什么不复用 vector 的 tokenize：
// 那个产出中文单字+二元组（用于 TF-IDF 打分是对的），但用于「标题精确匹配」
// 会把「配置」切成「配/置/配置」产生大量伪命中。两套分词，用途不同，不合并。

// 停用词：任务描述里的高频虚词，命中它们不构成「关键词证据」。
// 项目固定一份，不引入第三方停用词表（那些面向通用中文语料，含大量与代码无关的词）。
const STOP_WORDS = new Set([
  "如何", "怎么", "为什么", "是否", "请", "帮我", "需要", "修改", "实现", "一个", "这个", "那个",
  "我们", "你们", "他们", "可以", "应该", "什么", "哪里", "怎样", "关于", "以及", "并且", "或者",
  "如果", "但是", "因为", "所以", "现在", "然后", "还是", "这样", "那样", "一些", "这些",
]);

// 从 task 文本抽关键词。为什么不复用 vector 的 tokenize：
// 那个产出中文单字+二元组（用于 TF-IDF 打分是对的），但用于「标题精确匹配」
// 会把「配置」切成「配/置/配置」产生大量伪命中。两套分词，用途不同，不合并。
export function extractKeywords(task) {
  const s = String(task || "");
  const ascii = (s.match(/[a-zA-Z0-9_./-]{3,}/g) || []).map((t) => t.toLowerCase());
  // 中文不能直接 {2,6} 贪婪匹配——「这个配置系统的实现」会被整段吞成一个 token，
  // 于是「配置系统」永远抽不出来。改为按 2~4 字滑动窗口切，再过滤停用词。
  // 词元偏多不影响正确性：L3-a 用的是「包含」匹配，多切出的子串只是多几条候选线索。
  const cjk = [];
  for (const seg of (s.match(/[\u4e00-\u9fff]+/g) || [])) {
    if (seg.length < 2) continue;
    for (let n = 2; n <= Math.min(4, seg.length); n++) {
      for (let i = 0; i + n <= seg.length; i++) {
        const t = seg.slice(i, i + n);
        if (!STOP_WORDS.has(t)) cjk.push(t);
      }
    }
  }
  return [...new Set([...ascii, ...cjk])];
}

// 从 task 文本抽形似路径的 token（L1 的触发条件之一）。
// 只认「含 / 或 .」的 ASCII 串，避免把普通英文单词当路径——猜错路径会引入
// 假确定性，比没有更糟（§2.2：不猜测路径）。
export function extractPaths(task) {
  const s = String(task || "");
  return [...new Set((s.match(/[a-zA-Z0-9_.-]+\/[a-zA-Z0-9_./-]*|[a-zA-Z0-9_-]+\.[a-z]{1,4}\b/g) || [])
    .map((p) => p.replace(/[.,;:]$/, ""))
    .filter((p) => p.length >= 4))];
}
