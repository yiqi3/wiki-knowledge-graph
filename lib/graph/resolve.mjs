// lib/graph/resolve.mjs —— 依赖说明符解析：相对路径 → 仓库内文件；Go 模块路径 → 包内文件
// 两套基准不能合并：相对导入按扩展名/index 探测且必须校验没跑出仓库外；
// Go 的 import 写的是模块路径，要先读 go.mod 的 module 行再反查包路径。
import fs from "fs/promises";
import { existsSync } from "node:fs";
import path from "path";

// 相对说明符 → 仓库内相对路径（posix）。解析不到（或跑出仓库外）返回 null。
export function resolveRelative(targetPath, fromFile, spec, ext) {
  const dir = path.dirname(path.join(targetPath, fromFile));
  const candidates = [];
  if (path.extname(spec)) {
    candidates.push(path.resolve(dir, spec));
  } else {
    for (const e of ["js", "mjs", "ts", "jsx", "tsx", "php", "java", "py", "go"]) {
      candidates.push(path.resolve(dir, spec + "." + e));
    }
    candidates.push(path.resolve(dir, spec, "index.js"));
    candidates.push(path.resolve(dir, spec, "index.ts"));
  }
  for (const c of candidates) {
    const rel = path.relative(targetPath, c);
    if (!rel.startsWith("..") && existsSync(c)) return rel.split(path.sep).join("/");
  }
  return null;
}

// 读 go.mod 里的 module 名（Go 的 import 前缀）；没有 go.mod 返回 null
export async function readGoModule(targetPath) {
  try {
    const txt = await fs.readFile(path.join(targetPath, "go.mod"), "utf8");
    const m = txt.match(/^module\s+(\S+)/m);
    return m ? m[1] : null;
  } catch {
    return null;
  }
}

// Go 包映射：{ pkgDirs: Map(包路径 -> [文件 rel...]), pkgOfFile: Map(文件 rel -> 包路径) }
// 缺 go.mod 时返回空映射（此时 Go 的 import 无法解析，退化为按名字匹配类节点）
export async function buildGoPackages(targetPath, files) {
  const pkgDirs = new Map();
  const pkgOfFile = new Map();
  const goModule = await readGoModule(targetPath);
  if (!goModule) return { pkgDirs, pkgOfFile };
  for (const f of files) {
    if (f.ext !== "go") continue;
    const dir = path.posix.dirname(f.rel);
    const pkgPath = dir === "." ? goModule : goModule + "/" + dir;
    if (!pkgDirs.has(pkgPath)) pkgDirs.set(pkgPath, []);
    pkgDirs.get(pkgPath).push(f.rel);
    pkgOfFile.set(f.rel, pkgPath);
  }
  return { pkgDirs, pkgOfFile };
}
