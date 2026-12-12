// lib/vector-collect.mjs —— 收集要进索引的文件（wiki / 卡片 / 记忆 / 源码）
//
// 为什么单独拆：这是「扫哪些文件、跳过哪些」的策略，与索引写入和检索打分无关；
// 敏感文件黑名单和忽略目录也在这里，改动风险集中在扫描侧。
import fs from "fs/promises";
import path from "path";
import fg from "fast-glob";
import { getGlobalMemoryDir } from "./paths.mjs";

// 全局记忆（用户级）目录：仓库外统一存放，可用 WIKI_MEMORY_DIR 覆盖
const GLOBAL_MEMORY_DIR = getGlobalMemoryDir();

// 扩展名白名单 / 敏感文件黑名单 / 敏感路径 / 目录忽略判定，全部来自单一来源
// lib/source-set.mjs，**不许在这里再抄一份**。
// 实测后果（第四次同源）：本文件曾有一份手工副本，而 snapshot.mjs 与 products.mjs
// 又各缺一层，于是 runtime/.gocache 的 7857 个 Go 编译缓存进了快照与覆盖率分母
// （8804 条里真实源码仅 882 条，分母虚高 10 倍）。
// 现在「什么算源码」只有 source-set.mjs 一处定义。
import { IGNORE_DIRS, IGNORE_PREFIXES } from "./ignore.mjs";
import {
  SOURCE_EXT as TEXT_EXT,
  SENSITIVE_FILES,
  SENSITIVE_PATH_PATTERNS,
  isIgnoredDir,
  normPath,
  normIndexKey,
} from "./source-set.mjs";

// 单个文件的「能不能进索引」判定（扩展名白名单 + 敏感黑名单 + 忽略目录）。
// 抽成导出是因为增量索引（kb_index files:[...]）必须对「调用方点名要重建的文件」
// 用同一套过滤：否则点一个 config.yaml 就能把凭据写进检索库，
// 而 collectFiles 那条路径又拦住了它——两套口径必然出漏洞。
// 返回 null 表示可索引，否则返回跳过原因（供 verify/增量报告说明为什么没重建）。
export function skipReason(relPath) {
  const norm = normPath(relPath);
  if (!norm) return "empty_path";
  const base = norm.split("/").pop().toLowerCase();
  const ext = base.includes(".") ? base.split(".").pop() : "";
  if (!TEXT_EXT.includes(ext)) return "ext_not_indexed";
  if (SENSITIVE_FILES.has(base)) return "sensitive_file";
  if (SENSITIVE_PATH_PATTERNS.some((re) => re.test("/" + norm.toLowerCase()))) return "sensitive_path";
  // 知识库内部派生目录：索引库自己、运行态快照与 trash 都不该进检索语料
  // （与 collectFiles 的 extraIgnore 同源，两处口径必须一致，否则增量会把它们喂回去）
  if (norm.startsWith("wiki/index/") || norm.startsWith("wiki/.meta/")) return "internal_meta";
  // _index.yaml / _module.yaml 是模块导航元数据，不是知识内容（c56269f 已把它们踢出语料）
  if (base === "_index.yaml" || base === "_module.yaml") return "module_navigation";
  // 评测基准文件绝不能进索引。
  // 实测事故：test/fixtures/eval-queries.json 含全部评测查询原文，
  // 被索引后「查什么它都排第一」，导致 hitRate 从 80% 假降到 60%——
  // 指标失真比没有指标更危险，会让人误以为改动把质量改坏了。
  if (norm.startsWith("test/fixtures/")) return "test_fixture";
  // 忽略目录：任意一段命中 IGNORE 即跳过（与 fast-glob 的 **/<dir>/** 语义一致）。
  // 但 "wiki" 本身要从忽略名单里排除：wiki/ 是知识本体，由 collectFiles 的 wiki 通道
  // 单独收录（kind=wiki/memory）。若在这里也按忽略处理，增量索引永远无法重建知识页。
  // unignore 交给 source-set 的 isIgnoredDir 统一处理，本文件不再自己抄一份前缀规则。
  if (isIgnoredDir(norm, { unignore: ["wiki"] })) return "ignored_dir";
  return null;
}

// 路径 → 索引里的 kind（与 collectFiles 三个通道的分类规则一致）。
// 只给「增量索引入口」用：它拿到的是一条裸路径，没有 collectFiles 的 dir 上下文，
// 必须能独立判断这条路径属于哪一类语料。
export function kindOfPath(relPath) {
  const norm = normPath(relPath);
  // 全局记忆在仓库外，collectFiles 用绝对路径收录（rel 即绝对路径）→ 只能是 memory
  if (path.isAbsolute(norm)) return "memory";
  if (norm.startsWith("wiki/memory/")) return "memory";
  if (norm.startsWith("wiki/")) return "wiki";
  return "source";
}

// 收集要索引的文件（含内容）: wiki/卡片 + 项目记忆 + 全局记忆 + 源码
export async function collectFiles(targetPath) {
  const rows = [];
  const add = async (dir, kind, extraIgnore = []) => {
    const absDir = path.isAbsolute(dir) ? dir : path.join(targetPath, dir);
    let files;
    try {
      files = await fg(["**/*", "**/.*"], {
        cwd: absDir,
        onlyFiles: true,
        dot: true,
        unique: true,
        ignore: [...IGNORE_DIRS.map((d) => `**/${d}/**`), ...IGNORE_PREFIXES.map((p) => `**/${p}*/**`)].concat(extraIgnore),
      });
    } catch (e) { return; }
    for (const f of files) {
      const ext = path.extname(f).slice(1).toLowerCase();
      if (!TEXT_EXT.includes(ext)) continue;
      // 敏感文件黑名单：这些文件含真实凭据（订阅 token、节点密码、加密主密钥等），
      // 绝不能进检索索引——索引库内容会被检索工具读出。与各项目 .gitignore 对齐，
      // 但需独立维护：索引器不读 .gitignore。
      const base = path.basename(f).toLowerCase();
      const norm = f.replace(/\\/g, '/').toLowerCase();
      if (SENSITIVE_FILES.has(base)) continue;
      if (SENSITIVE_PATH_PATTERNS.some((re) => re.test(norm))) continue;
      const abs = path.join(absDir, f);
      // 去重键/展示：仓库内文件用相对路径，全局记忆用绝对路径（全机器唯一）。
      // 必须走 normIndexKey：path.join 在 Windows 上产出反斜杠，而增量入口产出正斜杠，
      // 两边不一致会让「点名删除」按正斜杠匹配不到库里的反斜杠行。
      const rel = normIndexKey(path.isAbsolute(dir) ? abs : path.join(dir, f));
      // 必须复用 skipReason 作为唯一判定口径，**不要再在这里重复实现一套过滤**。
      //
      // 实测事故（第三次同源）：本函数自己判扩展名/敏感文件，漏了 skipReason 里
      // 的 test/fixtures/ 排除规则，于是全量索引把评测文件又收进来，
      // 「查什么它都排第一」导致 MRR 从 0.708 假降到 0.658。
      // 而增量路径（collectNamedFiles）走的是 skipReason，两条路径口径不一致。
      if (skipReason(rel) !== null) continue;
      try {
        const st = await fs.stat(abs);
        if (st.size > 2 * 1024 * 1024) continue;
        rows.push({ rel, kind, abs, mtime: st.mtimeMs, size: st.size });
      } catch (e) { /* 忽略 */ }
    }
  };
  // wiki 内容（排除 memory/index/.meta：memory 由下方独立入口索引，避免同一记忆被索引两份）
  //
  // 排除 _index.yaml / _module.yaml：它们是**模块导航元数据**，不是知识内容。
  // 实测后果：13 个模块配置文件进了检索索引，且因「查询词项占比高」被余弦相似度
  // 系统性抬高（实测 corr(词项占比, 余弦分) = 0.899，n=186）——
  // 50 token 的 _module.yaml 稳定压过 588 token 的正文，甚至排到第 1 名。
  // 它们该被 kb_prepare 的 L2 模块导航读取（module-index.mjs），而不是被当成知识检索出来。
  await add(path.join("wiki"), "wiki", [
    "**/memory/**", "**/index/**", "**/.meta/**",
    "**/_index.yaml", "**/_module.yaml",
  ]);
  // 项目记忆 <repo>/wiki/memory
  await add(path.join("wiki", "memory"), "memory");
  // 全局记忆（用户级，仓库外；目录不存在时静默跳过）
  await add(GLOBAL_MEMORY_DIR, "memory");
  await add(".", "source");
  return rows;
}
