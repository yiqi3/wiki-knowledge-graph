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
  const opts = { port: DEFAULT_PORT, webPort: DEFAULT_WEB_PORT, target: null };
  for (let i = 0; i < argv.length; i++) {
    const a = argv[i];
    if (a === "--port") opts.port = Number(argv[++i]);
    else if (a === "--web-port") opts.webPort = Number(argv[++i]);
    else if (a === "--target") opts.target = argv[++i];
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
  wiki web [--port <MCP端口>] [--web-port <Web端口>] [--target <仓库根>]
      前台启动（Web UI 跟随当前目录；MCP 端口被常驻服务占用时自动只起 Web，Web 端口被占自动顺延）。
      --target 缺省为当前目录；启动前检查该目录是否存在 wiki/，没有则拒绝启动。
  wiki service install [--port <MCP端口>]
      注册 systemd 开机自启服务并立即启动（纯 MCP 常驻，全地址监听）。
  wiki service uninstall
      停止并移除开机自启服务。
  wiki service status
      查看服务运行状态。
  wiki --help
      本帮助。`);
}

// ---- 局域网 IP / 防火墙端口放行 ----
// 列出所有非回环 IPv4 地址（可能多网卡：eth0/wlan0/docker0 等），回环固定为本机 127.0.0.1
function lanIPs() {
  const list = [];
  const ifaces = os.networkInterfaces();
  for (const name of Object.keys(ifaces)) {
    for (const a of ifaces[name] || []) {
      if ((a.family === "IPv4" || a.family === 4) && !a.internal) {
        list.push({ name, address: a.address });
      }
    }
  }
  return list;
}

// 输出所有访问地址：回环 + 每个局域网 IP 一行（带网卡名便于区分）
function printAccessURLs(port) {
  console.log(`  本机:   http://127.0.0.1:${port}/`);
  const ips = lanIPs();
  if (ips.length === 0) {
    console.log(`  局域网: http://<本机IP>:${port}/`);
  } else {
    for (const { name, address } of ips) {
      console.log(`  局域网 (${name}): http://${address}:${port}/`);
    }
  }
}

// 探测端口是否已被占用（连接本机回环判断，供自动避让使用）
function portInUse(port) {
  return new Promise((resolve) => {
    const s = net.connect({ host: "127.0.0.1", port, timeout: 1500 });
    s.on("connect", () => { s.destroy(); resolve(true); });
    s.on("error", () => resolve(false));
    s.on("timeout", () => { s.destroy(); resolve(false); });
  });
}

// 检查防火墙是否放行端口，未放行则自动放行（ufw / firewalld；需要 sudo）。
// 两者都未启用时视为放行，不做任何处理。
function ensurePortOpen(port) {
  const tcp = `${port}/tcp`;
  const hasRule = (out) => new RegExp(`(^|\\s)${tcp}(\\s|$)`).test(out);

  // ufw
  const ufw = spawnSync("ufw", ["status"], { encoding: "utf8", timeout: 8000 });
  if (ufw.status === 0 && /Status:\s*active/.test(ufw.stdout)) {
    if (hasRule(ufw.stdout)) {
      console.log(`✓ 防火墙已放行 ${tcp}（ufw）`);
      return;
    }
    console.log(`⚠ 检测到 ufw 已启用但未放行 ${tcp}，尝试自动放行…`);
    const r = spawnSync("sudo", ["ufw", "allow", tcp], { stdio: "inherit" });
    if (r.status === 0) console.log(`✓ 已放行 ${tcp}（ufw）`);
    else console.error(`✗ 自动放行失败，请手动执行: sudo ufw allow ${tcp}`);
    return;
  }

  // firewalld
  const fw = spawnSync("firewall-cmd", ["--state"], { encoding: "utf8", timeout: 8000 });
  if (fw.status === 0 && fw.stdout.trim() === "running") {
    const q = spawnSync("firewall-cmd", ["--query-port", tcp], { encoding: "utf8", timeout: 8000 });
    if (q.status === 0) {
      console.log(`✓ 防火墙已放行 ${tcp}（firewalld）`);
      return;
    }
    console.log(`⚠ 检测到 firewalld 未放行 ${tcp}，尝试自动放行…`);
    const r1 = spawnSync("sudo", ["firewall-cmd", "--permanent", "--add-port", tcp], { stdio: "inherit" });
    const r2 = spawnSync("sudo", ["firewall-cmd", "--reload"], { stdio: "inherit" });
    if (r1.status === 0 && r2.status === 0) console.log(`✓ 已放行 ${tcp}（firewalld）`);
    else console.error(`✗ 自动放行失败，请手动执行: sudo firewall-cmd --permanent --add-port=${tcp} && sudo firewall-cmd --reload`);
    return;
  }

  // 无 ufw / firewalld，或均未启用：默认放行
}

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
  ensurePortOpen(webPort);   // 检查 Web 端口放行，未放行自动放行（ufw / firewalld）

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
switch (cmd) {
  case "web": await cmdWeb(opts); break;
  case "service": await cmdService(opts); break;
  default: printHelp(); process.exit(cmd ? 1 : 0);
}
