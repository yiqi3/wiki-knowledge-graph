// lib/glob.mjs —— 迷你 glob → 正则（只支持 **、*、?）
//
// 用途：kb_check_changes 的 scope 过滤。为什么不用 fast-glob 匹配字符串：
// 这里的输入是「已经扫出来的文件相对路径」，只需要判断是否落在 scope 内，
// 正则比再走一遍文件系统便宜得多。
export function globToRegExp(pat) {
  const esc = pat.replace(/[.+^${}()|[\]\\]/g, "\\$&");
  const re = esc.replace(/\*\*/g, "\u0000").replace(/\*/g, "[^/]*").replace(/\?/g, "[^/]").replace(/\u0000/g, ".*");
  return new RegExp("^" + re + "$");
}
