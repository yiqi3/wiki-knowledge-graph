#!/usr/bin/env node
// wiki CLI：单项目知识库 Web UI 启动与开机自启管理
//   设计：Web UI 展示哪个仓库，由运行 wiki web 命令的目录决定（--target 可覆盖），换项目零配置：
//         cd <项目> && wiki web 即可。MCP endpoint 固定 9112（DSH 连接不变）。
//   wiki web                   前台启动：Web UI 跟随当前目录；MCP 端口若被常驻服务占用则自动只起 Web
//   wiki web --port 8080       指定 MCP 端口
//   wiki web --web-port 8081   指定 Web 端口（被占时自动顺延）
//   wiki web --target <路径>   指定展示的仓库（缺省当前目录），启动前检查是否存在 wiki/
//   wiki service install       注册 systemd 开机自启服务（纯 MCP 常驻，全地址监听）
//   wiki service uninstall     移除开机自启服务
//   wiki service status        查看服务状态
//   wiki --help                帮助
import { spawn, spawnSync } from "node:child_process";
import { cmdCheck, cmdIndex, cmdSync } from "./cli-commands.mjs";
import { installHooks, uninstallHooks, hookStatus } from "./git-hook.mjs";
import { lanIPs, printAccessURLs, portInUse, ensurePortOpen } from "./net-utils.mjs";
import fs from "node:fs";
import net from "node:net";
import os from "node:os";
import path from "node:path";
import { fileURLToPath } from "node:url";

const __dirname = path.dirname(fileURLToPath(import.meta.url));
const REPO_DIR = path.resolve(__dirname, "..");          // 本仓库（server.mjs 所在）
const SERVER_ENTRY = path.join(REPO_DIR, "server.mjs");
const HOST = "0.0.0.0";                                    // 全地址监听
const DEFAULT_PORT = 9112;                                 // MCP 端口（DSH 连接固定用）
const DEFAULT_WEB_PORT = 9113;                             // Web UI 独立端口（与 MCP 分离）
const SERVICE = "wiki-web.service";
const UNIT_PATH = `/etc/systemd/system/${SERVICE}`;

// ---- 参数解析 ----
function parseArgs(argv) {
  const opts = { port: DEFAULT_PORT, webPort: DEFAULT_WEB_PORT, target: null, openPort: false };
  for (let i = 0; i < argv.length; i++) {
    const a = argv[i];
    if (a === "--port") opts.port = Number(argv[++i]);
    else if (a === "--web-port") opts.webPort = Number(argv[++i]);
    else if (a === "--target") opts.target = argv[++i];
    else if (a === "--open-port") opts.openPort = true;
    else if (a === "--help" || a === "-h") { printHelp(); process.exit(0); }
  }
  return opts;
}

// ---- 启动前检查：目标目录必须已生成知识库（存在 wiki/）----
function resolveTarget(target) {
  const t = target ? path.resolve(target) : process.cwd();
  if (!fs.existsSync(path.join(t, "wiki"))) {
    console.error(`✗ ${t} 下未发现 wiki/ 目录（该仓库尚未生成知识库）`);
    console.error(`  请先用 kb_init 生成 Repo Wiki，或 --target 指定已生成的仓库根`);
    process.exit(1);
  }
  return t;
}

function printHelp() {
  console.log(`Repo Wiki CLI（单项目 Web UI 与开机自启）
设计: Web UI 展示哪个仓库由「运行 wiki web 命令的目录」决定（--target 可覆盖），换项目零配置：
      cd <项目> && wiki web 即可；MCP endpoint ${DEFAULT_PORT} 由常驻服务/本进程提供，互不冲突。
用法:
  wiki web [--port <MCP端口>] [--web-port <Web端口>] [--target <仓库根>] [--open-port]
      前台启动（Web UI 跟随当前目录；MCP 端口被常驻服务占用时自动只起 Web，Web 端口被占自动顺延）。
      --target 缺省为当前目录；启动前检查该目录是否存在 wiki/，没有则拒绝启动。
      --open-port 允许用 sudo 自动放行防火墙（默认只检查并提示命令，不改系统配置）。
  wiki service install [--port <MCP端口>]
      注册 systemd 开机自启服务并立即启动（纯 MCP 常驻，全地址监听）。
  wiki service uninstall
      停止并移除开机自启服务。
  wiki service status
      查看服务运行状态。
  wiki --help
      本帮助。`);
}

// 局域网地址展示与防火墙放行已拆到 bin/net-utils.mjs（纯网络探测，与命令分发无关）

// ---- 前台启动 Web UI（Web UI 始终跟随当前目录/--target，换项目零配置） ----
async function cmdWeb(opts) {
  const target = resolveTarget(opts.target);
  const port = opts.port;           // MCP 端口
  let webPort = opts.webPort;       // Web UI 端口（被占时自动顺延）

  // ① MCP 端口已被占用（多为 wiki 服务常驻）→ 本次仅前台启动 Web UI，MCP 交给常驻服务
  const mcpBusy = await portInUse(port);
  if (mcpBusy) {
    console.log(`⚠ MCP 端口 ${port} 已被占用（通常为 wiki 服务常驻），本次仅前台启动 Web UI`);
  }

  // ② Web 端口被占用 → 自动顺延找空闲端口（保证 wiki web 永远一条命令可用）
  let shifted = false, guard = 0;
  while (await portInUse(webPort) && guard++ < 50) { webPort++; shifted = true; }
  if (shifted) console.log(`⚠ Web 端口被占用，已顺延至 ${webPort}`);

  console.log(`Repo Wiki Web UI 启动中…（目标仓库: ${target}，跟随当前目录）`);
  if (!mcpBusy) console.log(`  MCP endpoint: http://127.0.0.1:${port}/mcp`);
  printAccessURLs(webPort);                      // 输出回环 + 所有局域网地址（Web 端口）
  console.log("  （Ctrl+C 停止）");
  ensurePortOpen(webPort, { auto: opts.openPort });   // 默认只检查并提示，不自动改防火墙

  const env = {
    ...process.env,
    WIKI_MCP_PORT: String(port),                 // 始终设置：让 server.mjs 走 HTTP 模式（webOnly 时仅用于触发）
    WIKI_WEB_PORT: String(webPort),
    WIKI_WEB_TARGET: target,
  };
  if (mcpBusy) env.WIKI_WEB_ONLY = "1";          // MCP 由常驻服务提供，本进程只挂 Web UI
  const child = spawn(process.execPath, [SERVER_ENTRY], { env, stdio: "inherit" });
  child.on("exit", (code) => process.exit(code ?? 0));
}

// ---- systemd 开机自启 ----
function systemctl(...args) {
  const r = spawnSync("systemctl", args, { stdio: "inherit" });
  if (r.status !== 0) process.exit(r.status ?? 1);
}

async function cmdService(opts) {
  const sub2 = opts.sub;
  if (sub2 === "install") {
    const port = opts.port;
    const memEnv = process.env.WIKI_MEMORY_DIR ? `Environment=WIKI_MEMORY_DIR=${process.env.WIKI_MEMORY_DIR}\n` : "";
    const unit = `# Repo Wiki MCP（由 wiki service install 生成，项目: ${REPO_DIR}）
[Unit]
Description=Repo Wiki MCP (${REPO_DIR})
After=network.target

[Service]
Type=simple
WorkingDirectory=${REPO_DIR}
Environment=WIKI_MCP_PORT=${port}
Environment=WIKI_DISABLE_WEB=1
${memEnv}ExecStart=${process.execPath} ${SERVER_ENTRY}
Restart=always
RestartSec=3

[Install]
WantedBy=multi-user.target
`;
    fs.writeFileSync(UNIT_PATH, unit, "utf8");
    systemctl("daemon-reload");
    systemctl("enable", SERVICE);
    systemctl("start", SERVICE);
    console.log(`✓ 开机自启服务已注册并启动（wiki-web，MCP 常驻，全地址监听 0.0.0.0:${port}）`);
    console.log(`  MCP endpoint: http://127.0.0.1:${port}/mcp`);
    console.log(`  提示: 本服务仅提供 MCP 常驻（DSH 连接用）；Web UI 由 \`wiki web\` 前台提供（跟随目录）`);
    console.log(`  日志: journalctl -u wiki-web -f`);
  } else if (sub2 === "uninstall") {
    systemctl("stop", SERVICE);
    systemctl("disable", SERVICE);
    try { fs.unlinkSync(UNIT_PATH); } catch (e) { }
    systemctl("daemon-reload");
    // 清理残留 wiki 进程（与 start.sh uninstall 一致）
    spawnSync("pkill", ["-f", `${REPO_DIR}/server.mjs`], { stdio: "ignore" });
    console.log("✓ 已清理：开机自启服务（wiki-web）、残留 wiki 进程");
  } else if (sub2 === "status") {
    spawnSync("systemctl", ["status", SERVICE, "--no-pager", "-l"], { stdio: "inherit" });
  } else {
    printHelp();
    process.exit(1);
  }
}

// ---- main ----
const [cmd, sub] = process.argv.slice(2);
const opts = { ...parseArgs(process.argv.slice(3)), sub };
// 知识库命令：把 MCP 已有能力暴露成 CLI，供 git hook / CI / 脚本调用。
// 退出码语义（供 hook 判断）：0=成功且干净，1=有漂移，2=执行失败。
let exitCode = 0;
switch (cmd) {
  case "web": await cmdWeb(opts); break;
  case "service": await cmdService(opts); break;
  case "check": exitCode = await cmdCheck(process.argv.slice(3)); break;
  case "index": exitCode = await cmdIndex(process.argv.slice(3)); break;
  case "sync": exitCode = await cmdSync(process.argv.slice(3)); break;
  case "hook": {
    // hook 子命令：install / uninstall / status，目标是当前目录（或 --target）的仓库
    const sub2 = process.argv[3];
    const rest = process.argv.slice(4);
    let target = process.cwd();
    const ti = rest.indexOf("--target");
    if (ti >= 0 && rest[ti + 1]) target = path.resolve(rest[ti + 1]);
    if (sub2 === "install") {
      const r = installHooks(target);
      if (!r.ok) { console.error("✗ " + r.error); exitCode = 2; }
      else console.log(`✓ 已安装 git hook：${r.installed.join(", ")}（${r.gitDir}）\n  提交/合并后会自动同步知识库索引，失败不影响 git`);
    } else if (sub2 === "uninstall") {
      const r = uninstallHooks(target);
      if (!r.ok) { console.error("✗ " + r.error); exitCode = 2; }
      else console.log(r.removed.length ? `✓ 已移除：${r.removed.join(", ")}` : "（未安装，无需移除）");
    } else if (sub2 === "status") {
      const r = hookStatus(target);
      if (!r.ok) { console.error("✗ " + r.error); exitCode = 2; }
      else r.hooks.forEach((h) => console.log(`${h.installed ? "✓" : "✗"} ${h.hook}`));
    } else {
      console.error("用法：wiki hook install|uninstall|status [--target <仓库根>]");
      exitCode = 1;
    }
    break;
  }
  default: printHelp(); process.exit(cmd ? 1 : 0);
}
process.exit(exitCode);