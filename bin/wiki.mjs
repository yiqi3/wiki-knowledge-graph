#!/usr/bin/env node
// wiki CLI：单项目知识库 Web UI 启动与开机自启管理
//   wiki web                   前台启动 Web UI（监听全地址 0.0.0.0，缺省端口 9112）
//   wiki web --port 8080       指定端口
//   wiki web --target <路径>   指定展示的仓库（缺省当前目录），启动前检查是否存在 wiki/
//   wiki service install       注册 systemd 开机自启服务（指向当前项目，全地址监听）
//   wiki service uninstall     移除开机自启服务
//   wiki service status        查看服务状态
//   wiki --help                帮助
import { spawn, spawnSync } from "node:child_process";
import fs from "node:fs";
import path from "node:path";
import { fileURLToPath } from "node:url";

const __dirname = path.dirname(fileURLToPath(import.meta.url));
const REPO_DIR = path.resolve(__dirname, "..");          // 本仓库（index.js 所在）
const INDEX_JS = path.join(REPO_DIR, "index.js");
const HOST = "0.0.0.0";                                    // 全地址监听
const DEFAULT_PORT = 9112;
const SERVICE = "wiki-web.service";
const UNIT_PATH = `/etc/systemd/system/${SERVICE}`;

// ---- 参数解析 ----
function parseArgs(argv) {
  const opts = { port: DEFAULT_PORT, target: null };
  for (let i = 0; i < argv.length; i++) {
    const a = argv[i];
    if (a === "--port") opts.port = Number(argv[++i]);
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
用法:
  wiki web [--port <端口>] [--target <仓库根>]
      前台启动 Web UI（监听 ${HOST}，缺省端口 ${DEFAULT_PORT}）。
      --target 缺省为当前目录；启动前检查该目录是否存在 wiki/，没有则拒绝启动。
  wiki service install [--port <端口>] [--target <仓库根>]
      注册 systemd 开机自启服务并立即启动（指向当前/指定项目，全地址监听）。
  wiki service uninstall
      停止并移除开机自启服务。
  wiki service status
      查看服务运行状态。
  wiki --help
      本帮助。`);
}

// ---- 前台启动 Web UI ----
async function cmdWeb(opts) {
  const target = resolveTarget(opts.target);
  const port = opts.port;
  console.log(`Repo Wiki Web UI 启动中…（目标仓库: ${target}）`);
  console.log(`  本机:   http://127.0.0.1:${port}/`);
  console.log(`  局域网: http://<本机IP>:${port}/  （Ctrl+C 停止）`);
  const child = spawn(process.execPath, [INDEX_JS], {
    env: { ...process.env, WIKI_MCP_PORT: String(port), WIKI_WEB_TARGET: target },
    stdio: "inherit",
  });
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
    const target = resolveTarget(opts.target);
    const port = opts.port;
    const memEnv = process.env.WIKI_MEMORY_DIR ? `Environment=WIKI_MEMORY_DIR=${process.env.WIKI_MEMORY_DIR}\n` : "";
    const unit = `# Repo Wiki Web UI（由 wiki service install 生成，指向项目: ${target}）
[Unit]
Description=Repo Wiki Web UI (${target})
After=network.target

[Service]
Type=simple
WorkingDirectory=${REPO_DIR}
Environment=WIKI_MCP_PORT=${port}
Environment=WIKI_WEB_TARGET=${target}
${memEnv}ExecStart=${process.execPath} ${INDEX_JS}
Restart=always
RestartSec=3

[Install]
WantedBy=multi-user.target
`;
    fs.writeFileSync(UNIT_PATH, unit, "utf8");
    systemctl("daemon-reload");
    systemctl("enable", SERVICE);
    systemctl("start", SERVICE);
    console.log(`✓ 开机自启服务已注册并启动（wiki-web，监听 ${HOST}:${port}，全地址）`);
    console.log(`  目标仓库: ${target}`);
    console.log(`  本机: http://127.0.0.1:${port}/   局域网: http://<本机IP>:${port}/`);
    console.log(`  日志: journalctl -u wiki-web -f`);
  } else if (sub2 === "uninstall") {
    systemctl("stop", SERVICE);
    systemctl("disable", SERVICE);
    try { fs.unlinkSync(UNIT_PATH); } catch (e) { }
    systemctl("daemon-reload");
    console.log("✓ 已停止并移除开机自启服务（wiki-web）");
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
