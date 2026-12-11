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
  // 运行时状态（日志、锁、编译缓存、下载的工具二进制）：不是源码。
  // 与 source-set.mjs 的 SENSITIVE_PATH_PATTERNS 里那条 /runtime\// 是同一个判断，
  // 放在两处各有用途：那一份给「直接传入路径」的调用方做兜底（isSensitivePath），
  // 这一份给 glob 扫描做**提前剪枝**。
  // 必须提前剪：实测 api.yiqion.cn 17188 个文件里 15418 个在 runtime/ 下，
  // 不剪枝时扫描 377ms（要遍历并 stat 完所有编译缓存），剪枝后 26ms。
  // 注意这只是把既有判断提前，不改变「什么算源码」的结论——两种写法产出的
  // 源码集合逐条比对完全一致（1566 条）。
  "runtime",
  ".next", ".nuxt", "bower_components",
  "archive", // 归档区（APK/逆向材料/老工作区快照）：非源码。扫进来会让覆盖率分母与索引被上万二进制文件灌水
  ".cache",  // 依赖缓存与模型缓存（.cache/hf 下的 bge 模型 config/tokenizer 等）：
             // 实测被当源码索引进库，既污染检索又虚增覆盖率分母
];

// fast-glob 的 ignore 表达式：**/<dir>/**
// unignore：要从忽略名单里剔除的目录名（调用方要把这些目录当源码纳入时传）。
// 之所以做成参数而不是让调用方自己拼 glob：忽略规则只应有这一个来源，
// 否则「哪些目录算源码」会散落在各模块里，两处口径迟早不一致。
// 按**前缀**忽略的目录名：只匹配精确名字不够。
// 实测污染：仓库里的 .tmp-yz-backup-20261201-170827、.tmp-yz-memory 这类
// 「临时备份/临时记忆」目录名不在名单里，被当成源码索引进来，
// 161 条 chunk 里 14 条是它们，检索结果被历史备份内容挤占
// （搜「登录」返回的是备份里的 PROJECT.md，而不是当前项目的代码）。
// 前缀规则覆盖 .tmp- / tmp- / backup- 等常见命名，不用逐个枚举。
export const IGNORE_PREFIXES = [".tmp-", "tmp-", ".bak-", "backup-", ".trash-"];

export function ignoreGlobs(extra = [], unignore = []) {
  const dirs = unignore.length ? IGNORE_DIRS.filter((d) => !unignore.includes(d)) : IGNORE_DIRS;
  const byName = dirs.map((d) => `**/${d}/**`);
  const byPrefix = IGNORE_PREFIXES.map((p) => `**/${p}*/**`);
  return [...byName, ...byPrefix, ...extra];
}
