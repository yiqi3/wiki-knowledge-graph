#!/bin/bash
# qoder-knowledge MCP 守护进程脚本（仿 phone-control 模式）
# 用法: ./start.sh start|stop|restart|status
# 默认端口 9112，可用环境变量 QODER_MCP_PORT 覆盖
DIR="$(cd "$(dirname "$0")" && pwd)"
PORT="${QODER_MCP_PORT:-9112}"
LOG=/tmp/qoder-knowledge-mcp.log
PIDFILE=/tmp/qoder-knowledge-mcp.pid

start() {
  if [ -f "$PIDFILE" ] && kill -0 "$(cat "$PIDFILE")" 2>/dev/null; then
    echo "已在运行 (pid $(cat "$PIDFILE"), port ${PORT})"
    return 0
  fi
  setsid bash -c "QODER_MCP_PORT=$PORT node $DIR/index.js </dev/null >>$LOG 2>&1 & echo \$! > $PIDFILE"
  sleep 1
  echo "已启动 qoder-knowledge MCP (pid $(cat "$PIDFILE"), port ${PORT})"
}

stop() {
  if [ -f "$PIDFILE" ] && kill -0 "$(cat "$PIDFILE")" 2>/dev/null; then
    kill "$(cat "$PIDFILE")"
    rm -f "$PIDFILE"
    echo "已停止"
  else
    echo "未在运行"
  fi
}

status() {
  if [ -f "$PIDFILE" ] && kill -0 "$(cat "$PIDFILE")" 2>/dev/null; then
    echo "运行中 (pid $(cat "$PIDFILE"), port ${PORT})"
  else
    echo "未运行"
  fi
}

case "${1:-start}" in
  start) start ;;
  stop) stop ;;
  restart) stop; sleep 1; start ;;
  status) status ;;
  *) echo "用法: $0 start|stop|restart|status"; exit 1 ;;
esac
