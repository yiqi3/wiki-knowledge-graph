#!/usr/bin/env bash
# =============================================================================
# start.sh —— Repo Wiki 一键配置：设置开机自启动 + 注册全局命令（纯 MCP 常驻）
#
# 职责（仅此 3 项）:
#   1) 设置开机自启动: systemd（/etc/systemd/system/wiki-web.service，Restart=always，
#      全地址监听 0.0.0.0），以【纯 MCP 服务】常驻（WIKI_DISABLE_WEB=1）——
#      不负责 Web UI；查看任意项目 Web UI 是 `wiki web` 命令的事（跟随所在目录）
#   2) 注册全局命令: 只把 bin/wiki.mjs 软链为全局 wiki 命令（npm prefix -g 与
#      /usr/local/bin 兜底），安装流程本身不调用它
#   3) 自动识别 wiki 项目所在（不硬编码）: REPO_DIR 由脚本自身位置推导，
#      用于设置开机自启（ExecStart 指向本项目的 server.mjs）与注册指向（软链到本项目的 bin/wiki.mjs）
#
# 用法:
#   ./start.sh                                    # 直接完成：开机自启动 + 命令注册（本项目，推荐）
#   ./start.sh install [--port <MCP端口>]         # 显式写法，可指定 MCP 端口（缺省 9112）
#   ./start.sh uninstall                          # 清理：开机自启 + 残留 wiki 进程 + 全局命令
#   ./start.sh status                             # 查看服务状态
#   ./start.sh --help                             # 帮助
# =============================================================================
set -euo pipefail

REPO_DIR="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd)"   # 自动识别本项目根，不硬编码
WIKI_BIN="$REPO_DIR/bin/wiki.mjs"
SERVER_ENTRY="$REPO_DIR/server.mjs"
PORT="${WIKI_PORT:-9112}"                                  # MCP 端口（DSH 连接固定用）
SERVICE="wiki-web"
UNIT="/etc/systemd/system/${SERVICE}.service"

usage() {
  cat <<'EOF'
用法:
  ./start.sh                                    直接完成：开机自启动 + 命令注册（本项目，推荐）
  ./start.sh install [--port <MCP端口>]         显式写法，可指定 MCP 端口（缺省 9112）
  ./start.sh uninstall                          清理：开机自启 + 残留 wiki 进程 + 全局命令
  ./start.sh status                             查看服务状态
  ./start.sh --help                             帮助

本脚本只做 3 件事：① 设置开机自启（纯 MCP 常驻）② 注册全局 wiki 命令
                  ③ 自动识别本项目目录用于前两者的指向
Web UI 由 `wiki web` 命令提供：在任意项目目录执行即可展示该项目（跟随目录）。
EOF
}

info() { echo -e "\033[32m✓\033[0m $*"; }
warn() { echo -e "\033[33m⚠\033[0m $*"; }
die()  { echo -e "\033[31m✗\033[0m $*" >&2; exit 1; }

need_root() {
  [ "$(id -u)" = "0" ] || die "需要 root 权限（写入 /etc/systemd/system 与全局 bin），请用 sudo 运行"
}

# ---------- 1) 注册全局命令（只注册，不在本脚本中调用） ----------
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
  info "全局命令已注册: $(command -v wiki || echo "$npm_bin/wiki")（仅注册，安装流程不调用）"
  echo "  之后在任意项目目录打开终端输入 \`wiki web\` 即可前台启动该项目的 Web UI（依赖终端存活）"
}

# ---------- 2) systemd 开机自启（纯 MCP 常驻服务，不挂 Web UI） ----------
service_install() {
  local mem_env=""
  [ -n "${WIKI_MEMORY_DIR:-}" ] && mem_env="Environment=WIKI_MEMORY_DIR=${WIKI_MEMORY_DIR}"
  cat > "$UNIT" <<EOF
# Repo Wiki MCP（由 start.sh install 生成，项目: ${REPO_DIR}）
[Unit]
Description=Repo Wiki MCP (${REPO_DIR})
After=network.target

[Service]
Type=simple
WorkingDirectory=${REPO_DIR}
Environment=WIKI_MCP_PORT=${PORT}
Environment=WIKI_DISABLE_WEB=1
${mem_env}
ExecStart=$(command -v node) ${SERVER_ENTRY}
Restart=always
RestartSec=3

[Install]
WantedBy=multi-user.target
EOF
  systemctl daemon-reload
  systemctl enable "$SERVICE"
  systemctl start "$SERVICE"
  info "开机自启服务已注册并启动（wiki-web，MCP 常驻，全地址监听 0.0.0.0:${PORT}）"
  echo "  MCP endpoint: http://127.0.0.1:${PORT}/mcp"
  echo "  提示: 本服务仅提供 MCP 常驻（DSH 连接用）；Web UI 由 \`wiki web\` 前台提供（跟随目录）"
  echo "  日志: journalctl -u wiki-web -f"
}

service_uninstall() {
  need_root
  # ① 清理开机自启动：停服务 + 禁用 + 删除 unit
  systemctl stop "$SERVICE" 2>/dev/null || true
  systemctl disable "$SERVICE" 2>/dev/null || true
  rm -f "$UNIT"
  systemctl daemon-reload 2>/dev/null || true
  # ② 杀掉所有仍在运行的 wiki 进程（systemd 停掉后，前台 wiki web / 手动启动的残留一并清理）
  pkill -f "${REPO_DIR}/server.mjs" 2>/dev/null || true
  sleep 0.5
  # ③ 清理命令注册：移除全局命令软链
  local npm_bin
  npm_bin="$(npm prefix -g 2>/dev/null)/bin" || npm_bin="/usr/local/bin"
  rm -f "$npm_bin/wiki" /usr/local/bin/wiki
  info "已清理：开机自启服务（wiki-web）、全局命令（wiki）、残留 wiki 进程"
  echo "  提示: 若 DSH 的 wiki MCP 连接由此服务提供，卸载后该连接将断开"
}

service_status() {
  systemctl status "$SERVICE" --no-pager -l || true
}

# ---------- 参数解析 ----------
ACTION="${1:-install}"
shift || true
while [ $# -gt 0 ]; do
  case "$1" in
    --port) PORT="$2"; shift 2 ;;
    *) die "未知参数: $1（$0 --help）" ;;
  esac
done

case "$ACTION" in
  install)
    need_root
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
