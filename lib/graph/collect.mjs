// lib/graph/collect.mjs —— 收集可建图的源码文件（扩展名白名单 + 忽略目录 + 体积上限）
//
// 与 lib/ignore.mjs 的区别：这里额外忽略 "wiki"（知识库不是被它统计的源码），
// 另带扩展名白名单与 2MB 上限——这些是「建图」自己的策略，不进公共忽略表。
import fs from "fs/promises";
import path from "path";
import fg from "fast-glob";

const IGNORE = [
  "node_modules", ".git", ".svn", "dist", "build", "vendor", ".idea", ".vscode",
  ".opencode", ".mimocode", ".reasonix", ".claude", "wiki", "storage",
  "cache", "uploads", "tmp", "temp", "logs", "coverage", "public/assets",
];

// 参与建图的源码扩展名（新增语言时同时要补 lib/graph/extract/index.mjs 的分派）
export const SOURCE_EXT = ["php", "js", "mjs", "cjs", "ts", "jsx", "tsx", "java", "py", "go"];

// 返回 [{ rel, abs, mtime, ext }]，rel 为相对 targetPath 的 posix 路径
export async function collectFiles(targetPath) {
  const files = await fg(["**/*", "**/.*"], {
    cwd: targetPath,
    onlyFiles: true,
    dot: true,
    unique: true,
    ignore: IGNORE.map((d) => `**/${d}/**`).concat(["**/*.min.*"]),
  });
  const out = [];
  for (const f of files) {
    const ext = path.extname(f).slice(1).toLowerCase();
    if (!SOURCE_EXT.includes(ext)) continue;
    const abs = path.join(targetPath, f);
    try {
      const st = await fs.stat(abs);
      if (st.size > 2 * 1024 * 1024) continue;
      out.push({ rel: f, abs, mtime: st.mtimeMs, ext });
    } catch (e) { /* 忽略 */ }
  }
  return out;
}
