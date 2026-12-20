#!/bin/sh
# 宝塔「Go 项目」启动入口：从应用目录启动，保证相对数据目录一致。
set -eu
APP_DIR="$(cd "$(dirname "$0")" && pwd)"
BIN="$APP_DIR/bin/repo-wiki"
PORT="${1-21873}"
case "$PORT" in
  ''|*[!0-9]*|0*|??????*) echo "端口必须为 1 到 65535 的十进制整数" >&2; exit 2 ;;
esac
if [ "$#" -gt 1 ] || [ "$PORT" -gt 65535 ]; then
  echo "用法: run.sh [端口号]" >&2
  exit 2
fi
LISTEN_ADDR="0.0.0.0:$PORT"
CONFIG="$APP_DIR/config.yaml"

if [ ! -x "$BIN" ]; then
  echo "FAIL: 二进制不存在，请先执行：cd $APP_DIR && go build -o bin/repo-wiki ./cmd/repo-wiki"
  exit 1
fi
cd "$APP_DIR"
exec "$BIN" serve -addr "$LISTEN_ADDR" -config "$CONFIG"
