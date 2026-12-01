// lib/prepare/candidates-levels.mjs —— L3 / L4：关键词级与模糊级的候选发现
//
// 从 candidates.mjs 拆出（原文件 258 行超 240 死线）。拆的边界是「检索信号的确定性」：
// L1/L2 靠映射与模块表（确定性），L3/L4 靠词与 TF-IDF（概率性）。
// 两类的失败模式不同——确定性级失败要报 mapping_missing/index_unavailable，
// 概率性级失败只是「没匹配上」，不该产生 gap 条目。分开后各自的降级策略一目了然。
import { search as vectorSearch } from "../../vector.js";
import { isGlobalScope, GLOBAL_SCOPE_PENALTY } from "./scope-policy.mjs";

// L3：明确关键词 → 标题精确匹配（零误报）+ 现有 TF-IDF（必须 kind="wiki"）
// 路径归一化：vector 索引存的 path 带 wiki/ 前缀（如 wiki/knowledge/zh/x.md），
// 而 Unit 的 path 是相对 wiki/ 的（knowledge/zh/x.md）。
// 早期实现直接 units.find(x => x.path === h.path) 做全等比较，
// 结果 L3-c 与 L4 的候选**一个都映射不上**（实测 343 个命中映射到 0 个），
// 两条通道 100% 静默失效——不报错、不告警，只是永远没有结果。
// 这是 P1 实施时引入的缺陷：P1 的召回能力实际全部来自 L1/L2 确定性通道。
function normalizeHitPath(p) {
  return String(p || "").replace(/^wiki\//, "");
}

// Unit 索引：Map 查找替代 O(n) 线性扫描（每次检索命中 10~20 条，线性扫 66 个单元不划算）
function unitIndex(units) {
  const m = new Map();
  for (const u of units) m.set(u.path, u);
  return m;
}

function lookupUnit(byPath, hitPath) {
  const direct = byPath.get(hitPath);
  if (direct) return direct;
  return byPath.get(normalizeHitPath(hitPath));
}

export async function runL3(targetPath, units, keywords, sink) {
  let added = 0;
  // L3-a 标题精确匹配：全等或包含
  const kw = keywords.map((k) => k.toLowerCase());
  for (const u of units) {
    const hay = (u.name + " " + u.path).toLowerCase();
    if (!kw.some((k) => hay.includes(k))) continue;
    // 全域 scope 的卡片降权：它命中任何任务都不代表相关
    const score = isGlobalScope(u.scope) ? GLOBAL_SCOPE_PENALTY : 0.7;
    if (sink.push({ path: u.path, tokens: u.tokens, tier: u.tier, score, why: "标题命中关键词" }, "L3")) added++;
  }
  // L3-c TF-IDF：必须显式 kind="wiki" 把源码排除。
  // 实测混合检索时每次 top-5 里有 3~5 个名额被源码占走，知识产物几乎没机会出现。
  // 这里不再判断 shouldStop：调用方 collectCandidates 进 L3 前已判过。
  // 早期版本在此写死 {maxItems:5, maxTokens:2000}，用的是假预算——
  // 用户传 maxTokens:8000 时这里仍按 2000 提前停，属于静默丢候选。
  if (keywords.length > 0) {
    try {
      const res = await vectorSearch(targetPath, keywords.join(" "), { topN: 10, kind: "wiki" });
      if (res.ok) {
        const byPath = unitIndex(units);
        for (const h of res.hits) {
          const u = lookupUnit(byPath, h.path);
          if (!u) continue;
          if (sink.push({ path: u.path, tokens: u.tokens, tier: u.tier, score: 0.5, why: "关键词检索命中" }, "L3")) added++;
        }
      }
    } catch (e) { /* 索引不可用时 L3-c 静默跳过，由 gap 记录 index_unavailable */ }
  }
  sink.mark("L3", added);
}

// L4：TF-IDF 放宽（取 top-20，不做分数阈值过滤——绝对阈值会随语料规模失效）
// 候选一律标记 confidence:"low"，返回时须写明「以下为模糊匹配，需自行核实」。
export async function runL4(targetPath, units, task, keywords, sink) {
  if (String(task || "").length < 8 || keywords.length === 0) { sink.mark("L4", 0); return; }
  let added = 0;
  try {
    const res = await vectorSearch(targetPath, keywords.join(" "), { topN: 20, kind: "wiki" });
    if (res.ok) {
      const byPath = unitIndex(units);
      for (const h of res.hits) {
        const u = lookupUnit(byPath, h.path);
        if (!u) continue;
        if (sink.push({
          path: u.path, tokens: u.tokens, tier: u.tier, score: 0.3,
          confidence: "low", why: "模糊匹配，需自行核实",
        }, "L4")) added++;
      }
    }
  } catch (e) { /* 同 L3-c */ }
  sink.mark("L4", added);
}