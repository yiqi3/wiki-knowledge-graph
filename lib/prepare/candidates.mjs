// lib/prepare/candidates.mjs —— L1~L5 五级候选发现（设计文档 §2）
//
// 顺序即置信度：确定性信号优先，概率性信号兜底。上一级命中足够就不进下一级，
// 避免「语义兜底污染确定性结果」。
//
//    L1 已知文件路径 → buildSourceMap 确定性映射   （置信度：确定）
//    L2 已知模块     → _index.yaml 模块导航        （置信度：确定）
//    L3 明确关键词   → 标题精确匹配 + TF-IDF        （置信度：高）
//    L4 自然语言模糊 → TF-IDF 放宽（取 top-20）      （置信度：低）
//    L5 无法确定     → 返回候选领域，不假装完整召回  （置信度：无）
//
// 候选集是「追加式累加」不是「逐级替换」：L1 的确定性命中不该被 L3 的词袋结果冲掉。
// 每级追加时按 path 去重、保留最早（置信度最高）的来源。
import fs from "node:fs/promises";
import path from "node:path";
import { buildSourceMap, normRef } from "../products.mjs";
import { matchScope } from "./module-index.mjs";
import { buildCandidateDomains } from "./candidate-domains.mjs";
import { runL3, runL4 } from "./candidates-levels.mjs";
import { MAX_DEPENDS_FANOUT, GLOBAL_SCOPE_PENALTY, isGlobalScope } from "./scope-policy.mjs";
import { extractKeywords, extractPaths } from "./text-extract.mjs";
// 再导出：这两个函数是对外契约（测试从 candidates.mjs 取），
// 实现搬到 text-extract.mjs 后调用方不受影响。
export { extractKeywords, extractPaths };

// 再导出：这两个常量是对外契约（测试与其他模块从这里取），
// 实现搬到 scope-policy.mjs 后调用方不受影响。
export { MAX_DEPENDS_FANOUT, GLOBAL_SCOPE_PENALTY, isGlobalScope };

// 后缀匹配兜底：与 mapAffected 的匹配语义保持一致（导出：lib/impact.mjs 的 uncovered 判定必须同一套语义，否则两个工具自相矛盾）
export function findInSourceMap(srcMap, file) {
  const f = normRef(file);
  if (srcMap.has(f)) return srcMap.get(f);
  for (const [src, prods] of srcMap) {
    if (f.endsWith("/" + src) || src.endsWith("/" + f)) return prods;
  }
  return null;
}

// 候选去重器：首次写入者胜（保留置信度最高的来源）
function makeSink() {
  const seen = new Map();
  const trace = [];
  return {
    push(cand, level) {
      if (!cand || !cand.path) return false;
      if (seen.has(cand.path)) return false;
      seen.set(cand.path, { ...cand, level });
      return true;
    },
    mark(level, n) { trace.push({ level, added: n }); },
    get size() { return seen.size; },
    get list() { return [...seen.values()]; },
    trace,
  };
}

// 停止判据：用「预算的倍数」而不是绝对阈值。
// 每一级都有 IO 成本，停得早 = 快，停得晚 = 全。
// 用预算本身作停止线，与 §4.3 的结论一致：绝对阈值会随语料规模失效。
function shouldStop(sink, budget) {
  if (sink.size >= budget.maxItems * 3) return true;
  const used = sink.list.reduce((s, u) => s + (u.tokens || 0), 0);
  return used >= budget.maxTokens * 2;
}

// L1：已知文件路径 → buildSourceMap 确定性映射
// 返回 mappingMissing：有文件但查不到映射——这是 mapping_missing 的唯一判定点，
// 绝不能和 not_found 混淆（覆盖率仅 45.7%，混淆会让 agent 以为项目没这方面知识）。
//
// 关于「scope 一致性降权」：source_files 命中只证明「这篇文档引用过该文件」，
// 不证明「这篇文档讲的就是该文件所在模块」。实测反例：
// 「第三方登录接入」的 source_files 含 internal/config/config.go（它要读配置项），
// 但它的 scope 是 internal/authplatform/**，主体讲 OAuth/HMAC 与绑定校验。
// 若与具体模块文档同等看待，744t 的它会挤掉配置系统自己的概述(489)/架构(347)。
// 因此：卡片有自己的 scope 且 scope 不覆盖目标文件时降权——但**不排除**，
// 因为 source_files 仍是真证据，只是「讲的可能不是这件事」。
const SCOPE_MISMATCH_PENALTY = 0.5;

async function runL1(targetPath, files, sink, unitByPath) {
  const mappingMissing = [];
  if (files.length === 0) return { mappingMissing };
  let srcMap;
  try { srcMap = await buildSourceMap(targetPath); } catch (e) { return { mappingMissing }; }
  let added = 0;
  for (const f of files) {
    const prods = findInSourceMap(srcMap, f);
    if (!prods || prods.size === 0) {
      mappingMissing.push(normRef(f));
      continue;
    }
    for (const p of prods) {
      const u = unitByPath.get(p);
      // 卡片有具体 scope 但该 scope 不覆盖目标文件 → 主体讲的可能是别的事
      const mismatched = u && u.kind === "card"
        && Array.isArray(u.scope) && u.scope.length > 0
        && !isGlobalScope(u.scope)
        && !matchScope(u.scope, f);
      const score = mismatched ? SCOPE_MISMATCH_PENALTY : 1.0;
      const why = mismatched
        ? "source_files 提到 " + normRef(f) + "，但其 scope 不覆盖该文件（可能只作配置引用）"
        : "source_files 命中 " + normRef(f);
      if (sink.push({ path: p, score, why }, "L1")) added++;
    }
  }
  sink.mark("L1", added);
  return { mappingMissing };
}

// L2：已知模块 → 模块导航（scope 覆盖的卡片 + depends_on 1 跳）
// 返回 notCovered：命中模块但该模块下无卡片的模块名（用于 gap 的领域缺口提示）
async function runL2(moduleIndex, units, files, keywords, sink, allFiles, existingFiles) {
  const hitModules = new Set();
  // N1 文件反推：文件路径落在模块 scope 内
  for (const [name, mod] of moduleIndex.modules) {
    if (files.some((f) => matchScope(mod.scope, f))) hitModules.add(name);
  }
  // N3/N4 标题与 scope 片段匹配 task 关键词
  for (const [name, mod] of moduleIndex.modules) {
    const hay = [name, mod.title, ...mod.scope].join(" ").toLowerCase();
    if (keywords.some((k) => k.length >= 2 && hay.includes(k))) hitModules.add(name);
  }
  // depends_on 只做正向 1 跳，且限扇出（实测从枢纽模块出发 1 跳就覆盖 10/13，
  // 全展开约 14000t，是默认预算的 7 倍——限扇出是防止检索阶段做无用功）
  const expanded = new Set(hitModules);
  for (const name of hitModules) {
    const mod = moduleIndex.modules.get(name);
    if (!mod) continue;
    for (const dep of mod.dependsOn.slice(0, MAX_DEPENDS_FANOUT)) expanded.add(dep);
  }
  // 注意：这里不能因为 hitModules 为空就提前 return。
  // scope 通道（下面的 N4）与模块命中无关——「错误处理与日志」这类卡片的
  // source_files 不含目标文件，只能靠自身的 scope:"**" 命中，
  // 提前返回会让每次供给都少掉 HIGH 层的错误处理约定。

  let added = 0;
  for (const u of units) {
    if (u.kind !== "card") continue; // 页面/记忆不靠模块归属命中
    // 通道 N2：卡片目录与模块名一致 → 该模块的卡片
    if (expanded.has(u.moduleName)) {
      // 全域 scope 的卡片命中任何任务都不代表相关，按 GLOBAL_SCOPE_PENALTY 降权
      const score = isGlobalScope(u.scope) ? 0.8 * GLOBAL_SCOPE_PENALTY : 0.8;
      if (sink.push({ path: u.path, tokens: u.tokens, tier: u.tier, score, why: "模块 " + u.moduleName }, "L2")) added++;
      continue;
    }
    // 通道 N4（scope 命中）：卡片自身的 scope 覆盖了 files。
    // 这条不能少——实测「错误处理与日志」「业务术语表」的 source_files 都不含
    // config.go，它们靠 scope:"**" 命中，属于设计文档 §3.4 的 B 类。
    // 漏掉这条 = 每次供给都少掉 HIGH 层的错误处理约定。
    const hitFile = allFiles.find((f) => matchScope(u.scope, f));
    if (hitFile) {
      // why 必须说清「依据是什么」，不能一律写「scope 覆盖 X」。
      // 实测反例：传 files:["internal/nonexistent/x.go"]（文件根本不存在）时，
      // 4 篇卡片的 why 全是「scope 覆盖 internal/nonexistent/x.go」，
      // 而真实依据只是 scope:"**" 这个通配符——它匹配任何字符串，包括不存在的路径。
      // 把通配符说成「覆盖某个具体文件」会让调用方以为有精确对应关系。
      // 第三种情况：scope 是具体模式（如 internal/**），但那个文件**并不存在**。
      // 路径模式匹配不要求文件存在，所以命中本身没错，但措辞不能说「覆盖了该文件」——
      // 实测传 files:["internal/nonexistent/x.go"] 时，卡片 scope:"internal/**"
      // 会命中这个不存在的路径，说「覆盖」会让调用方以为有真实对应。
      const why = isGlobalScope(u.scope)
        ? `scope:"**" 全域覆盖（跨模块约定，非针对 ${normRef(hitFile)}）`
        : (existingFiles && existingFiles.has(normRef(hitFile))
          ? "scope 覆盖 " + normRef(hitFile)
          : `scope 模式匹配 ${normRef(hitFile)}（该文件不存在，仅路径模式命中）`);
      if (sink.push({ path: u.path, tokens: u.tokens, tier: u.tier, score: 0.7, why }, "L2")) added++;
      continue;
    }
    // 通道 N5（全域 HIGH 常驻）：scope 为 ** 且属于 HIGH 层的卡片，在任何一次
    // 模块导航里都应当被考虑。它们的语义就是「跨模块的安全/错误处理约定」，
    // 只在「有 files 且 scope 命中」时才出现会导致「按模块提问时拿不到安全约定」。
    // 降权到 0.8*GLOBAL_SCOPE_PENALTY 保证它不会挤掉具体模块的文档。
    if (hitModules.size > 0 && u.tier === "HIGH" && isGlobalScope(u.scope)) {
      if (sink.push({ path: u.path, tokens: u.tokens, tier: u.tier, score: 0.8 * GLOBAL_SCOPE_PENALTY, why: "跨模块 HIGH 约定" }, "L2")) added++;
    }
  }
  sink.mark("L2", added);
}

// 批量判断文件是否真的存在于磁盘。只用于文案区分（why 措辞），不参与打分：
// 路径模式匹配本身不要求文件存在，命中不算错；但把不存在的路径说成「覆盖」会误导。
async function statExisting(targetPath, rels) {
  const out = new Set();
  await Promise.all(rels.map(async (rel) => {
    try {
      const st = await fs.stat(path.resolve(targetPath, rel));
      if (st.isFile()) out.add(rel);
    } catch (e) { /* 不存在就不进集合 */ }
  }));
  return out;
}

// 主入口：跑完 L1~L5，返回候选集 + 各级命中轨迹 + gap 素材
export async function collectCandidates(targetPath, { task, files = [], budget, moduleIndex, units }) {
  const sink = makeSink();
  const keywords = extractKeywords(task);
  const pathTokens = extractPaths(task);
  // L1 的输入 = 显式 files + task 里抽出的路径（去重）
  const allFiles = [...new Set([...files.map(normRef), ...pathTokens])];

  // L1 需要 Unit 的 scope 才能判断「命中但讲的是别的事」，所以建一份索引
  const unitByPath = new Map(units.map((u) => [u.path, u]));
  const { mappingMissing } = await runL1(targetPath, allFiles, sink, unitByPath);
  // 已存在的文件集合：L2 的 why 需要区分「scope 覆盖了真实文件」与
  // 「scope 模式匹配了一个不存在的路径」——后者说「覆盖」会误导调用方。
  const existingFiles = await statExisting(targetPath, allFiles);
  if (!shouldStop(sink, budget)) await runL2(moduleIndex, units, allFiles, keywords, sink, allFiles, existingFiles);
  if (!shouldStop(sink, budget)) await runL3(targetPath, units, keywords, sink);
  if (!shouldStop(sink, budget)) await runL4(targetPath, units, task, keywords, sink);

  return {
    candidates: sink.list,
    levelTrace: sink.trace,
    mappingMissing,
    keywords,
    candidateDomains: sink.size === 0 ? buildCandidateDomains(moduleIndex, units) : [],
  };
}