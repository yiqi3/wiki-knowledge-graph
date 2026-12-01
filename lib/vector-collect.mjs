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

const TEXT_EXT = [
  "php", "js", "mjs", "cjs", "ts", "jsx", "tsx", "java", "py", "go",
  "md", "markdown", "yaml", "yml", "json", "sql", "html", "css", "vue", "xml", "txt",
];
// 含凭据、不应进索引的文件（按 basename 精确匹配）
const SENSITIVE_FILES = new Set([
  "config.yaml", "config.yml", "sub_url.txt", ".env", ".env.local", ".env.production",
  "enc.key", "id_rsa", "id_ed25519", ".htpasswd", "credentials.json", "secrets.json",
  "auth.json", "storage.json", "state.vscdb", "relay-device.json",
]);
// 按路径片段匹配（目录级敏感）
const SENSITIVE_PATH_PATTERNS = [
  /(^|\/)\.keys\//, /(^|\/)\.ssh\//, /(^|\/)runtime\//,
  /(^|\/)proxy\/config\.yaml$/, /(^|\/)proxy\/sub_url\.txt$/,
];

const IGNORE = [
  "node_modules", ".git", ".svn", "dist", "build", "vendor", ".idea", ".vscode",
  ".opencode", ".mimocode", ".reasonix", ".claude", "wiki",
  "storage", "cache", "uploads", "tmp", "temp", "logs", "coverage",
];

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
        ignore: IGNORE.map((d) => `**/${d}/**`).concat(extraIgnore),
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
      try {
        const st = await fs.stat(abs);
        if (st.size > 2 * 1024 * 1024) continue;
        // rel 作去重键/展示：仓库内文件用相对路径，全局记忆用绝对路径（全机器唯一）
        const rel = path.isAbsolute(dir) ? abs : path.join(dir, f);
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
