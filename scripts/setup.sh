#!/usr/bin/env bash
# =============================================================================
# Repo Wiki setup.sh —— 一键配置：全局命令注册 + 开机自启动（全地址监听）
#
# 用法:
#   ./scripts/setup.sh install                      # 注册 wiki 命令 + 开机自启（展示当前目录）
#   ./scripts/setup.sh install --target /path/repo  # 指定展示的仓库根
#   ./scripts/setup.sh install --port 8080          # 指定端口（缺省 9112）
#   ./scripts/setup.sh uninstall                    # 停止并移除自启服务 + 移除全局命令
#   ./scripts/setup.sh status                       # 查看服务状态
#
# 说明:
#   - 全局命令注册到 npm 全局 bin（npm prefix -g），ln -s 软链到 bin/wiki.mjs
#   - 开机自启用 systemd（/etc/systemd/system/wiki-web.service，Restart=always）
#   - 监听 0.0.0.0（全地址），本机与局域网均可访问
#   - install 前检查目标目录是否存在 wiki/（未生成知识库则拒绝）
# =============================================================================
set -euo pipefail

REPO_DIR="$(cd "$(dirname "${BASH_SOURCE[0]}")/.." && pwd)"
INDEX_JS="$REPO_DIR/index.js"
WIKI_BIN="$REPO_DIR/bin/wiki.mjs"
HOST="0.0.0.0"
PORT="${WIKI_PORT:-9112}"
TARGET="${WIKI_TARGET:-$(pwd)}"
SERVICE="wiki-web"
UNIT="/etc/systemd/system/${SERVICE}.service"

usage() {
  sed -n '3,14p' "$0" | sed 's/^# \{0,2\}//'
}

# ---------- 工具函数 ----------
info()  { echo -e "\033[32m✓\033[0m $*"; }
warn()  { echo -e "\033[33m⚠\033[0m $*"; }
die()   { echo -e "\033[31m✗\033[0m $*" >&2; exit 1; }

need_root() {
  [ "$(id -u)" = "0" ] || die "需要 root 权限（写入 /etc/systemd/system 与 npm 全局 bin），请用 sudo 运行"
}

# ---------- 1) 注册全局命令 ----------
register_command() {
  local npm_bin
  npm_bin="$(npm prefix -g 2>/dev/null)/bin" || npm_bin="/usr/local/bin"
  mkdir -p "$npm_bin"
  chmod +x "$WIKI_BIN"
  ln -sf "$WIKI_BIN" "$npm_bin/wiki"
  # 若 npm bin 不在 PATH，补一个 /usr/local/bin 软链兜底
  case ":$PATH:" in
    *":$npm_bin:"*) ;;
    *) ln -sf "$WIKI_BIN" /usr/local/bin/wiki 2>/dev/null || true ;;
  esac
  info "全局命令已注册: $(command -v wiki || echo "$npm_bin/wiki")"
}

# ---------- 2) 解析目标并检查 wiki/ ----------
resolve_target() {
  TARGET="$(cd "$TARGET" && pwd)" 2>/dev/null || die "目标目录不存在: $TARGET"
  [ -d "$TARGET/wiki" ] || die "$TARGET 下未发现 wiki/（未生成知识库），请先 kb_init 生成，或用 --target 指定已生成的仓库根"
  info "展示仓库: $TARGET"
}

# ---------- 3) systemd 开机自启 ----------
service_install() {
  local mem_env=""
  [ -n "${WIKI_MEMORY_DIR:-}" ] && mem_env="Environment=WIKI_MEMORY_DIR=${WIKI_MEMORY_DIR}"
  cat > "$UNIT" <<EOF
# Repo Wiki Web UI（由 setup.sh install 生成，指向项目: ${TARGET}）
[Unit]
Description=Repo Wiki Web UI (${TARGET})
After=network.target

[Service]
Type=simple
WorkingDirectory=${REPO_DIR}
Environment=WIKI_MCP_PORT=${PORT}
Environment=WIKI_WEB_TARGET=${TARGET}
${mem_env}
ExecStart=$(command -v node) ${INDEX_JS}
Restart=always
RestartSec=3

[Install]
WantedBy=multi-user.target
EOF
  systemctl daemon-reload
  systemctl enable "$SERVICE"
  systemctl start "$SERVICE"
  info "开机自启服务已注册并启动（wiki-web，监听 ${HOST}:${PORT}，全地址）"
  echo "  本机:   http://127.0.0.1:${PORT}/"
  echo "  局域网: http://<本机IP>:${PORT}/"
  echo "  日志:   journalctl -u wiki-web -f"
}

service_uninstall() {
  need_root
  systemctl stop "$SERVICE" 2>/dev/null || true
  systemctl disable "$SERVICE" 2>/dev/null || true
  rm -f "$UNIT"
  systemctl daemon-reload 2>/dev/null || true
  # 移除全局命令
  local npm_bin
  npm_bin="$(npm prefix -g 2>/dev/null)/bin" || npm_bin="/usr/local/bin"
  rm -f "$npm_bin/wiki" /usr/local/bin/wiki
  info "已停止并移除自启服务（wiki-web）与全局命令（wiki）"
}

service_status() {
  systemctl status "$SERVICE" --no-pager -l || true
}

# ---------- 参数解析 ----------
ACTION="${1:-install}"
shift || true
while [ $# -gt 0 ]; do
  case "$1" in
    --target) TARGET="$2"; shift 2 ;;
    --port)   PORT="$2";   shift 2 ;;
    *) die "未知参数: $1（$0 --help）" ;;
  esac
done

case "$ACTION" in
  install)
    need_root
    resolve_target   # 先检查 wiki/ 存在，未生成知识库则拒绝（不留下任何副作用）
    register_command
    service_install
    ;;
  uninstall)
    service_uninstall
    ;;
  status)
    service_status
    ;;
  --help|-h|help)
    usage
    ;;
  *)
    die "未知操作: $ACTION（install|uninstall|status）"
    ;;
esac
