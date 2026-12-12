// lib/source-set.mjs —— 「什么算源码」的单一来源
// 此前三处各写一套口径（少一层过滤就会把运行时编译缓存当源码），覆盖率分母因此虚高
// 十倍。凡是要「源码集合」的，一律 import 本模块，禁止再各自抄一份。
// 与 lib/ignore.mjs 的分工：那边只按目录名忽略；这里加上扩展名白名单与敏感路径黑名单。
import path from "path";
import fg from "fast-glob";
import { ignoreGlobs, IGNORE_DIRS, IGNORE_PREFIXES } from "./ignore.mjs";

// 可索引/可算源码的扩展名白名单。白名单而非黑名单：漏一个二进制格式
// （如 Go 编译缓存、GeoSite.dat）就会把上万个文件灌进分母。
export const SOURCE_EXT = [
  "php", "js", "mjs", "cjs", "ts", "jsx", "tsx", "java", "py", "go",
  "md", "markdown", "yaml", "yml", "json", "sql", "html", "css", "vue", "xml", "txt",
];

// 含凭据、不应进索引的文件（按 basename 精确匹配）
export const SENSITIVE_FILES = new Set([
  "config.yaml", "config.yml", "sub_url.txt", ".env", ".env.local", ".env.production",
  "enc.key", "id_rsa", "id_ed25519", ".htpasswd", "credentials.json", "secrets.json",
  "auth.json", "storage.json", "state.vscdb", "relay-device.json",
]);

// 按路径片段匹配（目录级敏感）。runtime/ 在这里是**既有判断**：
// 运行时状态（日志、锁、编译缓存）不是源码，不该进分母也不该被当成变更。
export const SENSITIVE_PATH_PATTERNS = [
  /(^|\/)\.keys\//, /(^|\/)\.ssh\//, /(^|\/)runtime\//,
  /(^|\/)proxy\/config\.yaml$/, /(^|\/)proxy\/sub_url\.txt$/,
];

// 反斜杠转正斜杠（Windows 路径与手写引用都可能带反斜杠）
export function normPath(relPath) {
  return String(relPath || "").replace(/\\/g, "/");
}

// 索引行键的归一化（全量收集与增量收集共用，见 vector-collect / vector-index）。
// path 是 chunks 表的唯一键：Windows 上 path.join 产出反斜杠、增量入口产出正斜杠，
// 两边不一致会让「按正斜杠点名删除」匹配不上库里的反斜杠行，旧行永远删不掉。
export function normIndexKey(relPath) {
  return normPath(relPath).replace(/^\.\//, "");
}

// 扩展名是否在白名单内（无扩展名的文件直接判否，gocache 正是这一类）
export function isSourceExt(relPath) {
  const base = normPath(relPath).split("/").pop().toLowerCase();
  const ext = base.includes(".") ? base.split(".").pop() : "";
  return SOURCE_EXT.includes(ext);
}

// 是否命中敏感文件/敏感路径
export function isSensitivePath(relPath) {
  const norm = normPath(relPath);
  const base = norm.split("/").pop().toLowerCase();
  if (SENSITIVE_FILES.has(base)) return true;
  return SENSITIVE_PATH_PATTERNS.some((re) => re.test("/" + norm.toLowerCase()));
}

// 目录是否被忽略：任意一段命中 IGNORE_DIRS / IGNORE_PREFIXES 即忽略。
// unignore 里的目录名（如 Web UI 覆盖率要放开 wiki/）从忽略名单剔除。
export function isIgnoredDir(relPath, { unignore = [] } = {}) {
  const segs = normPath(relPath).toLowerCase().split("/").slice(0, -1);
  return segs.some((s) => {
    if (unignore.includes(s)) return false;
    if (IGNORE_DIRS.includes(s)) return true;
    return IGNORE_PREFIXES.some((p) => s.startsWith(p));
  });
}

// 覆盖率分母专用排除：测试与归档文档不建卡。
// 判据与 check-kb-sync.sh 的 TEST_RE 同一标准——那边说「测试不用建卡」，
// 这边却把测试算进分母，于是「测试没建卡」被显示成「知识库缺 40%」。
// 注意只影响覆盖率分母，不影响快照：测试文件变了仍会被变更检测看到。
export const COVERAGE_EXCLUDE_RE =
  /(^|\/)(test|tests|__tests__)\//i;

// 覆盖率分母里是否计入该文件：测试目录排除，其余按源码判定。
// 只用于分母，不用于快照——测试文件变了仍应被变更检测看到。
export function isCoverageSource(relPath) {
  return !COVERAGE_EXCLUDE_RE.test(normPath(relPath));
}

// 单个文件「算不算源码」的完整判定：目录忽略 + 扩展名白名单 + 敏感路径。
// 注意与 vector-collect 的 skipReason 的区别：那个还带索引语料专属规则
// （test/fixtures、_index.yaml、wiki/index 等）——那是「能不能进检索库」，
// 不是「是不是源码」。两者不可合并，否则「源码覆盖率」会被索引策略带偏。
export function isSourceFile(relPath, opts = {}) {
  const norm = normPath(relPath);
  if (!norm) return false;
  if (!isSourceExt(norm)) return false;
  if (isSensitivePath(norm)) return false;
  if (isIgnoredDir(norm, opts)) return false;
  return true;
}

// 扫描仓库的源码文件集（相对路径，正斜杠）。
// snapshot（变更检测）、products（覆盖率分母/空壳判定）共用这一份，
// 保证「快照里有什么」与「分母算什么」永远同一口径。
export async function collectSourceSet(targetPath, { unignore = [], extraIgnore = [] } = {}) {
  const files = await fg(["**/*"], {
    cwd: targetPath,
    ignore: ignoreGlobs(["**/.git/**", ...extraIgnore], unignore),
    onlyFiles: true,
    dot: true,
    unique: true,
  });
  return files.filter((f) => isSourceFile(f, { unignore }));
}
