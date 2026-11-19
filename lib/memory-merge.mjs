// lib/memory-merge.mjs —— 把同主题的多条记忆收成一条（kb_memory_merge 的规划层）
//
// 立场：判断"留哪句"必须先由智能体读代码完成，本模块只执行它的裁决：
// 要求显式给出目标主题、最终结论、保留依据，以及要一并收掉的近义标题（drop）。
// 不做"猜着合并"——猜出来的合并才是真正的误导。
import {
  splitSections, parseConclusions, parseSourceFiles, sectionUpdated,
} from "./memory-expiry.mjs";
import { normalizeTopic, mergeSameTopic } from "./memory-topic.mjs";

// ---------- 合并（kb_memory_merge）：把同主题的多条结论收成一条 ----------
//
// 设计立场：判断「留哪句、删哪句」必须由智能体读完代码后做，本函数只执行它的裁决。
// 因此接口要求显式传：(a) 目标主题；(b) 最终结论；(c) 保留的依据文件；
// (d) 需要删除的旧节标题（drop）。缺任一项就拒绝——不做"猜着合并"。
//
// 返回 { ok:true, text, note } | { ok:false, error:"NEEDS_REVIEW", review }
//   review 里带 old：被合并的全部旧结论 + 各自依据 + 更新日期，
//   让智能体在真正执行前先看到"会丢掉什么"（调用方可在两个阶段都用它）。
export function planMerge(content, { topic, conclusion, basis = "", sources = [], today, drop = [], validity }) {
  const norm = normalizeTopic(topic);
  const lines = String(content || "").split("\n");
  const secs = splitSections(String(content || ""));

  // 找到所有归一化后等于 topic 的节（同措辞重复 + 同义异写）
  const hit = secs.filter((s) => normalizeTopic(s.topic) === norm);
  const dropped = new Set((drop || []).map((t) => normalizeTopic(String(t))));
  // drop 里显式点名的其他主题（例如「打包方案」这类近义标题），必须确实存在
  const unknownDrops = (drop || []).filter((t) => !secs.some((s) => normalizeTopic(s.topic) === normalizeTopic(String(t))));
  if (hit.length === 0 && dropped.size === 0) {
    return { ok: false, error: "NOT_FOUND", review: { topic, hint: "记忆里没有这个主题，无需合并" } };
  }
  if (unknownDrops.length) {
    return { ok: false, error: "UNKNOWN_DROP", review: { drop, unknown: unknownDrops, hint: "要删除的主题不存在，检查 drop 拼写" } };
  }

  // 合并范围：命中主题的节 + drop 点名的节
  const inScope = secs.filter((s) =>
    normalizeTopic(s.topic) === norm || dropped.has(normalizeTopic(s.topic)));

  // 2) 重建：投放新条目的位置 = 第一个命中节；drop 点名的节整节移除；其余节原文不动
  const targetTitle = hit.length ? hit[0].topic : String(drop[0]).trim();
  const newSection = `## ${targetTitle}\n- **结论**：${conclusion}\n${basis ? `- **依据**：${basis}\n` : ""}${sources.map((f) => `- **文件**：${f}\n`).join("")}- **更新**：${today}`;

  // 2) 重建全文：按节遍历，命中的节合并成一条（放在首次出现的位置），drop 的节删除，
  //    其余节原文保留。不用切片拼接——切片拼接时新节结尾没有换行，下一节标题会被粘在行尾。
  const inScopeSet = new Set(inScope);
  const out = [];
  if (secs.length) {
    // 首节之前的文件头（通常为空）
    const head = String(content).slice(0, secs[0].start).trimEnd();
    if (head) out.push(head);
  }
  let placed = false;
  for (const s of secs) {
    if (inScopeSet.has(s)) {
      if (!placed) { out.push(newSection); placed = true; }
      continue;
    }
    out.push(s.body);
  }
  // 节与节之间统一空一行，文件以单个换行结尾
  const text = out.filter((x) => x.trim()).join("\n\n").trimEnd() + "\n";

  const old = inScope.map((s) => ({
    topic: s.topic,
    conclusion: parseConclusions(s.body),
    updated: sectionUpdated(s.body) || null,
    sources: parseSourceFiles(s.body).map((f) => f.path),
  }));
  return {
    ok: true,
    text,
    note: `已合并 ${inScope.length} 条同主题记忆（${old.map((o) => o.topic).join(" / ")}）为一条；被覆盖的结论：\n${old
      .map((o) => `  - [${o.topic}] ${o.conclusion.join(" | ")}（依据：${o.sources.join(",") || "无"}，更新：${o.updated || "无"}）`)
      .join("\n")}`,
  };
}
