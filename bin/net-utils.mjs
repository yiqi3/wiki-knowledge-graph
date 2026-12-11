// bin/net-utils.mjs —— 局域网地址展示与防火墙端口放行
//
// 从 bin/wiki.mjs 抽出：这段是纯「网络环境探测 + 系统命令封装」，
// 与 CLI 的命令分发无关，留在主文件里会让它超过 240 行死线。
import net from "node:net";
import os from "node:os";
import { spawnSync } from "node:child_process";

// ---- 局域网 IP / 防火墙端口放行 ----
// 列出所有非回环 IPv4 地址（可能多网卡：eth0/wlan0/docker0 等），回环固定为本机 127.0.0.1
export function lanIPs() {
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
export function printAccessURLs(port) {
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
export function portInUse(port) {
  return new Promise((resolve) => {
    const s = net.connect({ host: "127.0.0.1", port, timeout: 1500 });
    s.on("connect", () => { s.destroy(); resolve(true); });
    s.on("error", () => resolve(false));
    s.on("timeout", () => { s.destroy(); resolve(false); });
  });
}

// 检查防火墙是否放行端口。两者都未启用时视为放行，不做任何处理。
//
// 默认只检查并打印命令提示，**不自动执行 sudo**：启动一个网页界面顺手改系统防火墙规则
// 是越权副作用——用户没同意过改网络配置，而且这一步会卡在 sudo 密码提示上，
// 让「一条命令启动」变成「一条命令卡住」。要自动放行需显式传 { auto: true }。
export function ensurePortOpen(port, { auto = false } = {}) {
  const tcp = `${port}/tcp`;
  const hasRule = (out) => new RegExp(`(^|\\s)${tcp}(\\s|$)`).test(out);

  // ufw
  const ufw = spawnSync("ufw", ["status"], { encoding: "utf8", timeout: 8000 });
  if (ufw.status === 0 && /Status:\s*active/.test(ufw.stdout)) {
    if (hasRule(ufw.stdout)) {
      console.log(`✓ 防火墙已放行 ${tcp}（ufw）`);
      return;
    }
    if (!auto) {
      console.log(`⚠ ufw 已启用但未放行 ${tcp}。局域网访问需要先执行: sudo ufw allow ${tcp}`);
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
    if (!auto) {
      console.log(`⚠ firewalld 未放行 ${tcp}。局域网访问需要先执行: sudo firewall-cmd --permanent --add-port=${tcp} && sudo firewall-cmd --reload`);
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
