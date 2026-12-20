#!/usr/bin/env bash
# 宝塔「Go 项目」启动入口：只编译替换，不自动重启。
set -euo pipefail
APP_DIR="$(cd "$(dirname "$0")" && pwd)"
BIN="$APP_DIR/bin/repo-wiki"
LISTEN_ADDR="0.0.0.0:21873"
CONFIG="$APP_DIR/config.yaml"

if [ ! -x "$BIN" ]; then
  echo "FAIL: 二进制不存在，请先执行：cd $APP_DIR && go build -o bin/repo-wiki ./cmd/repo-wiki"
  exit 1
fi
exec "$BIN" serve -addr "$LISTEN_ADDR" -config "$CONFIG"
