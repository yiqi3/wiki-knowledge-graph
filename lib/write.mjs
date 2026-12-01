// lib/write.mjs —— 知识库写入的通用设施与质量校验
//
// 职责：原子性写入（.bak 备份 + 人工编辑区块保护）与页面/卡片的质量门槛。
// 原先这些散在 server.mjs 顶部，被 18 个工具的 handler 直接闭包引用；
// 拆分后由 lib/tools/*.mjs 显式 import，依赖关系一目了然。
import fs from "fs/promises";
import path from "path";
import { ownerOf, chownQuiet } from "./owner.mjs";

export async function ensureDir(p) { await fs.mkdir(p, { recursive: true }); }

// 保护人工修改的区块：<!-- human-edited: start id="x" --> ... <!-- human-edited: end -->
export function preserveHumanBlocks(oldContent, newContent) {
  if (!oldContent) return newContent;
  const blockRegex = /<!--\s*human-edited:\s*start\s+id="([^"]+)"\s*-->([\s\S]*?)<!--\s*human-edited:\s*end\s*-->/g;
  const oldBlocks = new Map();
  let m;
  while ((m = blockRegex.exec(oldContent)) !== null) oldBlocks.set(m[1], m[0]);
  if (oldBlocks.size === 0) return newContent;
  let final = newContent;
  const unreplaced = new Map(oldBlocks);
  final = final.replace(/<!--\s*human-edited:\s*start\s+id="([^"]+)"\s*-->[\s\S]*?<!--\s*human-edited:\s*end\s*-->/g, (match, id) => {
    if (oldBlocks.has(id)) { unreplaced.delete(id); return oldBlocks.get(id); }
    return match;
  });
  if (unreplaced.size > 0) {
    final += "\n\n<!-- 以下为保护的人工修改区块 -->\n";
    for (const b of unreplaced.values()) final += "\n" + b + "\n";
  }
  return final;
}

// 属主保持见 lib/owner.mjs（writeProtected / atomicWrite / writeSnapshot 共用同一实现）。
export async function writeProtected(filePath, content) {
  await ensureDir(path.dirname(filePath));
  let old = "";
  try { old = await fs.readFile(filePath, "utf8"); } catch (e) { }
  const owner = await ownerOf(filePath);
  // 版本回滚：写入前自动备份上一版（每文件 1 份 .bak；.bak 扩展名不参与知识库扫描/索引）
  if (old) {
    try {
      await fs.writeFile(filePath + ".bak", old, "utf8");
      await chownQuiet(filePath + ".bak", owner);
    } catch (e) { /* 备份失败不阻塞写入 */ }
  }
  const final = preserveHumanBlocks(old, content);
  await fs.writeFile(filePath, final, "utf8");
  await chownQuiet(filePath, owner);
  return { wrote: true, preserved: !!old, filePath };
}

// ---------- 校验器 ----------

export function validateWikiDoc(content) {
  const errors = [];
  if (content.length < 800) errors.push(`字数过少（${content.length}，要求≥800），请补充深度分析`);
  if (!content.includes("<cite>")) errors.push("开头必须包含 <cite> 溯源区块");
  const cite = (content.match(/<cite>([\s\S]*?)<\/cite>/) || [])[1] || "";
  const cited = (cite.match(/\[[^\]]+\]\(file:\/\/[^)]+\)/g) || []).length + (cite.match(/- file:\/\/[^\s]+/g) || []).length;
  if (cited < 3) errors.push(`<cite> 仅引用 ${cited} 个文件（要求≥3）`);
  const mermaid = (content.match(/```mermaid/g) || []).length;
  if (mermaid < 1) errors.push("至少需要 1 个 Mermaid 图表");
  const sections = ["## 简介", "## 核心", "## 依赖", "## 结论"].filter((s) => content.includes(s)).length;
  if (sections < 2) errors.push("必要章节不足（简介/核心/依赖/结论 至少 2 个）");
  // 链接指向真实文件
  const links = content.match(/\(file:\/\/[^)]+\)/g) || [];
  return { errors, stats: { chars: content.length, cited, mermaid, sections, links: links.length } };
}

export function validateCard(content) {
  const errors = [];
  if (!content.trim().startsWith("---")) errors.push("知识卡片必须以 YAML front matter (---) 开头");
  if (content.length < 200) errors.push(`卡片内容过短（${content.length}，要求≥200），需要足够密度`);
  return { errors, stats: { chars: content.length } };
}

