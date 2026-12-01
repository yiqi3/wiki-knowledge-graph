// lib/ignore.mjs —— 扫描/索引时忽略的目录名：单一来源
//
// 谁在用（全部从此处 import，禁止各自再抄一份常量）：
//   vector.js     源码入索引
//   server.mjs    kb_scan_project 扫描源码结构树
//   lib/web/data.mjs  Web UI 的统计与覆盖率取数（注意：它会用 unignore 放开 "wiki" 本身，
//                 因为展示仓库里 wiki/ 是知识本体，不该算进「源码覆盖率」分子分母）
//
// 只放「按名字忽略」的目录。其它过滤规则（扩展名白名单、2MB 上限、敏感文件黑名单
// 等）属于各使用方自己的策略，留在各自模块里，不要混进来。
export const IGNORE_DIRS = [
  "node_modules", ".git", ".svn", "dist", "build", "vendor", ".idea", ".vscode",
  ".opencode", ".mimocode", ".reasonix", ".claude", "wiki",
  "storage", "cache", "uploads", "tmp", "temp", "logs", "coverage",
  ".next", ".nuxt", "bower_components",
  "archive", // 归档区（APK/逆向材料/老工作区快照）：非源码。扫进来会让覆盖率分母与索引被上万二进制文件灌水
];

// fast-glob 的 ignore 表达式：**/<dir>/**
// unignore：要从忽略名单里剔除的目录名（调用方要把这些目录当源码纳入时传）。
// 之所以做成参数而不是让调用方自己拼 glob：忽略规则只应有这一个来源，
// 否则「哪些目录算源码」会散落在各模块里，两处口径迟早不一致。
export function ignoreGlobs(extra = [], unignore = []) {
  const dirs = unignore.length ? IGNORE_DIRS.filter((d) => !unignore.includes(d)) : IGNORE_DIRS;
  return dirs.map((d) => `**/${d}/**`).concat(extra);
}
