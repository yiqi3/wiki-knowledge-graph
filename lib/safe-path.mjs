// lib/safe-path.mjs —— 知识库文件的安全读取（防路径穿越 / 符号链接逃逸）
//
// 为什么需要它：kb_read_knowledge 原来只做 relPath.replace(/^\/+/, "") 就去拼接路径，
// 实测传 "../../../../etc/passwd" 能直接读到 /etc/passwd（返回 1943 bytes）。
// MCP 工具参数来自 Agent，而 Agent 可能被提示词注入、恶意仓库内容或错误推理带偏，
// 因此路径参数一律按不可信输入处理。
//
// 校验必须分五层，缺一层都有绕过方式（按实测结论）：
//   1. 形态：非空字符串、无 NUL、非绝对路径
//   2. 解析：path.resolve(root, rel) 得到绝对路径
//   3. 字符串包含：path.relative(root, abs) 不以 .. 开头 —— 挡 ../ 穿越
//   4. 真实路径：fs.realpath 后再做一次同样的包含判断 —— 挡符号链接逃逸
//      （实测：只做第 3 层时，指向仓库外的 symlink 能通过校验并读到目标文件）
//   5. 扩展名白名单：只允许知识库里的文本产物，避免读到二进制/配置/密钥
//
// 关于 URL 解码：MCP 参数是 JSON 字段，不是 URL，调用链上没有解码步骤，
// 因此这里**刻意不做 decodeURIComponent**——对普通文件路径解码反而会把
// 合法的 "%2e" 文件名错误地变成 ".."。若将来前面加了 URL 解码层，需重新评估。
import fs from "node:fs/promises";
import path from "node:path";

// 允许读取的知识库产物类型：页面/卡片/模块索引/记忆都是 markdown 与 yaml
const DEFAULT_ALLOW_EXT = [".md", ".markdown", ".yaml", ".yml"];

// 结构化错误：上层据此给出可操作提示，而不是把原始 errno 甩给调用方
function deny(code, message) {
  return { ok: false, code, message };
}

// 把 root 与 target 都换成真实路径后，判断 target 是否仍在 root 之内。
// 两个参数都必须是已 realpath 的绝对路径（或调用方保证 root 可 realpath）。
function insideRoot(realRoot, realTarget) {
  if (realTarget === realRoot) return true;
  const rel = path.relative(realRoot, realTarget);
  // rel 为空串表示同一路径；以 .. 开头或以分隔符开头（Windows 跨盘）即为越界
  return rel !== "" && !rel.startsWith("..") && !path.isAbsolute(rel);
}

/**
 * 在 rootDir 之下安全读取一个相对路径文件。
 *
 * @param {string} rootDir  允许读取的根目录（如 <repo>/wiki）
 * @param {string} relPath  调用方给的相对路径（不可信）
 * @param {{allowExt?: string[]}} [opts]
 * @returns {Promise<{ok:true, content:string, path:string} | {ok:false, code:string, message:string}>}
 */
export async function safeReadUnder(rootDir, relPath, { allowExt = DEFAULT_ALLOW_EXT } = {}) {
  // —— 第 1 层：形态校验 ——
  if (typeof relPath !== "string" || relPath.length === 0) {
    return deny("INVALID_PATH", "路径不能为空");
  }
  if (relPath.includes("\0")) {
    return deny("INVALID_PATH", "路径不能包含 NUL 字节");
  }
  if (path.isAbsolute(relPath)) {
    return deny("INVALID_PATH", "只接受相对路径，不接受绝对路径");
  }

  // —— 第 2 层：解析 ——
  let absRoot;
  try {
    absRoot = await fs.realpath(path.resolve(rootDir));
  } catch (e) {
    // 根目录本身不存在时，任何读取都不可能成功
    return deny("NOT_FOUND", `知识库根目录不存在：${rootDir}`);
  }
  const abs = path.resolve(absRoot, relPath);

  // —— 第 3 层：字符串包含（挡 ../）——
  if (!insideRoot(absRoot, abs)) {
    return deny("OUT_OF_ROOT", "路径超出知识库根目录");
  }

  // —— 第 4 层：真实路径（挡符号链接逃逸）——
  // 目标必须存在才能 realpath；不存在与「越界」是两种不同的错误，要分开报。
  let real;
  try {
    real = await fs.realpath(abs);
  } catch (e) {
    if (e.code === "ENOENT" || e.code === "ENOTDIR") {
      return deny("NOT_FOUND", `文件不存在：${relPath}`);
    }
    return deny("NOT_FOUND", `路径无法解析：${relPath}`);
  }
  if (!insideRoot(absRoot, real)) {
    return deny("OUT_OF_ROOT", "路径经符号链接指向知识库之外");
  }

  // —— 第 5 层：扩展名白名单 ——
  const ext = path.extname(real).toLowerCase();
  if (!allowExt.includes(ext)) {
    return deny("DISALLOWED_TYPE", `不允许读取 ${ext || "(无扩展名)"} 类型的文件`);
  }

  // 必须是普通文件（挡目录、设备文件、FIFO）
  let stat;
  try {
    stat = await fs.stat(real);
  } catch (e) {
    return deny("NOT_FOUND", `文件不存在：${relPath}`);
  }
  if (!stat.isFile()) {
    return deny("DISALLOWED_TYPE", "只允许读取普通文件");
  }

  try {
    const content = await fs.readFile(real, "utf8");
    // 返回真实路径而不是调用方传入的路径：调用方拿到的就是实际读取目标，
    // 避免"校验的是 A、报告的是 B"这类混淆
    return { ok: true, content, path: real };
  } catch (e) {
    return deny("NOT_FOUND", `读取失败：${e.message}`);
  }
}
