// lib/memory-expiry.mjs —— 「过期的结论要么改成最新的，要么直接清掉」
//
// 背景（砸实的设计缺陷）：
//   原 kb_memory_write 简单通道一旦检测到新旧结论字面相似度低，就写一行
//   「- **已废弃**：~~旧结论~~（日期 被新结论替换）」当墓碑。这等于：
//   ① 不判断新结论对不对，谁后写谁算数；② 过期信息不从记忆里消失，只加个标注，
//   下次检索还得读一遍；③ 旧结论依据没变时也会被覆盖，真结论被误杀。
//
// 本模块把「过期判定」从字面相似度换成可直接验证的证据：
//   记忆条目用扁平子行声明依据文件（方案甲，一行一个，无需改 find 语义）：
//     - **文件**：src/config.js
//   写入同 topic 的新结论时，先收集「旧条目的依据文件 + 新条目的依据文件」（并集），
//   再交给调用方提供的 validity(relPath) 判定：
//     valid   → 文件仍存在且内容 hash 与记录一致（结论仍被代码支撑）
//     changed → 文件存在但内容 hash 变了（依据变了，旧结论可能被推翻）
//     missing → 文件不存在
//   结果处置：
//     全部 missing  → 旧结论过期，直接替换（不留墓碑）
//     无文件可判    → 不碰旧条目，返回 NEEDS_REVIEW 让调用方自己整合（走 edits）
//     其余          → 新旧结论并存（防御性：宁可两条都在，也不误杀真结论）
//
// 本模块只做纯文本判定，不读写文件；文件存在性/hash 由 server.mjs 注入，
// 便于单测（test/ 下用假的 validity 覆盖四种分支）。

// 依据文件行：'- **文件**：src/config.js'（也兼容 '* '、全角冒号、多个文件逗号/空格分隔）
const SOURCE_LINE_RE = /^[*-]\s+\*\*(?:文件|来源文件)\*\*[：:]\s*(.+)$/gmu;

// 结论 / 要点行
const CONCLUSION_LINE_RE = /^[*-]\s+\*\*(?:结论|要点)\*\*[：:]\s*(.+)$/gmu;

// 从一节正文里解析「依据文件」列表（去重、归一化：去 ./ 前缀、反斜杠转斜杠）
export function parseSourceFiles(sectionBody) {
  const out = [];
  const seen = new Set();
  const re = new RegExp(SOURCE_LINE_RE.source, "gmu");
  let m;
  while ((m = re.exec(String(sectionBody || ""))) !== null) {
    for (const raw of m[1].split(/[,，;；\s]+/)) {
      // 去掉行尾可选的 '#sha256=…' 校验标记，只留纯路径
      const f = raw.trim().replace(/#sha256=[0-9a-f]+$/i, "").replace(/^\.\//, "").replace(/\\/g, "/");
      if (f && !seen.has(f)) { seen.add(f); out.push(f); }
    }
  }
  return out;
}

// 从一节正文里解析结论/要点（用于冲突比较与提示）
export function parseConclusions(sectionBody) {
  const out = [];
  const re = new RegExp(CONCLUSION_LINE_RE.source, "gmu");
  let m;
  while ((m = re.exec(String(sectionBody || ""))) !== null) out.push(m[1].trim());
  return out;
}

// 判断一节是否过期（判定对象 = 旧条目自己的依据文件，不看新结论的依据）。
//   validity(relPath) 由调用方注入，返回 "valid" | "changed" | "missing"
//   返回 { status, files, stale, reason }
//     status: "missing-all" 旧依据全没了，可替换 | "partial" 部分没了，
//             只说明"未全部失效"，不等于"仍未过期"（陈旧≠错误，交人工裁决）
//             | "unknown" 旧条目没声明依据，不可判
//     stale : 仅 missing-all 为 true，调用方才可直接替换/删除
export function assessSection(sectionBody, validity) {
  const files = parseSourceFiles(sectionBody);
  if (files.length === 0) return { status: "unknown", files: [], stale: false, reason: "未声明依据文件" };
  const verdicts = files.map((f) => ({ file: f, v: validity(f) }));
  if (verdicts.every((x) => x.v === "missing")) {
    return { status: "missing-all", files: verdicts, stale: true, reason: "依据文件全部不存在" };
  }
  return { status: "partial", files: verdicts, stale: false, reason: "依据文件部分/全部仍存在" };
}

// 依据文件行携带哈希时（'- **文件**：a.js#sha256=abc…'）做内容级比对：
//   文件不存在 → missing；存在但 hash 不符 → changed；存在且相符 / 无 hash → valid
export function hashOfSource(raw) {
  const m = String(raw || "").match(/#sha256=([0-9a-f]{6,64})/i);
  return m ? m[1].toLowerCase() : null;
}
