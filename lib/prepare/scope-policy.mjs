// lib/prepare/scope-policy.mjs —— scope 策略常量（candidates 与 levels 共用）
// 独立成文件是为打断 candidates ↔ candidates-levels 的循环依赖。
// 两个值都是启发式初始值，不是实测最优，按任务质量调整而非永久固定。

// 模块依赖扇出上限：枢纽模块 1 跳就能铺开 10 个模块，全展开远超默认预算。
// 取 3 是防止检索阶段做无用功，最终裁量权仍在 budget.mjs。
export const MAX_DEPENDS_FANOUT = 3;

// 全域 scope（"**"）的卡片对任何任务都命中，这不是相关性信号，而是「作者没写具体 scope」。
// 降权只影响层内排序，不影响是否进入该层（安全/错误处理应当常驻）。
export const GLOBAL_SCOPE_PENALTY = 0.6;

export function isGlobalScope(scope) {
  return Array.isArray(scope) && scope.some((s) => String(s).trim() === "**");
}
