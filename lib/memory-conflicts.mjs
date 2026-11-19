// lib/memory-conflicts.mjs —— 记忆「同类结论」识别：给智能体裁决提供机器可读的事实
//
// 设计边界（重要，别越界）：
//   本模块【只报告不裁决】。它不决定删谁、留谁——谁对谁错要靠读代码，
//   工具没有代码上下文，猜出来的"合并"才是真正的误导。
//   它负责把"疑似重复/矛盾的条目"找全、编号、把判定材料摆到智能体面前；
//   最终处置由智能体用 kb_memory_write 的 edits 通道精确执行，人可追溯。
//
// 判定同类：
//   ① 主题归一化后相同（同义异写：配置系统 / 配置 系统）
//   ② 结论的 CJK 二元组 + ASCII 整词 Jaccard 重合度超过阈值（同一话题换了说法）
import {
  splitSections, parseConclusions, parseSourceFiles, sectionUpdated,
} from "./memory-expiry.mjs";
import { normalizeTopic } from "./memory.mjs";

// CJK 二元组 + ASCII 整词：相似度词元集合
export function shingles(text) {
  const norm = String(text || "").toLowerCase();
  const set = new Set();
  for (const seg of norm.match(/[\u4e00-\u9fff]+/g) || []) {
    if (seg.length === 1) set.add(seg);
    for (let i = 0; i < seg.length - 1; i++) set.add(seg.slice(i, i + 2));
  }
  for (const w of norm.match(/[a-z0-9_]{2,}/g) || []) set.add("w:" + w);
  return set;
}

// Jaccard 相似度：|A∩B| / |A∪B|
export function similarity(a, b) {
  const sa = shingles(a);
  const sb = shingles(b);
  if (!sa.size || !sb.size) return 0;
  let inter = 0;
  for (const x of sa) if (sb.has(x)) inter++;
  return inter / (sa.size + sb.size - inter);
}

// 把记忆文件拆成「条目视图」：主题 / 主结论 / 更新时间 / 依据文件 / 偏移
export function toItems(content) {
  return splitSections(String(content || "")).map((s) => ({
    topic: s.topic,
    conclusion: parseConclusions(s.body)[0] || "",
    updated: sectionUpdated(s.body) || null,
    sources: parseSourceFiles(s.body).map((f) => f.path),
    start: s.start,
    end: s.end,
  }));
}
/**
 * 找出记忆文件里「疑似同类」的条目，供智能体裁决。只报告，不改文件。
 *   kind = "same-topic"          主题归一化后相同（不同措辞指向同一件事）
 *   kind = "similar-conclusion"  结论字面相似度 >= threshold
 *
 * threshold 只提示「疑似换了措辞」，不做矛盾判定：两条结论各换一个工具名时
 * Jaccard 只有 0.08~0.22，靠字面判矛盾必然漏报；真正的同类判定是主题归一化相同。
 *
 * @returns {Array<{kind: string, similarity?: number, sections: Array<object>}>}
 */
export function findMemoryConflicts(content, { threshold = 0.15, onlyTopic = null } = {}) {
  const items = toItems(content);
  const out = [];

  const groups = new Map();
  for (const it of items) {
    const k = normalizeTopic(it.topic);
    if (!groups.has(k)) groups.set(k, []);
    groups.get(k).push(it);
  }
  for (const arr of groups.values()) {
    if (arr.length > 1) out.push({ kind: "same-topic", sections: arr });
  }

  for (let i = 0; i < items.length; i++) {
    for (let j = i + 1; j < items.length; j++) {
      const sim = similarity(items[i].conclusion, items[j].conclusion);
      if (sim >= threshold) {
        out.push({ kind: "similar-conclusion", similarity: +sim.toFixed(3), sections: [items[i], items[j]] });
      }
    }
  }
  return onlyTopic ? out.filter((g) => g.sections.some((s) => s.topic.includes(onlyTopic) || onlyTopic.includes(s.topic))) : out;
}

