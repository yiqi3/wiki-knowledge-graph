#!/usr/bin/env bash
# setup.sh —— 兼容入口（旧路径 scripts/setup.sh，保留以便 README/历史调用不失效）
# 全部能力已合并到仓库根 start.sh，本脚本仅转发，参数与行为完全一致：
#   ./scripts/setup.sh install [--target <仓库根>] [--port <端口>]
#   ./scripts/setup.sh uninstall
#   ./scripts/setup.sh status
exec "$(cd "$(dirname "${BASH_SOURCE[0]}")/.." && pwd)/start.sh" "$@"
