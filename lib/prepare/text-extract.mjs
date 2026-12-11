// lib/prepare/text-extract.mjs —— 从任务描述里抽取关键词与路径
// 只做纯字符串处理，不碰文件系统/索引/预算，因此可独立测试。
// 不复用 vector 的 tokenize：那套产出中文单字+二元组，用于标题精确匹配会产生大量伪命中。

// 停用词：任务描述里的高频虚词，命中它们不构成关键词证据。项目固定一份，不引第三方表。
const STOP_WORDS = new Set([
  "如何", "怎么", "为什么", "是否", "请", "帮我", "需要", "修改", "实现", "一个", "这个", "那个",
  "我们", "你们", "他们", "可以", "应该", "什么", "哪里", "怎样", "关于", "以及", "并且", "或者",
  "如果", "但是", "因为", "所以", "现在", "然后", "还是", "这样", "那样", "一些", "这些",
]);

export function extractKeywords(task) {
  const s = String(task || "");
  const ascii = (s.match(/[a-zA-Z0-9_./-]{3,}/g) || []).map((t) => t.toLowerCase());
  // 中文不能直接 {2,6} 贪婪匹配——整段会被吞成一个 token，「配置系统」永远抽不出来。
  // 改按 2~4 字滑窗切：L3-a 是「包含」匹配，多切出的子串只是多几条候选线索，不影响正确性。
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
// 只认含 / 或 . 的 ASCII 串：猜错路径会引入假确定性，比没有更糟。
export function extractPaths(task) {
  const s = String(task || "");
  return [...new Set((s.match(/[a-zA-Z0-9_.-]+\/[a-zA-Z0-9_./-]*|[a-zA-Z0-9_-]+\.[a-z]{1,4}\b/g) || [])
    .map((p) => p.replace(/[.,;:]$/, ""))
    .filter((p) => p.length >= 4))];
}
