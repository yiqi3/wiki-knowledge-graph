// lib/graph/extract/shared.mjs —— 语言抽取器共用的小工具
// lineOf 由字符下标反查行号（1 起），shortName 取命名空间/包路径末段。

// 字符下标 → 行号（1 起算）
export function lineOf(text, index) {
  return text.slice(0, index).split("\n").length;
}

// 命名空间/包路径 → 末段名字
export function shortName(fqcn) {
  const parts = fqcn.split(/[\\]/);
  return parts[parts.length - 1];
}
