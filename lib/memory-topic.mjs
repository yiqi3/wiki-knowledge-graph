// lib/memory-topic.mjs —— 记忆主题归一化与「依据文件」有效性判定
//
// 归一化为什么重要：同义异写（「配置系统」/「配置 系统」/「配置，系统！」）
// 必须落到同一节，否则同一件事会被写成多个 ## 块，正是"记忆堆积"的来源之一。
import path from "path";
import fsSync from "node:fs";
import { hashOfSource, fileHash } from "./memory-expiry.mjs";

// 全角→半角、去空白/常见标点、小写
export function normalizeTopic(topic) {
  return String(topic)
    .replace(/[\uff01-\uff5e]/g, (c) => String.fromCharCode(c.charCodeAt(0) - 0xfee0))
    .replace(/\u3000/g, " ")
    .toLowerCase()
    .replace(/[\s，。、；：！？!?.,;:""''（）()\[\]【】·…—\-_]/g, "");
}

// 同步判定依据文件是否仍存在（写入是纯同步文本处理，不走 async）。
// 相对路径解析到 targetPath 之下，且不允许越出仓库根。
// 声明了 #sha256 就做内容级比对：一致 valid、不一致 changed。
export function makeSourceValidator(targetPath) {
  const root = path.resolve(targetPath);
  return (rel, declaredSha) => {
    const clean = String(rel || "").replace(/#sha256=[0-9a-f]+$/i, "").replace(/^\.\//, "");
    const abs = path.resolve(root, clean);
    if (abs !== root && !abs.startsWith(root + path.sep)) return "missing";
    let st;
    try { st = fsSync.statSync(abs); } catch (e) { return "missing"; }
    if (!st.isFile()) return "missing";
    const declared = declaredSha || hashOfSource(rel);
    if (!declared) return "valid";
    try {
      return fileHash(fsSync.readFileSync(abs)) === declared ? "valid" : "changed";
    } catch (e) {
      return "missing";
    }
  };
}

// ---------- 节的分段与合并（写侧共用） ----------
// 这组函数只做「按 '## ' 切段、按位置替换、同名合并」的纯文本操作，
// 写入通道与合并通道都依赖它们，故与 normalizeTopic 放在同一模块。
import { splitSections } from "./memory-expiry.mjs";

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

export function findSectionStart(lines, norm) {
  for (let i = 0; i < lines.length; i++) {
    const m = lines[i].match(/^## (.+)$/);
    if (m && normalizeTopic(m[1]) === norm) return i;
  }
  return -1;
}

// 取 [start] 开始的一节原文（到下一个 '## ' 行之前，去掉节尾空行）
export function sectionAt(lines, start) {
  let end = lines.length;
  for (let i = start + 1; i < lines.length; i++) {
    if (/^## /.test(lines[i])) { end = i; break; }
  }
  return lines.slice(start, end).join("\n").trimEnd();
}

// 用 replacement 替换 [start] 开始的那一节，返回完整文本
export function replaceSection(lines, start, oldSection, replacement) {
  let end = lines.length;
  for (let i = start + 1; i < lines.length; i++) {
    if (/^## /.test(lines[i])) { end = i; break; }
  }
  return [...lines.slice(0, start), replacement, ...lines.slice(end)].join("\n");
}


// 某节（从 start 行的 '## ' 起）结束位置：下一个 '## ' 行下标，没有则末尾
export function sectionEnd(lines, start) {
  for (let i = start + 1; i < lines.length; i++) {
    if (/^## /.test(lines[i])) return i;
  }
  return lines.length;
}

