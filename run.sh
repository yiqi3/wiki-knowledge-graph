#!/bin/sh
# 宝塔「Go 项目」启动入口：固定只监听本机回环地址与高位端口。
set -eu
APP_DIR="$(cd "$(dirname "$0")" && pwd)"
BIN="$APP_DIR/bin/repo-wiki"
PORT=21873
LISTEN_ADDR="127.0.0.1:$PORT"
CONFIG="$APP_DIR/config.yaml"

if [ "$#" -gt 0 ]; then
  echo "用法: run.sh（端口固定为 $PORT，只监听 127.0.0.1）" >&2
  exit 2
fi
if [ ! -x "$BIN" ]; then
  echo "FAIL: 二进制不存在，请先执行：cd $APP_DIR && go build -o bin/repo-wiki ./cmd/repo-wiki"
  exit 1
fi
cd "$APP_DIR"
exec "$BIN" serve -addr "$LISTEN_ADDR" -config "$CONFIG"
