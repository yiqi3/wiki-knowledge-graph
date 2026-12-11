// lib/tools/prepare.mjs —— kb_prepare 工具的处理器（参数校验、预算归一、错误兜底）
// 处理逻辑独立成文件，避免把 search.mjs 顶过行数上限
import { prepare } from "../prepare/index.mjs";

export async function handlePrepare(args, { ok, fail }) {
  const { targetPath, task = "", files = [], maxTokens, maxItems, maxItemTokens, budget, language = "zh" } = args || {};

  // 兼容两种形状：顶层 maxTokens 与嵌套 budget.maxTokens（顶层优先，嵌套兜底）。
  // 必须兜住嵌套形状：调用方照内部 API 传 {budget:{maxTokens}} 时若被静默忽略，
  // 用户会以为预算生效了其实没有——不报错、不警告。
  const nested = budget && typeof budget === "object" ? budget : {};

  if (!targetPath) return fail("缺少 targetPath（仓库根绝对路径）");
  if (!task && (!Array.isArray(files) || files.length === 0)) {
    return fail("至少需要提供 task 或 files 之一——没有任务描述也没有目标文件时，无法定位相关知识");
  }
  if (files !== undefined && !Array.isArray(files)) return fail("files 必须是字符串数组");

  try {
    const result = await prepare(targetPath, {
      task,
      files: Array.isArray(files) ? files : [],
      // 只有显式传了才进 budget，否则交给 normalizeBudget 用默认值（顶层优先，嵌套兜底）
      budget: {
        maxTokens: maxTokens ?? nested.maxTokens,
        maxItems: maxItems ?? nested.maxItems,
        maxItemTokens: maxItemTokens ?? nested.maxItemTokens,
      },
      language,
    });
    return ok(JSON.stringify(result, null, 2));
  } catch (e) {
    // 路径不存在、权限问题等仍可能抛出；兜底成结构化错误，不要把堆栈甩给 agent
    return fail(`知识准备失败: ${e.message}`);
  }
}
