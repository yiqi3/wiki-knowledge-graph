#!/bin/sh
# repo-wiki 统一启动脚本（Linux）：从同目录 repo-wiki.bundle 取出当前平台程序并启动。
# 监听地址与端口：需要改端口时只改下面两行（网页对所有地址开放，MCP 仅本机与局域网）。
# 不接受参数；配置由程序首次启动自动生成。
set -eu

PORT=21873
LISTEN_ADDR="0.0.0.0:$PORT"
DATA_START=4096
PLATFORM=""

if [ "$#" -gt 0 ]; then
  echo "用法: run.sh（不接受参数，固定监听 $LISTEN_ADDR）" >&2
  exit 2
fi

# 解析符号链接，定位脚本所在目录（支持从任意目录与软链接调用）。
SELF="$0"
while [ -L "$SELF" ]; do
  link=$(readlink "$SELF")
  case "$link" in
    /*) SELF="$link" ;;
    *) SELF="$(dirname "$SELF")/$link" ;;
  esac
done
APP_DIR=$(cd -P "$(dirname "$SELF")" && pwd)

OS=$(uname -s 2>/dev/null || echo unknown)
ARCH=$(uname -m 2>/dev/null || echo unknown)
case "$OS:$ARCH" in
  Linux:x86_64|Linux:amd64) PLATFORM="linux-amd64" ;;
  Linux:*)
    echo "错误: 当前 Linux 架构 $ARCH 不受支持，本包仅提供 linux-amd64。" >&2
    exit 1 ;;
  Darwin:*)
    echo "错误: 本包不支持 macOS，目前仅提供 Linux 与 Windows 版本。" >&2
    exit 1 ;;
  *)
    echo "错误: 当前系统 $OS 不受支持，本包仅支持 Linux（linux-amd64）与 Windows（run.bat）。" >&2
    exit 1 ;;
esac

# 优先运行项目里刚构建好的 bin/repo-wiki（与源码同步）；没有时才从单文件包解包。
LOCAL_BIN="$APP_DIR/bin/repo-wiki"
if [ -x "$LOCAL_BIN" ]; then
  echo "使用本地二进制: $LOCAL_BIN" >&2
  cd "$APP_DIR"
  exec "$LOCAL_BIN" serve -addr "$LISTEN_ADDR" -config "$APP_DIR/config.yaml"
fi

BUNDLE="$APP_DIR/repo-wiki.bundle"
if [ ! -f "$BUNDLE" ]; then
  echo "错误: 找不到单文件包 $BUNDLE。请确认 repo-wiki.bundle 与 run.sh 放在同一目录。" >&2
  exit 1
fi

hash_file() {
  if command -v sha256sum >/dev/null 2>&1; then
    sha256sum "$1" | awk '{print $1}'
  elif command -v shasum >/dev/null 2>&1; then
    shasum -a 256 "$1" | awk '{print $1}'
  else
    return 1
  fi
}
hash_stdin() {
  if command -v sha256sum >/dev/null 2>&1; then
    sha256sum | awk '{print $1}'
  elif command -v shasum >/dev/null 2>&1; then
    shasum -a 256 | awk '{print $1}'
  else
    return 1
  fi
}
if ! command -v sha256sum >/dev/null 2>&1 && ! command -v shasum >/dev/null 2>&1; then
  echo "错误: 缺少 sha256sum 或 shasum，无法校验单文件包。" >&2
  exit 1
fi

# 包头固定 4096 字节，按平台名取一行：offset length gzip_sha size bin_sha。
ENTRY=$(head -c "$DATA_START" "$BUNDLE" | awk -v p="$PLATFORM" '$1==p {print $2, $3, $4, $5, $6; exit}')
if [ -z "$ENTRY" ]; then
  echo "错误: 单文件包中没有 $PLATFORM 程序，包可能已损坏。" >&2
  exit 1
fi
set -- $ENTRY
OFFSET=$1
LENGTH=$2
GZIP_SHA=$3
BIN_SIZE=$4
BIN_SHA=$5

RUNTIME_DIR="$APP_DIR/.repo-wiki-runtime/$PLATFORM"
BIN="$RUNTIME_DIR/repo-wiki"

# 已存在且校验一致则跳过解包。
NEED_EXTRACT=1
if [ -f "$BIN" ]; then
  CUR_SHA=$(hash_file "$BIN" || true)
  if [ "$CUR_SHA" = "$BIN_SHA" ]; then
    NEED_EXTRACT=0
  fi
fi

if [ "$NEED_EXTRACT" -eq 1 ]; then
  mkdir -p "$RUNTIME_DIR"
  TMP="$RUNTIME_DIR/.repo-wiki.$$.tmp"
  trap 'rm -f "$TMP"' 0 1 2 15
  SKIP=$((DATA_START + OFFSET + 1))
  SLICE_SHA=$(tail -c +"$SKIP" "$BUNDLE" 2>/dev/null | head -c "$LENGTH" | hash_stdin || true)
  if [ "$SLICE_SHA" != "$GZIP_SHA" ]; then
    echo "错误: 单文件包校验失败（$PLATFORM 压缩数据损坏）。" >&2
    exit 1
  fi
  if ! tail -c +"$SKIP" "$BUNDLE" 2>/dev/null | head -c "$LENGTH" | gzip -dc > "$TMP" 2>/dev/null; then
    echo "错误: 解压 $PLATFORM 程序失败，单文件包可能损坏。" >&2
    exit 1
  fi
  TMP_SHA=$(hash_file "$TMP" || true)
  TMP_SIZE=$(wc -c < "$TMP" | tr -d ' ')
  if [ "$TMP_SHA" != "$BIN_SHA" ] || [ "$TMP_SIZE" != "$BIN_SIZE" ]; then
    echo "错误: 解压后的 $PLATFORM 程序校验失败，单文件包可能损坏。" >&2
    exit 1
  fi
  chmod +x "$TMP"
  # 临时文件与目标同目录，mv 为原子替换，并发启动互不干扰。
  mv -f "$TMP" "$BIN"
  trap - 0 1 2 15
fi
chmod +x "$BIN"

cd "$APP_DIR"
exec "$BIN" serve -addr "$LISTEN_ADDR" -config "$APP_DIR/config.yaml"
