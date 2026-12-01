// lib/prepare/scope-policy.mjs —— scope 相关的策略常量（candidates 与 levels 共用）
//
// 为什么单独成文件：candidates.mjs（L1/L2）与 candidates-levels.mjs（L3/L4）
// 都要用这两个判断，而 candidates.mjs 需要 import levels 的 runL3/runL4。
// 常量放在任一业务文件里都会形成循环依赖，所以提到这里。
//
// 注意：这两个值都是**启发式初始值，不是实测最优**。
// 它们直接决定「安全设计/错误处理该不该进 top-3」，属产品判断。
// 后续应根据真实任务质量与预算利用率调整，而不是永久固定。

// 模块依赖扇出上限：实测「核心框架与HTTP层」有 9 个依赖，全展开后 1 跳 10 个模块
// ≈ 14000t，是默认预算 2000 的 7 倍。取 3 是防止检索阶段做无用功，
// 最终裁量权仍在 budget.mjs。
export const MAX_DEPENDS_FANOUT = 3;

// 全域 scope 降权系数：scope 为 ** 的卡片对任何任务都命中，这不是相关性信号，
// 而是「作者没写具体 scope」的信号。不降权等于给每次供给强制加 1495t 固定税。
// 降权只影响层内排序，不影响是否进入该层（安全/错误处理应当常驻）。
export const GLOBAL_SCOPE_PENALTY = 0.6;

// 判断一个 scope 数组是否为「全域」写法
export function isGlobalScope(scope) {
  return Array.isArray(scope) && scope.some((s) => String(s).trim() === "**");
}
