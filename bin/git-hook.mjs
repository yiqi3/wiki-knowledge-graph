// bin/git-hook.mjs —— git hook 安装/卸载：让「代码变更自动更新索引」真正落地
//
// 为什么用 git hook 而不是文件 watcher：
//   1. 零常驻成本（watcher 要常驻进程 + inotify 上限）
//   2. 不需要项目注册表（watcher 得先知道要盯哪些仓库，见 docs/AUDIT-AUTOUPDATE.md §1.4）
//   3. 跨客户端通用（客户端 hook 每个客户端都要单独配）
//   4. 语义正确（git 是代码变更的权威信号源，编辑器保存、临时文件都不该触发）
//
// 装的是 post-commit + post-merge：
//   post-commit  每次提交后同步索引
//   post-merge   拉取合并后同步（pull 不产生 commit，post-commit 不会触发）
//
// 设计约束：
//   - **绝不阻塞 git**：hook 失败只警告，退出码恒为 0，否则会卡住用户的提交
//   - **可卸载**：写入带标记的段落，卸载时精确删除，不动用户已有的 hook 内容
//   - **幂等**：重复安装不叠加
import fs from "node:fs";
import path from "node:path";

const MARK_BEGIN = "# >>> repo-wiki auto-sync (由 wiki hook install 管理，勿手改) >>>";
const MARK_END = "# <<< repo-wiki auto-sync <<<";
const HOOKS = ["post-commit", "post-merge"];

// 找 git 目录：支持 worktree（.git 是文件而非目录）
export function resolveGitDir(root) {
  const dotGit = path.join(root, ".git");
  if (!fs.existsSync(dotGit)) return null;
  const st = fs.statSync(dotGit);
  if (st.isDirectory()) return dotGit;
  // worktree：.git 文件内容形如 "gitdir: /path/to/repo/.git/worktrees/xxx"
  const m = fs.readFileSync(dotGit, "utf8").match(/^gitdir:\s*(.+)$/m);
  if (!m) return null;
  const p = m[1].trim();
  return path.isAbsolute(p) ? p : path.resolve(root, p);
}

function hookScript(cliPath) {
  // 用 node 直接调 CLI，不依赖全局 wiki 命令是否在 PATH（hook 的环境变量很干净）
  return [
    MARK_BEGIN,
    "# 提交/合并后同步知识库索引，失败不影响 git 操作",
    `if [ -x "${cliPath}" ] || [ -f "${cliPath}" ]; then`,
    `  node "${cliPath}" sync --quiet || echo "[repo-wiki] 索引同步失败（不影响提交）" >&2`,
    "fi",
    MARK_END,
  ].join("\n");
}

function stripBlock(content) {
  const i = content.indexOf(MARK_BEGIN);
  if (i < 0) return content;
  const j = content.indexOf(MARK_END, i);
  if (j < 0) return content;
  return content.slice(0, i) + content.slice(j + MARK_END.length);
}

export function installHooks(root) {
  const gitDir = resolveGitDir(root);
  if (!gitDir) return { ok: false, error: `不是 git 仓库（未找到 .git）：${root}` };
  const hooksDir = path.join(gitDir, "hooks");
  fs.mkdirSync(hooksDir, { recursive: true });
  // 用绝对路径指向本仓库的 CLI：hook 运行时 cwd 是仓库根，但 PATH 不含全局 bin
  const cliPath = path.resolve(import.meta.dirname, "wiki.mjs");
  const installed = [];
  for (const h of HOOKS) {
    const p = path.join(hooksDir, h);
    let existing = "";
    try { existing = fs.readFileSync(p, "utf8"); } catch (e) { existing = "#!/bin/sh\n"; }
    // 幂等：先剥掉旧的受管段落再写，重复安装不会叠加
    const base = stripBlock(existing).replace(/\s+$/, "") + "\n";
    fs.writeFileSync(p, base + hookScript(cliPath) + "\n", { mode: 0o755 });
    fs.chmodSync(p, 0o755); // 某些 umask 下 writeFile 的 mode 不生效，显式再设一次
    installed.push(h);
  }
  return { ok: true, gitDir, installed };
}

export function uninstallHooks(root) {
  const gitDir = resolveGitDir(root);
  if (!gitDir) return { ok: false, error: `不是 git 仓库：${root}` };
  const removed = [];
  for (const h of HOOKS) {
    const p = path.join(gitDir, "hooks", h);
    if (!fs.existsSync(p)) continue;
    const content = fs.readFileSync(p, "utf8");
    if (!content.includes(MARK_BEGIN)) continue;
    const next = stripBlock(content).replace(/\s+$/, "") + "\n";
    // 只剩 shebang 就删掉整个文件，不留空壳
    if (next.trim() === "#!/bin/sh" || next.trim() === "") fs.unlinkSync(p);
    else fs.writeFileSync(p, next, { mode: 0o755 });
    removed.push(h);
  }
  return { ok: true, gitDir, removed };
}

export function hookStatus(root) {
  const gitDir = resolveGitDir(root);
  if (!gitDir) return { ok: false, error: "不是 git 仓库" };
  const state = HOOKS.map((h) => {
    const p = path.join(gitDir, "hooks", h);
    let on = false;
    try { on = fs.readFileSync(p, "utf8").includes(MARK_BEGIN); } catch (e) { on = false; }
    return { hook: h, installed: on };
  });
  return { ok: true, gitDir, hooks: state };
}
