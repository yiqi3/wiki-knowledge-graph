// lib/impact.mjs —— 知识影响分析（任务书 1.3-B / 审计 §3.2 的 B 层）
//
// 四条分析，全部复用仓库里已实现的能力，不新造算法（审计 §2.3 的核心结论）：
//   referencing   引用关系变了 —— buildSourceMap + mapAffected（已有）
//   possibly_stale 知识可能过期 —— 时序判据（源码 mtime > 产物 mtime），对照 assessSection 的「依据失效」语义
//   orphaned      删代码后知识悬空 —— productRefs + isShellProduct（已有，本模块补「部分悬空」）
//   uncovered     新增代码缺知识 —— mappingMissing 的同一判据（findInSourceMap 查不到）
//
// ⚠ 任务书红线：结论必须有实际依据，不得仅凭文件名相似就认定过期。
// 落地为三条禁令（审计 §3.2 原文），每条结论都必须带 evidence：
//   1. 不得用文件名/目录名相似度推断知识归属；
//   2. 不得因为「产物很久没改」就标 stale —— 文档旧是常态，源码比它新才是事实；
//   3. 不得因为「变更的文件多」就批量标 stale —— 每条 stale 都要有可复现的 mtime 对比。
// 所以 possibly_stale 的 evidence 里同时给出两侧 mtime 与具体依据文件，
// 调用方可以拿 stat 复现同一个判定；没有 evidence 的条目一律不产出。
//
// 成本：只需读「本次变更命中的产物」正文（算引用集合）+ 一批 stat（mtime）。
// 不扫全库产物、不读全库源码 —— 这是 analyze 默认关闭的原因（见 lib/tools/changes.mjs）。
import fs from "fs/promises";
import path from "path";
import { collectSourceFiles, matchSource, productRefs } from "./products.mjs";
import { isCoverageSource } from "./source-set.mjs";
import { findInSourceMap } from "./prepare/candidates.mjs";
import { suggestedModuleOf, relatedCardsOf } from "./prepare/gap.mjs";

// 源码文件 → 产物：沿用 mapAffected 的后缀匹配语义（见 lib/products.mjs 的 matchSource）
function referencingOf(files, srcMap) {
  const out = [];
  for (const [src, prods] of srcMap) {
    for (const f of files) {
      if (!matchSource(src, f)) continue;
      out.push({ source: f, products: [...prods].sort() });
      break;
    }
  }
  return out;
}

// 源码「存在性」判定器：源码集合只需建一次，供悬空判定使用。
// 后缀兜底（source_files 可能只写文件名）用 basename 索引做 O(1) 判定，
// 避免对每个引用都全量扫一遍源码集合——产物多时那是 O(产物×源码) 的隐形成本。
function makeExists(srcFiles) {
  const set = new Set(srcFiles);
  const byBase = new Map();
  for (const f of srcFiles) {
    const base = f.split("/").pop();
    if (!byBase.has(base)) byBase.set(base, []);
    byBase.get(base).push(f);
  }
  return (ref) => {
    if (set.has(ref)) return true;
    // 引用是「文件名」或「部分路径」时按 basename 命中，再确认后缀关系
    const cands = byBase.get(String(ref).split("/").pop()) || [];
    return cands.some((f) => f.endsWith("/" + ref));
  };
}

// 引用命中的产物集合（本次变更牵涉到的全部产物，去重）
function touchedProducts(affected) {
  const set = new Set();
  for (const group of Object.values(affected)) {
    for (const prods of Object.values(group)) for (const p of prods) set.add(p);
  }
  return [...set].sort();
}

// 读产物正文并解析引用集合；读不到返回 null（不猜，直接跳过）
async function readRefs(targetPath, product) {
  const abs = resolveInside(targetPath, path.join("wiki", product));
  if (!abs) return null;
  try {
    return productRefs(await fs.readFile(abs, "utf8"), product);
  } catch (e) {
    return null;
  }
}

// 依据引用解析成仓库内绝对路径：产物内容是用户/AI 写入的，属于不可信输入。
// 越界引用（../../etc/passwd 之类）不参与任何判定——既防止用仓库外文件的 mtime
// 伪造「知识过期」结论，也避免把仓库外路径写进 evidence 回显给调用方。
// 越界时返回 null，调用方按「无依据」跳过。
function resolveInside(targetPath, ref) {
  const root = path.resolve(targetPath);
  const abs = path.resolve(root, String(ref || ""));
  if (abs !== root && !abs.startsWith(root + path.sep)) return null;
  return abs;
}

// possibly_stale：该产物的某个依据源码 mtime 比产物自身 mtime 新。
// evidence 取「最新的那个依据源」（审计 §6.2：多文件变化时证据要能追溯到具体源）。
// 注意：这里不做内容判断——时序只说明「源码比文档新」，是否过期要人/AI 读内容裁决。
async function possiblyStale(targetPath, products, refsByProduct, statOf) {
  const out = [];
  for (const product of products) {
    const refs = refsByProduct.get(product);
    if (!refs || refs.length === 0) continue;
    const docAbs = resolveInside(targetPath, path.join("wiki", product));
    if (!docAbs) continue;
    const knowledgeMtime = await statOf(docAbs);
    if (knowledgeMtime === null) continue;
    let best = null;
    for (const ref of refs) {
      const srcAbs = resolveInside(targetPath, ref);
      if (!srcAbs) continue;
      const sourceMtime = await statOf(srcAbs);
      if (sourceMtime === null || sourceMtime <= knowledgeMtime) continue;
      if (!best || sourceMtime > best.sourceMtime) best = { ref, sourceMtime };
    }
    if (!best) continue;
    out.push({
      product,
      evidence: {
        kind: "source_newer_than_knowledge",
        source: best.ref,
        sourceMtime: best.sourceMtime,
        knowledgeMtime,
      },
    });
  }
  return out;
}

// orphaned：产物至少一个依据已不存在，且至少还有一个存在（部分悬空）。
// 全部不存在 → shell:true（isShellProduct 的既有判据，kb_cleanup 用同一套）。
//
// 越界引用（../../etc/passwd 之类）单独归类，**不回显原文**：
// 产物内容是用户/AI 写入的不可信输入，把仓库外路径原样写进 missingSources
// 等于给了一条「读任意路径」的回显通道（实测早期版本确实回显了）。
// 调用方只需要知道「这条引用越界、不予采信」，不需要知道它指向哪。
function orphanedOf(targetPath, products, refsByProduct, exists) {
  const out = [];
  for (const product of products) {
    const refs = refsByProduct.get(product);
    if (!refs || refs.length === 0) continue;
    const inside = [];
    let outOfBound = 0;
    for (const r of refs) {
      if (resolveInside(targetPath, r)) inside.push(r);
      else outOfBound++;
    }
    const missingSources = inside.filter((r) => !exists(r));
    const stillExists = inside.filter((r) => exists(r));
    // 全部引用都越界 → 不参与悬空判定（无从判断，不臆造结论）
    if (missingSources.length === 0) continue;
    const item = { product, missingSources, stillExists, shell: stillExists.length === 0 };
    if (outOfBound > 0) item.outOfBoundRefs = outOfBound;
    out.push(item);
  }
  return out;
}

// uncovered：本次新增/变更的源码文件在 buildSourceMap 里完全查不到（含后缀兜底）。
// 判据与 kb_prepare 的 mappingMissing 完全一致（同一个 findInSourceMap），
// 否则会出现「prepare 说没映射、check_changes 说已覆盖」的矛盾。
// 注意：**不代表项目没有相关知识**，只代表没建立映射（覆盖率仅 45.7%）。
// 测试目录不进 uncovered：改测试不算「缺知识」，否则每次改测试都被要求补卡。
// 判据复用 isCoverageSource，与覆盖率分母、kb_stats 同一口径。
function uncoveredOf(files, srcMap, moduleIndex, units) {
  const out = [];
  for (const f of files) {
    if (!isCoverageSource(f)) continue;
    const prods = findInSourceMap(srcMap, f);
    if (prods && prods.size > 0) continue;
    const module = suggestedModuleOf(f, moduleIndex);
    out.push({
      source: f,
      suggestedModule: module,
      relatedCards: relatedCardsOf(module || (f.includes("/") ? f.slice(0, f.lastIndexOf("/")) : ""), units),
      evidence: { kind: "no_product_references_source", checkedAgainst: "buildSourceMap（含后缀兜底）" },
    });
  }
  return out;
}

// 主入口：输入全部来自 kb_check_changes 已加载的数据，本模块不额外扫全库
export async function analyzeImpact({
  targetPath, changed, added, removed, affected, srcMap, moduleIndex = null, units = [],
}) {
  const srcFiles = await collectSourceFiles(targetPath);
  const exists = makeExists(srcFiles);
  const statOf = async (abs) => {
    try { return (await fs.stat(abs)).mtimeMs; } catch (e) { return null; }
  };

  const products = touchedProducts(affected);
  const refsByProduct = new Map();
  for (const p of products) refsByProduct.set(p, await readRefs(targetPath, p));

  // 未覆盖只看新增 + 变更：removed 的文件已不存在，谈「缺知识」没有意义
  const liveFiles = [...new Set([...added, ...changed])];

  return {
    referencing: referencingOf([...changed, ...added, ...removed], srcMap),
    possibly_stale: await possiblyStale(targetPath, products, refsByProduct, statOf),
    orphaned: orphanedOf(targetPath, products, refsByProduct, exists),
    uncovered: uncoveredOf(liveFiles, srcMap, moduleIndex, units),
  };
}
