// lib/tools/prepare.mjs —— kb_prepare 工具的处理器
//
// 为什么单独成文件而不是写进 lib/tools/search.mjs：
// search.mjs 当前 57 行，加一个 kb_prepare 分支本身只要 6 行，
// 但处理器实现有参数校验、错误兜底、返回格式化，塞进去会迅速突破 200 行。
import { prepare } from "../prepare/index.mjs";

export async function handlePrepare(args, { ok, fail }) {
  const { targetPath, task = "", files = [], maxTokens, maxItems, maxItemTokens, language = "zh" } = args || {};

  if (!targetPath) return fail("缺少 targetPath（仓库根绝对路径）");
  if (!task && (!Array.isArray(files) || files.length === 0)) {
    return fail("至少需要提供 task 或 files 之一——没有任务描述也没有目标文件时，无法定位相关知识");
  }
  if (files !== undefined && !Array.isArray(files)) return fail("files 必须是字符串数组");

  try {
    const result = await prepare(targetPath, {
      task,
      files: Array.isArray(files) ? files : [],
      // 只有显式传了才进 budget，否则交给 normalizeBudget 用默认值
      budget: { maxTokens, maxItems, maxItemTokens },
      language,
    });
    return ok(JSON.stringify(result, null, 2));
  } catch (e) {
    // 编排层理论上不抛错（各阶段都做了降级），但路径不存在、权限问题等
    // 仍可能抛出。这里兜底成结构化错误，而不是把堆栈甩给 agent。
    return fail(`知识准备失败: ${e.message}`);
  }
}
