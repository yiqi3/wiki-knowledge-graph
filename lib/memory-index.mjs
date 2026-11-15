// lib/memory-index.mjs —— 长期记忆的「目录层」：只给标题/长度/日期，不给正文
//
// 为什么存在：
//   kb_memory_read 原来一次性返回 PROJECT.md / GLOBAL.md 全文。项目积累久了，
//   这个文件会变成几百 KB，而会话开始又是强制加载 → 上下文直接爆。
//   记忆真正需要的是「按需取用」：会话开始只要一份目录（每条约一行、几十字符），
//   命中哪个 topic 才去读哪一节正文。
//
// 本模块只解析出结构，不读正文内容做展示：
//   [{ topic, updated, bytes, lines, project }]
//   - bytes/lines：该节的体量，供调用方判断「这条值不值得整条拉进来」
//   - project：GLOBAL 里多项目命名空间中的项目集合（read 侧用）
//
// 注意：splitSections 是纯文本切分，与 server.mjs 的记忆写入格式（## 标题 + 缩进条目）一一对应；
// 写入侧格式若变，这里要同步改。格式约定集中在 MEMORY_FORMAT 一处。

// 记忆文件格式约定（单一来源，读写两侧共同遵守）
export const MEMORY_FORMAT = {
  // 节标题：'## 主题'（二级标题；### 及更深属于节内正文，不切分）
  sectionHeading: /^## (.+)$/gmu,
  // 条目行前缀：'- **结论**：' / '* **要点**：' 等
  entryBullet: /^[*-]\s+\*\*(结论|要点|依据|更新|项目)\*\*[：:]/gmu,
  // 更新日期行
  updatedLine: /^[*-]\s+\*\*更新\*\*[：:]\s*(\d{4}-\d{2}-\d{2})/mu,
  // 结论 / 要点行
  conclusionLine: /^[*-]\s+\*\*(?:结论|要点)\*\*[：:]\s*(.+)$/gmu,
  // 项目命名空间行
  projectLine: /^[*-]\s+\*\*项目\*\*[：:]\s*(.+)$/gmu,
};

// 把一份记忆文件切成节：[{ topic, start, end, body }]（start 指向 '## ' 行首）
export function splitSections(text) {
  const raw = String(text || "");
  if (!raw.trim()) return [];
  const re = new RegExp(MEMORY_FORMAT.sectionHeading.source, "gmu");
  const starts = [];
  let m;
  while ((m = re.exec(raw)) !== null) starts.push({ topic: m[1].trim(), index: m.index });
  return starts.map((s, i) => {
    const end = i + 1 < starts.length ? starts[i + 1].index : raw.length;
    // body 去掉节尾空行：节与节之间的空行不应算进"上一节"的体量，
    // 否则重建/合并后回车串到下一节标题前，markdown 结构漂移
    const body = raw.slice(s.index, end).replace(/\s+$/, "");
    return { topic: s.topic, start: s.index, end, body };
  });
}

// 从一节正文里取更新日期（- **更新**：2026-10-10）
export function sectionUpdated(body) {
  const m = String(body || "").match(MEMORY_FORMAT.updatedLine);
  return m ? m[1] : null;
}

// 从一节正文里取结论/要点摘要（目录展示用，截断到 maxChars）
export function sectionSummary(body, maxChars = 80) {
  const hits = [];
  const re = new RegExp(MEMORY_FORMAT.conclusionLine.source, "gmu");
  let m;
  while ((m = re.exec(String(body || ""))) !== null) hits.push(m[1].trim());
  if (hits.length === 0) return "";
  const joined = hits[0];
  return joined.length > maxChars ? joined.slice(0, maxChars) + "…" : joined;
}

// GLOBAL.md 里一节的「项目」归属集合（多项目命名空间，见 parseGlobalSection）
export function sectionProjects(body) {
  const set = new Set();
  const re = new RegExp(MEMORY_FORMAT.projectLine.source, "gmu");
  let m;
  while ((m = re.exec(String(body || ""))) !== null) set.add(m[1].trim());
  return [...set];
}
