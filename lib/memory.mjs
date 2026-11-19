// lib/memory.mjs —— 长期记忆：分层读取 + 依据文件驱动的过期判定 + 精确写入
//
// 设计两条线：
//   读：分层（层1 目录 / 层2 命中条目 / 层3 正文），会话开始只拿目录，不灌全文。
//   写：不靠字面相似度猜"结论变了"，只问一个客观问题——旧条目声明的依据文件还在不在。
//       - 全部不在了   -> 旧结论已无代码支撑：直接替换，不留任何"已废弃"标记
//       - 旧条目没声明 -> 无法客观判定：不写盘，返回 NEEDS_REVIEW，由持有代码上下文的一方走 edits
//       - 仍有文件在   -> 陈旧 ≠ 错误：并存追加并标注冲突，等人工裁决
//
// 条目格式（与 lib/memory-expiry.mjs 的解析契约一致）：
//   ## 主题
//   - **结论**：一句话结论
//   - **文件**：src/a.js      ← 依据文件，过期判定的唯一证据（一行一个）
//   - **更新**：2026-11-16
import fs from "fs/promises";
import fsSync from "node:fs";
import path from "path";
import {
  splitSections, parseConclusions, parseSourceFiles, assessSection, hashOfSource, fileHash,
  sectionUpdated, sectionSummary, sectionProjects, inferDomain,
} from "./memory-expiry.mjs";
// 转出：server.mjs 与测试都从本模块取记忆能力，不直接依赖内部实现文件
export { inferDomain, domainPath } from "./memory-expiry.mjs";
import { getMemoryDir } from "./paths.mjs";

// 用户级记忆目录（仓库外），与 vector.js 的 GLOBAL_MEMORY_DIR 同源
export const GLOBAL_MEMORY_DIR = process.env.WIKI_MEMORY_DIR || "/root/wiki-memory";

// ---------- 路径与文本工具 ----------

export async function ensureDir(p) { await fs.mkdir(p, { recursive: true }); }

// 记忆 topic 归一化：全角→半角、去空白/常见标点、小写（同义异写归并到同一节）
export function normalizeTopic(topic) {
  return String(topic)
    .replace(/[\uff01-\uff5e]/g, (c) => String.fromCharCode(c.charCodeAt(0) - 0xfee0))
    .replace(/\u3000/g, " ")
    .toLowerCase()
    .replace(/[\s，。、；：！？!?.,;:""''（）()\[\]【】·…—\-_]/g, "");
}

// 同步判定依据文件是否仍存在（记忆写入是纯同步文本处理，不走 async）。
// 相对路径一律解析到 targetPath 之下，且不允许越出仓库根。
export function makeSourceValidator(targetPath) {
  const root = path.resolve(targetPath);
  return (rel, declaredSha) => {
    const clean = String(rel || "").replace(/#sha256=[0-9a-f]+$/i, "").replace(/^\.\//, "");
    const abs = path.resolve(root, clean);
    if (abs !== root && !abs.startsWith(root + path.sep)) return "missing";
    let st;
    try { st = fsSync.statSync(abs); } catch (e) { return "missing"; }
    if (!st.isFile()) return "missing";
    // #3：条目声明了 #sha256 就必须对得上，否则视为「依据已改」
    const declared = declaredSha || hashOfSource(rel);
    if (!declared) return "valid";
    try {
      return fileHash(fsSync.readFileSync(abs)) === declared ? "valid" : "changed";
    } catch (e) {
      return "missing";
    }
  };
}

// ---------- 读取（分层） ----------

export function memoryFiles(targetPath, scope) {
  const files = {};
  if (scope === "project" || scope === "all") files.project = path.join(getMemoryDir(targetPath), "PROJECT.md");
  if (scope === "global" || scope === "all") files.global = path.join(GLOBAL_MEMORY_DIR, "GLOBAL.md");
  return files;
}

function indexEntryOf(sec, scene) {
  const entry = {
    scope: scene,
    topic: sec.topic,
    updated: sectionUpdated(sec.body) || null,
    bytes: Buffer.byteLength(sec.body),
    lines: sec.body.split("\n").length,
  };
  if (scene === "global") {
    const projects = sectionProjects(sec.body);
    if (projects.length) entry.projects = projects;
  }
  const summary = sectionSummary(sec.body, 60);
  if (summary) entry.summary = summary;
  return entry;
}

// 返回 {ok:true, out} 或 {ok:false, error}
// domain 指定时只读该域分片文件；未指定时读 PROJECT.md / GLOBAL.md（老行为，兼容）
export async function readMemory(targetPath, { scope, query, topic, full, domain }) {
  const out = {};
  let files;
  if (domain) {
    files = { project: domainFilePath(targetPath, domain) };
  } else {
    files = memoryFiles(targetPath, scope);
  }
  for (const [scene, file] of Object.entries(files)) {
    let text = null;
    try { text = await fs.readFile(file, "utf8"); } catch (e) { text = null; }
    if (text === null) { out[scene] = null; continue; }
    const secs = splitSections(text);
    // 层1：目录
    if (!query) { out[scene] = secs.map((s) => indexEntryOf(s, scene)); continue; }

    const q = String(query).toLowerCase();
    const hits = secs.filter((s) => s.body.toLowerCase().includes(q)
      || (topic && normalizeTopic(s.topic) === normalizeTopic(String(topic))));
    if (topic) {
      const picked = hits.filter((s) => normalizeTopic(s.topic) === normalizeTopic(String(topic)));
      if (!picked.length) {
        const near = hits.map((s) => s.topic).join(" / ");
        return { ok: false, error: `未找到主题「${topic}」${near ? "；相近: " + near : ""}` };
      }
      out[scene] = picked.map((s) => ({ ...indexEntryOf(s, scene), body: s.body }));
    } else if (full) {
      out[scene] = hits.map((s) => ({ ...indexEntryOf(s, scene), body: s.body }));
    } else {
      out[scene] = hits.map((s) => indexEntryOf(s, scene));
    }
  }
  return { ok: true, out };
}

// ---------- GLOBAL 多项目命名空间的分节解析（写入侧用） ----------
// GLOBAL.md 同一 topic

export function parseGlobalSection(section) {
  const entries = [];
  let cur = null;
  for (const line of section.split("\n")) {
    const startProj = line.match(/^[*-]\s*\*\*项目\*\*[：:]\s*(.*)$/);
    const startConc = line.match(/^[*-]\s*\*\*结论\*\*[：:]/);
    if (startProj) {
      cur = { project: startProj[1].trim() || "*", lines: [line], hasConclusion: false };
      entries.push(cur);
    } else if (startConc) {
      if (cur && !cur.hasConclusion) {
        cur.lines.push(line);
        cur.hasConclusion = true;
      } else {
        cur = { project: "*", lines: [line], hasConclusion: true };
        entries.push(cur);
      }
    } else if (cur) {
      cur.lines.push(line);
    }
  }
  return { raw: section, entries };
}

// 同名 topic 去重：多节合并成一节（保留第一处位置，正文依次拼接，标题只留一个）。
// 只合并、不删结论行——删行必须走 edits。
export function mergeSameTopic(text, topic) {
  const key = normalizeTopic(topic);
  const secs = splitSections(text);
  const hit = secs.filter((s) => normalizeTopic(s.topic) === key);
  if (hit.length <= 1) return text;
  const bodies = hit.map((s) => s.body.split("\n").slice(1).join("\n").trim()).filter(Boolean);
  const merged = `## ${hit[0].topic}\n${bodies.join("\n\n")}\n\n`;
  let out = "";
  let cur = 0;
  let done = false;
  for (const s of hit) {
    out += text.slice(cur, s.start);
    out += done ? "" : merged;
    done = true;
    cur = s.end;
  }
  return out + text.slice(cur);
}

// ---------- 写入（简单通道：topic + conclusion） ----------
//
// 返回 { ok:true, text, note } 或 { ok:false, error:"NEEDS_REVIEW", review }。
// 写入路径是纯函数：只依赖「原文 + 新结论 + 依据列表 + 判定器」，便于单测锁死。
// validity(relPath) 由调用方注入（server 用 makeSourceValidator）。

// PROJECT.md：单条目、无项目字段
export function planProjectWrite(content, { topic, conclusion, basis, sources, today, validity }) {
  const norm = normalizeTopic(topic);
  const lines = String(content || "").split("\n");
  const start = findSectionStart(lines, norm);
  const fileLines = sources.map((f) => `- **文件**：${f}\n`).join("");
  const newEntry = `## ${topic}\n- **结论**：${conclusion}\n${basis ? `- **依据**：${basis}\n` : ""}${fileLines}- **更新**：${today}\n`;

  if (start < 0) {
    const text = String(content || "").trimEnd();
    return { ok: true, note: "", text: text + (text ? "\n\n" : "") + newEntry };
  }

  const oldSection = sectionAt(lines, start);
  const verdict = assessSection(oldSection, validity);
  if (verdict.stale) {
    return {
      ok: true,
      text: replaceSection(lines, start, oldSection, newEntry),
      note: `旧条目的依据文件已全部不存在（${verdict.files.map((f) => f.file).join(" / ")}），已直接替换、未保留废弃痕迹`,
    };
  }
  // 幂等：同一结论、同一依据集已在旧条目里 → 不重复追加，只刷新日期
  const existing = parseConclusions(oldSection);
  // 只与本节主结论（第一条）比较：冲突并存会把新结论写在引用块里，不能算作已有主结论
  const sameBody = existing[0] === conclusion
    && JSON.stringify(parseSourceFiles(oldSection).map((x) => x.path)) === JSON.stringify(sources);
  if (sameBody) {
    if (oldSection.includes(`- **更新**：${today}`)) return { ok: true, text: String(content), note: "" };
    const refreshed = oldSection.replace(/- \*\*更新\*\*[：:] .*$/mu, `- **更新**：${today}`);
    return { ok: true, text: replaceSection(lines, start, oldSection, refreshed), note: "同一结论与依据已存在，仅刷新更新时间" };
  }
  if (verdict.status === "unknown") {
    return {
      ok: false,
      error: "NEEDS_REVIEW",
      review: {
        old: parseConclusions(oldSection),
        intent: conclusion,
        sources,
        hint: "旧条目没有声明依据文件行，工具无法判断它是否过期。请读代码后二选一：仍成立 -> 用 edits 把旧结论行改成新说法；被推翻 -> 用 edits 的 replace 改掉旧结论行并补一行依据（不要新增「已废弃」标记）",
      },
    };
  }
  // 旧结论依据文件仍在、但内容无法证明没变（无 hash 声明，或声明 hash 已对不上）：
  // 工具不替智能体做取舍，也不留下"并存"污染上下文——直接拒写，把裁决交回去。
  // 智能体读代码后二选一：结论仍成立 -> edits 合并/补依据；已推翻 -> edits 改写或删除旧行。
  const shrunk = verdict.files.filter((f) => f.v === "changed");
  const reason = shrunk.length
    ? `旧结论的依据文件内容已变（${shrunk.map((f) => f.file).join(" / ")}），旧结论可能不再成立，拒绝自动并存`
    : "旧结论的依据文件仍存在，但未声明内容哈希，无法证明旧结论仍未过期";
  return {
    ok: false,
    error: "NEEDS_REVIEW",
    review: {
      old: parseConclusions(oldSection),
      oldFiles: verdict.files.map((f) => ({ file: f.file, state: f.v, declared: f.declared || null })),
      intent: conclusion,
      sources,
      hint: `${reason}。请先读代码裁决旧结论：仍成立 -> 用 edits 把该节结论改写/补全为最新一条；已被推翻 -> 用 edits 的 replace 或 delete 改掉/删掉旧结论行，再重新写入新结论。禁止让两条互相矛盾的结论并存。`,
    },
  };
}

// GLOBAL.md：多项目命名空间。同一 topic 节内按「- **项目**：<name>」分条目，
// 不同项目并存互不覆盖；未传 project 时默认用仓库目录名。
export function planGlobalWrite(content, { targetPath, topic, conclusion, basis, sources, today, project, validity }) {
  const norm = normalizeTopic(topic);
  const lines = String(content || "").split("\n");
  const start = findSectionStart(lines, norm);
  const hasProject = project !== undefined;
  const effProj = hasProject ? String(project).trim() : path.basename(targetPath);

  const parsed = start >= 0 ? parseGlobalSection(lines.slice(start).join("\n")) : null;
  const entries = parsed ? parsed.entries : [];

  // 定位目标子条目：显式 "*" 或无项目行时优先通用条目；否则按项目名精确匹配
  let targetIdx = -1;
  if (entries.length) {
    if (!hasProject || effProj === "*") {
      targetIdx = entries.findIndex((e) => e.project === "*");
    } else {
      targetIdx = entries.findIndex((e) => e.project === effProj);
    }
  }

  const newLines = [];
  if (effProj !== "*") newLines.push(`- **项目**：${effProj}`);
  newLines.push(`- **结论**：${conclusion}`);
  if (basis) newLines.push(`- **依据**：${basis}`);
  for (const f of sources) newLines.push(`- **文件**：${f}`);
  newLines.push(`- **更新**：${today}`);

  let note = "";
  const outEntries = entries.map((e) => ({ project: e.project, lines: [...e.lines] }));

  if (targetIdx >= 0) {
    // 同一项目已有同名条目：同样不替智能体并存，只按依据证据判定
    const oldText = entries[targetIdx].lines.join("\n");
    const verdict = assessSection(oldText, validity);
    if (!verdict.stale) {
      const shrunk = verdict.files.filter((f) => f.v === "changed");
      const reason = shrunk.length
        ? `旧结论的依据文件内容已变（${shrunk.map((f) => f.file).join(" / ")}），旧结论可能不再成立`
        : "旧结论的依据文件仍存在，但无法证明旧结论仍未过期";
      return {
        ok: false,
        error: "NEEDS_REVIEW",
        review: {
          project: entries[targetIdx].project,
          old: parseConclusions(oldText),
          oldFiles: verdict.files.map((f) => ({ file: f.file, state: f.v, declared: f.declared || null })),
          intent: conclusion,
          sources,
          hint: `${reason}，拒绝自动并存。请读代码裁决旧结论：仍成立 -> 用 edits 改写该条结论为最新说法；已被推翻 -> 用 edits 的 replace/delete 改掉或删掉旧结论行，再重写。禁止两条矛盾结论并存。`,
        },
      };
    }
    outEntries[targetIdx] = { project: entries[targetIdx].project, lines: newLines };
    note = `旧子条目（项目 ${entries[targetIdx].project}）的依据文件已全部不存在，已直接替换、未保留废弃痕迹`;
  } else {
    outEntries.push({ project: effProj, lines: newLines });
  }

  const newSection = `## ${topic}\n` + outEntries.map((e) => e.lines.join("\n")).join("\n\n");
  let text;
  if (start >= 0) {
    text = [...lines.slice(0, start), newSection, ...lines.slice(sectionEnd(lines, start))].join("\n");
  } else {
    const body = lines.join("\n").trimEnd();
    text = body + (body ? "\n\n" : "") + newSection + "\n";
  }
  // 收口：同名 topic 合并为一节（并存分支会把新条目接在节尾，但历史上可能已有多节）
  return { ok: true, text: mergeSameTopic(text, topic), note };
}

// 是否存在与 topic 归一化后相同的节标题行，返回该行下标；没有返回 -1
function findSectionStart(lines, norm) {
  for (let i = 0; i < lines.length; i++) {
    const m = lines[i].match(/^## (.+)$/);
    if (m && normalizeTopic(m[1]) === norm) return i;
  }
  return -1;
}

// 取 [start] 开始的一节原文（到下一个 '## ' 行之前，去掉节尾空行）
function sectionAt(lines, start) {
  let end = lines.length;
  for (let i = start + 1; i < lines.length; i++) {
    if (/^## /.test(lines[i])) { end = i; break; }
  }
  return lines.slice(start, end).join("\n").trimEnd();
}

// 用 replacement 替换 [start] 开始的那一节，返回完整文本
function replaceSection(lines, start, oldSection, replacement) {
  let end = lines.length;
  for (let i = start + 1; i < lines.length; i++) {
    if (/^## /.test(lines[i])) { end = i; break; }
  }
  return [...lines.slice(0, start), replacement, ...lines.slice(end)].join("\n");
}


// 某节（从 start 行的 '## ' 起）结束位置：下一个 '## ' 行下标，没有则末尾
function sectionEnd(lines, start) {
  for (let i = start + 1; i < lines.length; i++) {
    if (/^## /.test(lines[i])) return i;
  }
  return lines.length;
}

// ---------- 域分片（#5）：大记忆文件按域拆成小文件，按需加载 ----------
//
// 为什么：单个 PROJECT.md 会随项目无限变长，而"会话开始加载记忆"无法避免，
// 结果上下文必然随项目年龄线性膨胀。按域拆分后，一次会话只加载用得上的域。
//
// 兼容策略（不破坏历史）：
//   - PROJECT.md 保留为「主索引」，老内容不动、老代码照旧读写
//   - 新结论若指定/推断出 domain，同时落到 wiki/memory/domains/<domain>.md
//   - 读取时 domain 命中 → 读域文件（可能为空）；未命中 → 回读 PROJECT.md
//   - 域文件缺失不报错，视为"该域还没有沉淀"

export function domainFilePath(targetPath, domain) {
  return path.join(getMemoryDir(targetPath), "domains", `${domain}.md`);
}

// 从域目录生成心跳索引：每个域最近 N 条结论的标题与日期
export async function buildDomainIndex(targetPath, { limit = 5 } = {}) {
  const dir = path.join(getMemoryDir(targetPath), "domains");
  let names = [];
  try { names = (await fs.readdir(dir)).filter((f) => f.endsWith(".md")); } catch (e) { return []; }
  const index = [];
  for (const name of names.sort()) {
    const domain = name.replace(/\.md$/, "");
    let text = "";
    try { text = await fs.readFile(path.join(dir, name), "utf8"); } catch (e) { continue; }
    const secs = splitSections(text);
    const recent = secs
      .map((s) => ({ topic: s.topic, updated: sectionUpdated(s.body) }))
      .sort((a, b) => String(b.updated || "").localeCompare(String(a.updated || "")))
      .slice(0, limit);
    index.push({ domain, sections: secs.length, recent });
  }
  return index;
}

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
