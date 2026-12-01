// lib/prepare/candidates-levels.mjs —— L3 / L4：关键词级与模糊级的候选发现
//
// 从 candidates.mjs 拆出（原文件 258 行超 240 死线）。拆的边界是「检索信号的确定性」：
// L1/L2 靠映射与模块表（确定性），L3/L4 靠词与 TF-IDF（概率性）。
// 两类的失败模式不同——确定性级失败要报 mapping_missing/index_unavailable，
// 概率性级失败只是「没匹配上」，不该产生 gap 条目。分开后各自的降级策略一目了然。
import { search as vectorSearch } from "../../vector.js";
import { isGlobalScope, GLOBAL_SCOPE_PENALTY } from "./scope-policy.mjs";

// L3：明确关键词 → 标题精确匹配（零误报）+ 现有 TF-IDF（必须 kind="wiki"）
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
        for (const h of res.hits) {
          const u = units.find((x) => x.path === h.path);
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
      for (const h of res.hits) {
        const u = units.find((x) => x.path === h.path);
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