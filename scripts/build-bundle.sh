#!/bin/sh
# 构建 repo-wiki 单文件包：交叉编译 linux-amd64（静态）与 windows-amd64，写入仓库根 repo-wiki.bundle。
# 依赖：Go 与 Zig（CC=zig cc）。构建缓存放 .bundle-cache/，不提交进仓库。
set -eu

ROOT=$(cd -P "$(dirname "$0")/.." && pwd)
CACHE_DIR="$ROOT/.bundle-cache"
BIN_DIR="$CACHE_DIR/bin"
STATE_DIR="$CACHE_DIR/state"
OUT="$ROOT/repo-wiki.bundle"
DATA_START=4096
BUNDLE_VERSION=1

# 离线环境默认值，可由调用方覆盖。
export GOMODCACHE="${GOMODCACHE:-/tmp/rw-probe/gomod}"
export GOCACHE="${GOCACHE:-/tmp/rw-probe/gocache}"
export GOTOOLCHAIN="${GOTOOLCHAIN:-local}"
export GOPROXY="${GOPROXY:-off}"
export CGO_ENABLED=1

ZIG="${ZIG:-}"
if [ -z "$ZIG" ]; then
  for cand in /tmp/zig-0.14.1/zig /tmp/zig/zig; do
    if [ -x "$cand" ]; then ZIG="$cand"; break; fi
  done
fi
if [ -z "$ZIG" ]; then
  ZIG=$(command -v zig 2>/dev/null || true)
fi
if [ -z "$ZIG" ] || [ ! -x "$ZIG" ]; then
  echo "错误: 未找到 Zig。请设置 ZIG=/path/to/zig，或解压到 /tmp/zig-0.14.1。" >&2
  exit 1
fi
ZIG_VERSION=$("$ZIG" version)
echo "使用 Zig $ZIG_VERSION: $ZIG"

mkdir -p "$BIN_DIR" "$STATE_DIR"
export ZIG_GLOBAL_CACHE_DIR="$CACHE_DIR/zig-global"
export ZIG_LOCAL_CACHE_DIR="$CACHE_DIR/zig-local"
mkdir -p "$ZIG_GLOBAL_CACHE_DIR" "$ZIG_LOCAL_CACHE_DIR"

# 源码指纹：任一 Go 源文件或 go.mod/go.sum 变化都触发重新编译。
source_hash() {
  ( cd "$ROOT" && find cmd internal go.mod go.sum -type f \( -name '*.go' -o -name 'go.mod' -o -name 'go.sum' \) -print0 | LC_ALL=C sort -z | xargs -0 sha256sum | sha256sum | awk '{print $1}' )
}
SRC_HASH=$(source_hash)
echo "源码指纹: $SRC_HASH"

target_fingerprint() {
  printf '%s\n%s\n%s\n%s\n%s\n' "$SRC_HASH" "$ZIG_VERSION" "$1" "$2" "$BUNDLE_VERSION" | sha256sum | awk '{print $1}'
}

build_target() {
  name=$1; goos=$2; goarch=$3; zig_target=$4; out=$5
  fp=$(target_fingerprint "$name" "$zig_target")
  state="$STATE_DIR/$name.fp"
  bin="$BIN_DIR/$out"
  if [ -f "$bin" ] && [ -f "$state" ] && [ "$(cat "$state")" = "$fp" ]; then
    echo "跳过 $name（源码未变化）"
    return 0
  fi
  echo "编译 $name: GOOS=$goos GOARCH=$goarch CC='$ZIG cc -target $zig_target'"
  ( cd "$ROOT" && GOOS="$goos" GOARCH="$goarch" CC="$ZIG cc -target $zig_target" go build -trimpath -ldflags '-s -w' -o "$bin.tmp" ./cmd/repo-wiki )
  mv -f "$bin.tmp" "$bin"
  printf '%s\n' "$fp" > "$state"
  echo "完成 $name: $(wc -c < "$bin" | tr -d ' ') 字节"
}

build_target linux-amd64 linux amd64 x86_64-linux-musl repo-wiki-linux-amd64
build_target windows-amd64 windows amd64 x86_64-windows-gnu repo-wiki-windows-amd64.exe

# 生成单文件包：4096 字节文本头 + 各平台 gzip 数据；offset 相对数据区起点。
build_bundle() {
  tmpdir=$(mktemp -d "${TMPDIR:-/tmp}/rw-bundle.XXXXXX")
  trap 'rm -rf "$tmpdir"' EXIT INT TERM
  gzip -n -9 -c "$BIN_DIR/repo-wiki-linux-amd64" > "$tmpdir/linux-amd64.gz"
  gzip -n -9 -c "$BIN_DIR/repo-wiki-windows-amd64.exe" > "$tmpdir/windows-amd64.gz"

  header="$tmpdir/header.txt"
  {
    printf '# repo-wiki bundle v%s\n' "$BUNDLE_VERSION"
    printf '# name offset length gzip_sha256 binary_size binary_sha256\n'
  } > "$header"

  offset=0
  body="$tmpdir/body.bin"
  : > "$body"
  for entry in "linux-amd64:repo-wiki-linux-amd64:linux-amd64.gz" "windows-amd64:repo-wiki-windows-amd64.exe:windows-amd64.gz"; do
    name=${entry%%:*}; rest=${entry#*:}
    binfile=${rest%%:*}; gzfile=${rest#*:}
    src="$BIN_DIR/$binfile"; gz="$tmpdir/$gzfile"
    length=$(wc -c < "$gz" | tr -d ' ')
    gzip_sha=$(sha256sum "$gz" | awk '{print $1}')
    bin_size=$(wc -c < "$src" | tr -d ' ')
    bin_sha=$(sha256sum "$src" | awk '{print $1}')
    printf '%s %s %s %s %s %s\n' "$name" "$offset" "$length" "$gzip_sha" "$bin_size" "$bin_sha" >> "$header"
    cat "$gz" >> "$body"
    offset=$((offset + length))
  done

  header_size=$(wc -c < "$header" | tr -d ' ')
  if [ "$header_size" -gt "$DATA_START" ]; then
    echo "错误: 包头 $header_size 字节超过 $DATA_START 字节上限" >&2
    exit 1
  fi
  pad=$((DATA_START - header_size))
  printf '%*s' "$pad" '' >> "$header"
  cat "$header" "$body" > "$OUT.tmp"
  mv -f "$OUT.tmp" "$OUT"
  rm -rf "$tmpdir"
  trap - EXIT INT TERM
}

build_bundle

BUNDLE_SHA=$(sha256sum "$OUT" | awk '{print $1}')
printf '%s  repo-wiki.bundle\n' "$BUNDLE_SHA" > "$CACHE_DIR/repo-wiki.bundle.sha256"
echo "生成 $OUT: $(wc -c < "$OUT" | tr -d ' ') 字节"
echo "sha256: $BUNDLE_SHA"
echo "校验清单: $CACHE_DIR/repo-wiki.bundle.sha256"
