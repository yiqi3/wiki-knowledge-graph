#!/usr/bin/env bash
# apply-yz-memory-fix.sh —— 把已修复的 yz 记忆文件写回项目目录
#
# 背景：/www/wwwroot/yz.yiqion.cn/wiki/memory 属主是 www:www，
# AI 的沙箱只允许写自己的仓库，写不进去。修复已在工作区完成并验证：
#   34 节 XML 污染已还原为 - **文件**： 行
#   68 节依据文件全部可解析（修复前 34 节为空）
#   status=unknown 从 34 降到 0（记忆不再只读）
#
# 用法（在服务器上以 root 执行）：
#   bash /root/wiki-knowledge-graph/scripts/apply-yz-memory-fix.sh
#
# 回滚：
#   cp <备份目录>/*.md 回原位
set -euo pipefail

SRC="/root/wiki-knowledge-graph/.tmp-yz-memory"
DST="/www/wwwroot/yz.yiqion.cn/wiki/memory"
STAMP="$(date +%Y%m%d-%H%M%S)"
BACKUP="/root/wiki-knowledge-graph/.tmp-yz-backup-${STAMP}"

if [ ! -d "$SRC" ]; then
  echo "错误：修复后的文件不存在：$SRC"
  exit 1
fi
if [ ! -d "$DST" ]; then
  echo "错误：目标目录不存在：$DST"
  exit 1
fi

echo "=== 1. 备份当前文件到 $BACKUP ==="
mkdir -p "$BACKUP/domains"
cp "$DST"/*.md "$BACKUP"/ 2>/dev/null || true
cp "$DST"/domains/*.md "$BACKUP/domains"/ 2>/dev/null || true
echo "已备份 $(find "$BACKUP" -name '*.md' | wc -l) 个文件"

echo
echo "=== 2. 写入修复后的文件 ==="
cp "$SRC"/PROJECT.md "$DST"/PROJECT.md
cp "$SRC"/domains/*.md "$DST"/domains/
echo "已写入"

echo
echo "=== 3. 验证 ==="
POLLUTED=$(grep -c '</conclusion>\|<parameter name="sources">' "$DST"/PROJECT.md "$DST"/domains/*.md 2>/dev/null | awk -F: '{s+=$2} END {print s+0}')
echo "残留污染片段: $POLLUTED（应为 0）"

FILES=$(grep -c '\*\*文件\*\*' "$DST"/PROJECT.md "$DST"/domains/*.md 2>/dev/null | awk -F: '{s+=$2} END {print s+0}')
echo "文件依据行总数: $FILES（应为 413）"

echo
echo "=== 4. 恢复属主 ==="
chown -R www:www "$DST"
echo "已设回 www:www"

echo
if [ "$POLLUTED" = "0" ]; then
  echo "✓ 修复成功"
  echo "回滚方式：cp -r $BACKUP/* $DST/"
else
  echo "⚠ 仍有残留，请检查"
  exit 1
fi
