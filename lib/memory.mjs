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
// 写入与合并已拆到独立模块（各自 ≤200 行）；此处转发导出，保持既有引用不变。
//
// 注意：必须先 import 再 export，不能只写 `export { x } from "..."`。
// 后者是**重导出**，只把名字转发给外部，**不会在本模块作用域内建立绑定**——
// 而 readMemory 内部要用 normalizeTopic，于是运行时 ReferenceError。
// 实测故障：kb_memory_read 带 topic 参数时抛「normalizeTopic is not defined」，
// 不带 topic 的调用走不到那行，所以一直没暴露。测试也只覆盖了写入路径，
// 读取路径的 topic 分支此前无测试覆盖。
import { normalizeTopic, makeSourceValidator, mergeSameTopic } from "./memory-topic.mjs";
export { normalizeTopic, makeSourceValidator, mergeSameTopic };
export { planProjectWrite, planGlobalWrite } from "./memory-write.mjs";
export { planMerge } from "./memory-merge.mjs";
import { getMemoryDir } from "./paths.mjs";

// 用户级记忆目录（仓库外），与 vector.js 的 GLOBAL_MEMORY_DIR 同源
export const GLOBAL_MEMORY_DIR = process.env.WIKI_MEMORY_DIR || "/root/wiki-memory";

// ---------- 路径与文本工具 ----------
// ---------- 读取（分层） ----------

export function memoryFiles(targetPath, scope) {
  const files = {};
  if (scope === "project" || scope === "all") files.project = path.join(getMemoryDir(targetPath), "PROJECT.md");
  if (scope === "global" || scope === "all") files.global = path.join(GLOBAL_MEMORY_DIR, "GLOBAL.md");
  return files;
}

// 目录层最多回多少条。20 条 × 约 60 token/条 ≈ 1200 token，
// 已经是会话开场能接受的量级；再多就会挤占真正的任务上下文。
const MAX_INDEX_ENTRIES = 20;

// 按「最近更新优先」取头部，无更新日期的排最后（老条目更可能已失效）。
// 排序必须稳定：同日期按原顺序，避免每次返回顺序抖动让调用方误以为内容变了。
function capIndex(entries) {
  if (entries.length <= MAX_INDEX_ENTRIES) return { entries, hidden: 0 };
  const sorted = entries
    .map((e, i) => ({ e, i }))
    .sort((a, b) => {
      const da = a.e.updated || "";
      const db = b.e.updated || "";
      if (da !== db) return db.localeCompare(da);
      return a.i - b.i;
    })
    .map((x) => x.e);
  return { entries: sorted.slice(0, MAX_INDEX_ENTRIES), hidden: entries.length - MAX_INDEX_ENTRIES };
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
  // topic 命中情况的收集：**不能命中一个 scope 就 return**。
  // 实测故障：scope 默认是 "all"（同时读 PROJECT.md 与 GLOBAL.md），
  // 主题只在 PROJECT.md 里时，遍历到 GLOBAL.md 未命中就 return 失败，
  // 把前面已经命中的结果整个丢弃——于是「主题明明存在却报未找到」。
  // 正确语义：任一 scope 命中即成功；只有**所有** scope 都未命中才报错。
  const topicHits = {};
  const missDetails = [];
  for (const [scene, file] of Object.entries(files)) {
    let text = null;
    try { text = await fs.readFile(file, "utf8"); } catch (e) { text = null; }
    if (text === null) { out[scene] = null; continue; }
    const secs = splitSections(text);
    // 层1：目录。
    // 容量治理：记忆只追加不淘汰，会话开始读全目录会随项目使用时间线性膨胀
    // （每条结论永久占位，用一年后可能几十条，每次会话开头固定烧掉几千 token）。
    // 这里只回最近更新的前 MAX_INDEX_ENTRIES 条，其余如实告知总数——
    // 「给头部 + 说明还有多少」而不是静默截断，调用方才知道去查完整清单。
    if (!query) {
      const all = secs.map((s) => indexEntryOf(s, scene));
      const capped = capIndex(all);
      out[scene] = capped.entries;
      if (capped.hidden > 0) {
        if (!out.truncated) out.truncated = {};
        out.truncated[scene] = { hidden: capped.hidden, total: all.length };
      }
      continue;
    }

    const q = String(query).toLowerCase();
    const hits = secs.filter((s) => s.body.toLowerCase().includes(q)
      || (topic && normalizeTopic(s.topic) === normalizeTopic(String(topic))));
    if (topic) {
      const picked = hits.filter((s) => normalizeTopic(s.topic) === normalizeTopic(String(topic)));
      if (!picked.length) {
        // 本 scope 未命中：记录下来继续找下一个 scope，不中断
        missDetails.push(...hits.map((s) => s.topic));
        out[scene] = [];
        continue;
      }
      topicHits[scene] = picked;
      out[scene] = picked.map((s) => ({ ...indexEntryOf(s, scene), body: s.body }));
    } else if (full) {
      out[scene] = hits.map((s) => ({ ...indexEntryOf(s, scene), body: s.body }));
    } else {
      out[scene] = hits.map((s) => indexEntryOf(s, scene));
    }
  }
  // 所有 scope 都没命中该主题时才失败，并给出相近主题帮助用户纠正
  if (topic && Object.keys(topicHits).length === 0) {
    const near = [...new Set(missDetails)].join(" / ");
    return { ok: false, error: `未找到主题「${topic}」${near ? "；相近: " + near : ""}` };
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
