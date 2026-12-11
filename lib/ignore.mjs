// lib/ignore.mjs —— 扫描/索引时忽略的目录名：单一来源，禁止各处再抄常量。
// 只放「按名字忽略」的目录；扩展名白名单、体积上限、敏感文件黑名单属各使用方自己的
// 策略，留在各自模块。完整「什么算源码」判定在 lib/source-set.mjs。
export const IGNORE_DIRS = [
  "node_modules", ".git", ".svn", "dist", "build", "vendor", ".idea", ".vscode",
  ".opencode", ".mimocode", ".reasonix", ".claude", "wiki",
  "storage", "cache", "uploads", "tmp", "temp", "logs", "coverage",
  // 运行时状态（日志、锁、编译缓存）：不是源码。必须在 glob 阶段就剪掉，
  // 否则要遍历并 stat 完所有编译缓存，大仓库上慢一个量级。
  "runtime",
  ".next", ".nuxt", "bower_components",
  "archive", // 归档区（APK/逆向材料/老工作区快照）：非源码，扫进来会被二进制文件灌水
  ".cache",  // 依赖与模型缓存：曾被测到当源码索引进库，既污染检索又虚增覆盖率分母
];

// 前缀忽略：临时备份/临时记忆这类目录名（.tmp-xxx、backup-xxx）不在精确名单里，
// 不剪掉会被当源码索引，检索结果被历史备份挤占。前缀规则不用逐个枚举。
export const IGNORE_PREFIXES = [".tmp-", "tmp-", ".bak-", "backup-", ".trash-"];

export function ignoreGlobs(extra = [], unignore = []) {
  const dirs = unignore.length ? IGNORE_DIRS.filter((d) => !unignore.includes(d)) : IGNORE_DIRS;
  const byName = dirs.map((d) => `**/${d}/**`);
  const byPrefix = IGNORE_PREFIXES.map((p) => `**/${p}*/**`);
  return [...byName, ...byPrefix, ...extra];
}
