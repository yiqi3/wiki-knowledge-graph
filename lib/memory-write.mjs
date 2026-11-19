// lib/memory-write.mjs —— 记忆写入规划：PROJECT / GLOBAL 两条通道 + 同主题合并
//
// 全部是纯函数：输入「原文 + 新结论 + 依据 + 判定器」，输出「新文本或裁决请求」，
// 不碰磁盘（落盘由 lib/tools/memory.mjs 调 atomicWrite）。
// 这样同一套规则能被单测直接覆盖，也不会出现"写一半失败留下坏文件"。
//
// 判定语义（工具不替智能体裁决）：
//   旧依据全部消失 -> 直接替换，不留墓碑
//   依据仍在但已变/未声明哈希 -> 返回 NEEDS_REVIEW，交回调用方读代码裁决
//   同一结论重复写入 -> 幂等，只刷新日期
import path from "path";
import {
  splitSections, parseConclusions, parseSourceFiles, assessSection,
} from "./memory-expiry.mjs";
import {
  normalizeTopic, mergeSameTopic, findSectionStart, sectionAt, replaceSection, sectionEnd,
} from "./memory-topic.mjs";
import { parseGlobalSection } from "./memory.mjs";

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

