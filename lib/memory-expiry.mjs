// lib/memory-expiry.mjs —— 「过期的结论要么改成最新的，要么直接清掉」
//
// 背景（砸实的设计缺陷）：
//   旧 kb_memory_write 简单通道一旦检测到新旧结论字面相似度低，就写一行
//   「- **已废弃**：~~旧结论~~（日期 被新结论替换）」当墓碑。这等于：
//   ① 不判断新结论对不对，谁后写谁算数；② 过期信息不从记忆里消失，只加个标注，
//   下次检索还得读一遍；③ 旧结论依据没变时也会被覆盖，真结论被误杀。
//
// 本模块做三件事，全部纯文本、不碰磁盘（文件内容由调用方读好后传入）：
//   1. parseSections / serializeSections：记忆段落的**唯一格式契约**
//      —— 每条结论是一个「## <主题>」条目块，块内是
//         - **结论**：…
//         - **依据**：…（可选）
//         - **文件**：path[#sha256=xxxx]（可选，每行一个）
//         - **标签**：a, b（可选）
//         - **更新**：YYYY-MM-DD
//         写入侧（lib/memory.mjs）只调用 serialize 拼文本，读取侧只调用 parse 解文本，
//         不各自手搓字符串——旧逻辑「在顶部写旧结论、尾部追加新节」正是手搓出的漂移。
//   2. assess：按依据文件是否还存在判定单条是否过期。
//         valid / changed / missing 由调用方注入（文件系统 I/O 在调用方）。
//         #sha256 声明的哈希与文件实际哈希不符 → changed，这是 #3 的修复点。
//   3. 记忆按 domain 分片（#5 的修复点）：每条记忆落到一个域文件，
//      会话开始只加载「域目录 + 每域最近 N 条」，不再整份灌入。
import path from "node:path";
import { createHash } from "node:crypto";
import { normIndexKey } from "./source-set.mjs";

// 条目块分隔：'## 主题'（二级标题，一个条目块）
const HEADING_RE = /^## ([^#].*)$/gmu;
const ENTRY_RE = /^[*-]\s+\*\*([^*]+)\*\*[：:]\s*(.*)$/u;
const HASH_RE = /#sha256=([0-9a-f]{6,64})/i;
const KNOWN_KEYS = new Set(["结论", "要点", "依据", "文件", "标签", "更新"]);

// 格式契约：记忆条目里可出现的字段行（读写两侧共用，勿各自另写正则）
export const MEMORY_FORMAT = {
  updatedLine: /^[*-]\s+\*\*更新\*\*[：:]\s*(\d{4}-\d{2}-\d{2})/mu,
  projectLine: /^[*-]\s+\*\*项目\*\*[：:]\s*(.+)$/gmu,
};

// ---------- 最小解析 ----------

function parseEntries(body) {
  const entries = [];
  const fresh = () => ({ conclusions: [], basis: null, files: [], tags: [], updated: null, raw: [], written: false });
  let cur = null;
  let inFence = false;
  for (const raw of String(body || "").split("\n")) {
    const line = raw.trimEnd();
    // 围栏代码块内不解析字段（正文里可能贴示例）
    if (/^\s*```/.test(line)) { inFence = !inFence; if (cur) cur.raw.push(line); continue; }
    if (inFence) { if (cur) cur.raw.push(line); continue; }
    if (!line.trim()) continue;
    const m = line.match(ENTRY_RE);
    if (!m) { if (cur) cur.raw.push(line); continue; }
    const [, key, value] = m;
    if (!KNOWN_KEYS.has(key)) { if (cur) cur.raw.push(line); continue; }
    // 已写过结论的块再遇「结论」→ 是新条目（一主题可有多条并存）
    if (!cur || (cur.written && (key === "结论" || key === "要点"))) {
      cur = fresh();
      entries.push(cur);
    }
    if (key === "结论" || key === "要点") { cur.conclusions.push(value.trim()); cur.written = true; }
    else if (key === "依据") cur.basis = value.trim();
    else if (key === "文件") cur.files.push(value.trim());
    else if (key === "标签") cur.tags.push(...value.split(/[,，]/).map((x) => x.trim()).filter(Boolean));
    else if (key === "更新") { const d = value.match(/\d{4}-\d{2}-\d{2}/); cur.updated = d ? d[0] : null; }
  }
  return entries;
}

// ---------- 格式契约（唯一） ----------

/**
 * 把记忆 Markdown 切成节：[{ topic, start, end, body }]
 * - 只在 '## ' 处切分；'### ' 及更深属于正文
 * - body 去掉节尾空行，保证重建时不会把回车跑到下一节标题前
 */
export function splitSections(text) {
  const raw = String(text || "");
  if (!raw.trim()) return [];
  const re = new RegExp(HEADING_RE.source, "gmu");
  const starts = [];
  let m;
  while ((m = re.exec(raw)) !== null) starts.push({ topic: m[1].trim(), index: m.index });
  return starts.map((s, i) => {
    const end = i + 1 < starts.length ? starts[i + 1].index : raw.length;
    return { topic: s.topic, start: s.index, end, body: raw.slice(s.index, end).replace(/\s+$/, "") };
  });
}

/** 序列化：节标题 + 块内条目，节与节间空一行 */
export function serializeSections(sections) {
  return sections.map((s) => `${s.heading}\n${s.body}`.trimEnd()).join("\n\n") + "\n";
}

// ---------- 依据文件 ----------

/**
 * 解析一节的「文件」声明：返回 [{ path, sha256 }]
 * 兼容路径内出现空格；每个文件一行。
 */
export function parseSourceFiles(sectionBody) {
  return parseEntries(sectionBody)
    .flatMap((e) => e.files)
    .map((v) => {
      const m = v.match(HASH_RE);
      // 归一化口径与索引键、卡片引用一致（normIndexKey）
      const p = normIndexKey(v.replace(HASH_RE, "").trim());
      return { path: p, sha256: m ? m[1].toLowerCase() : null };
    })
    .filter((x) => x.path);
}

/** 解析一节里的结论/要点（用于冲突比较与提示） */
export function parseConclusions(sectionBody) {
  return parseEntries(sectionBody).flatMap((e) => e.conclusions);
}

export function fileHash(buf) {
  return createHash("sha256").update(buf).digest("hex");
}

/**
 * 判断一节是否过期（判定对象 = 旧条目自己的依据文件）。
 *   validity(relPath, declaredSha256) 由调用方注入，返回 "valid" | "changed" | "missing"
 *   返回 { status, files, stale, reason }
 *     status: "missing-all" 旧依据全没了，可替换 | "partial" 只失效一部分，不可判 | "unknown" 无依据
 *     stale : 仅 missing-all 为 true，调用方才可直接替换/删除
 */
export function assessSection(sectionBody, validity) {
  const files = parseSourceFiles(sectionBody);
  if (files.length === 0) return { status: "unknown", files: [], stale: false, reason: "未声明依据文件" };
  // 把声明的 hash弹 一并交给调用方：调用方能做内容级比对（#3），只拿到路径就退化为存在性判断
  const verdicts = files.map((f) => ({ file: f.path, declared: f.sha256, v: validity(f.path, f.sha256) }));
  if (verdicts.every((x) => x.v === "missing")) {
    return { status: "missing-all", files: verdicts, stale: true, reason: "依据文件全部不存在" };
  }
  // 声明了 hash 但文件内容已对不上，也按「旧结论可能被推翻」处理：交给调用方裁决，
  // 不能因此自动删除旧结论（改了实现不等于结论错了）
  return { status: "partial", files: verdicts, stale: false, reason: "依据文件部分/全部仍存在" };
}

// 记忆按 domain 分片（#5）：每条结论落到 wiki/memory/domains/<domain>.md，
// 会话开始只需读各域的「最近 N 条」，不必整份 PROJECT.md 灌进上下文。
// domain 由调用方给；没给则从 topic 推断（中英文关键词），推断不出归 misc。
const DOMAIN_RULES = [
  ["build", /构建|打包|编译|build|vite|webpack|rollup|esbuild|babel|tsc|pnpm|npm|yarn/i],
  ["test", /\u6d4b\u8bd5|单元|集成|e2e|test|vitest|jest|mocha|coverage/i],
  ["deploy", /部署|发布|上线|运维|系统d|systemd|docker|k8s|kubernetes|nginx|pm2|ci|cd|端口|服务/i],
  ["ui", /界面|样式|主题|颜色|弹窗|导航|按钮|表格|ui|css|scss|tailwind|字体|布局/i],
  ["data", /数据|库|sql|sqlite|mysql|postgres|索引|迁移|schema|缓存|表/i],
  ["api", /接口|路由|请求|响应|api|rest|graphql|http|webhook|鉴权|token/i],
  ["process", /流程|规范|约定|习惯|协作|评审|提交|分支|git|文档|注释|记忆|知识库/i],
];

export function inferDomain(topic) {
  const t = String(topic || "");
  for (const [domain, re] of DOMAIN_RULES) if (re.test(t)) return domain;
  return "misc";
}

// ---------- 目录条目（读侧展示用） ----------

export function sectionUpdated(body) {
  const m = String(body || "").match(MEMORY_FORMAT.updatedLine);
  return m ? m[1] : null;
}

export function sectionSummary(body, maxChars = 80) {
  const hits = parseConclusions(body);
  if (!hits.length) return "";
  return hits[0].length > maxChars ? hits[0].slice(0, maxChars) + "…" : hits[0];
}

export function sectionProjects(body) {
  const set = new Set();
  const re = new RegExp(MEMORY_FORMAT.projectLine.source, "gmu");
  let m;
  while ((m = re.exec(String(body || ""))) !== null) set.add(m[1].trim());
  return [...set];
}

/** 从「路径#sha256=xxx」里取出声明的 hash；未声明返回 null */
export function hashOfSource(raw) {
  const m = String(raw || "").match(HASH_RE);
  return m ? m[1].toLowerCase() : null;
}

/** 域分片文件路径（相对仓库根）：wiki/memory/domains/<domain>.md */
export function domainPath(domain) {
  return path.join("wiki", "memory", "domains", `${domain}.md`);
}
