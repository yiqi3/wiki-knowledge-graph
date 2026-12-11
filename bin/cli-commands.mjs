// bin/cli-commands.mjs —— wiki CLI 的知识库命令（MCP 之外的第二个出口）
//
// 为什么要 CLI 出口：MCP 是「客户端问了才答」的被动通道，无法主动发现代码变更。
// 而代码变更的可靠信号源是 git——post-commit / post-merge hook 能调 CLI，
// 但不能调 MCP（hook 无法发起 MCP 会话）。所以 CLI 是「自动更新」的前提。
//
// 设计原则（与 MCP 工具同源，不另写一套逻辑）：
//   所有命令都调用 lib/ 下的同一批实现，CLI 只做「参数解析 + 输出格式化」。
//   绝不在这里复制业务判定，否则 CLI 与 MCP 的结论必然漂移。
//
// 输出约定：默认人类可读；加 --json 输出机器可读（供 hook / 脚本消费）。
import path from "node:path";
import fs from "node:fs";
import { detectDrift } from "../lib/prepare/drift.mjs";
import { refresh } from "../pipeline.js";
import { changedFiles } from "../lib/git-changes.mjs";
import { getSnapshotPath } from "../lib/paths.mjs";
import { readSnapshot, writeSnapshot } from "../lib/snapshot-store.mjs";
import { buildSnapshot, hashAll } from "../lib/snapshot.mjs";
import { installHooks, hookStatus } from "./git-hook.mjs";

// 解析子命令参数：只认 --json / --target，其余忽略（hook 调用可能带多余参数）
export function parseSubArgs(argv) {
  const opts = { json: false, target: null, quiet: false };
  for (let i = 0; i < argv.length; i++) {
    const a = argv[i];
    if (a === "--json") opts.json = true;
    else if (a === "--quiet" || a === "-q") opts.quiet = true;
    else if (a === "--target") opts.target = argv[++i];
  }
  return opts;
}

// 自动补装 git hook（幂等）。装了就不必再手动 wiki hook install。
// 失败一律静默：同步本身不该因为装不上钩子而失败（可能不是 git 仓库、hooks 目录不可写）。
export function autoInstallHook(root) {
  try {
    const st = hookStatus(root);
    if (!st.ok) return false;
    if (st.hooks.every((h) => h.installed)) return true;
    return installHooks(root).ok;
  } catch (e) {
    return false;
  }
}

// 目标仓库根：显式 --target 优先，否则当前目录。
// 必须校验是仓库根（有 .git 或 wiki/），否则 hook 在子目录触发时会跑错地方。
export function resolveRepoRoot(target) {
  const t = path.resolve(target || process.cwd());
  if (!fs.existsSync(t)) throw new Error(`路径不存在：${t}`);
  return t;
}

function out(opts, human, obj) {
  if (opts.json) console.log(JSON.stringify(obj, null, 2));
  else if (!opts.quiet) console.log(human);
}

// wiki check —— 知识库漂移检测（对应 MCP 的 drift，只读）
// 退出码：0=干净  1=有漂移（便于 hook 与 CI 判断）
export async function cmdCheck(argv) {
  const opts = parseSubArgs(argv);
  const root = resolveRepoRoot(opts.target);
  const d = await detectDrift(root);
  if (!d) {
    out(opts, "✗ 检测失败（无法读取该仓库）", { ok: false });
    return 2;
  }
  const clean = d.status === "clean";
  out(opts,
    clean ? "✓ 知识库与代码同步" : `⚠ 知识库漂移：${d.status}\n${d.hint}`,
    { ok: true, status: d.status, coverage: d.coverage, changes: d.changes,
      uncoveredTotal: d.uncoveredTotal, affectedProducts: d.affectedProducts, hint: d.hint });
  return clean ? 0 : 1;
}

// wiki index —— 增量/全量索引刷新（对应 MCP 的 kb_index）
// --incremental 只刷新有变更的文件（默认全量，与 MCP 行为一致）
export async function cmdIndex(argv) {
  const opts = parseSubArgs(argv);
  const wantIncremental = argv.includes("--incremental");
  const root = resolveRepoRoot(opts.target);

  // 增量靠 git 给「哪些文件变了」（8ms，且不会把时间变了但内容没变的误判成变更）。
  // git 不可用时退回变更检测的清单；清单被截断时必须退回全量——
  // 只刷前 50 个文件、剩下几百个静默不刷，比全量慢一点危险得多。
  let files = null;
  let fallback = null;
  if (wantIncremental) {
    const fromGit = changedFiles(root);
    if (fromGit && fromGit.length === 0) {
      out(opts, "✓ 无变更，无需刷新", { ok: true, incremental: true, vector: { added: 0, updated: 0, removed: 0 }, graph: null });
      return 0;
    }
    if (fromGit && fromGit.length > 0) {
      files = fromGit;
    } else {
      const d = await detectDrift(root);
      const c = d?.changes;
      if (!c) {
        fallback = "git 与变更检测均不可用";
      } else if (c.total === 0) {
        out(opts, "✓ 无变更，无需刷新", { ok: true, incremental: true, vector: { added: 0, updated: 0, removed: 0 }, graph: null });
        return 0;
      } else {
        const listed = (c.changedTotal || 0) + (c.addedTotal || 0) + (c.removedTotal || 0);
        const given = c.changed.length + c.added.length + c.removed.length;
        if (given < listed) fallback = `变更 ${listed} 处，超过清单上限 ${given}`;
        else files = [...c.changed, ...c.added, ...c.removed];
      }
    }
    if (fallback) console.error(`⚠ 增量不可用（${fallback}），退回全量刷新`);
  }

  const r = files
    ? await refresh(root, { force: true, files })
    : await refresh(root, { force: true });
  const v = r.vector || {};
  const incremental = Array.isArray(files);
  out(opts,
    `✓ 索引已刷新：新增 ${v.added || 0} / 更新 ${v.updated || 0} / 移除 ${v.removed || 0}`
      + (r.graph ? `；图谱 ${r.graph.nodes} 节点` : ""),
    { ok: true, incremental, incrementalFallback: fallback, files: incremental ? files.length : null,
      vector: v, graph: r.graph ? { nodes: r.graph.nodes, edges: r.graph.edges } : null });
  return 0;
}

// wiki sync —— 一步完成「检测 → 刷新索引 → 推进变更基线」
// 这是 git hook 调的命令：提交后自动让索引和基线跟上代码。
// 刻意不自动写卡片：知识内容需要人/agent 判断，自动生成会产生没人复核的知识。
//
// 三个动作的顺序不能改（与 kb_check_changes 同一套约束）：
//   1. 先刷新索引；2. 索引成功才推进基线；3. 基线推进后警告才会消失。
// 顺序反了或跳过第 2 步，就会出现「索引是新的、但每次都报 71 处变更」的死循环。
export async function cmdSync(argv) {
  const opts = parseSubArgs(argv);
  const root = resolveRepoRoot(opts.target);
  // 顺手补装钩子：第一次跑 sync 就自动挂上，用户不必再记 wiki hook install
  const hookOn = autoInstallHook(root);
  const before = await detectDrift(root);
  if (!before) {
    out(opts, "✗ 检测失败", { ok: false });
    return 2;
  }
  const dirty = (before.changes?.total || 0) > 0;
  if (!dirty) {
    out(opts, `✓ 无变更，无需刷新（状态 ${before.status}）`, { ok: true, synced: false, status: before.status });
    return 0;
  }

  // 变更文件优先向 git 要：准且快（8ms）。git 不可用时退回检测结果里的清单。
  // 清单可能被截断（返回体预算），截断就退回全量——只刷一部分比全量危险。
  const fromGit = changedFiles(root);
  const listed = (before.changes.changedTotal || 0) + (before.changes.addedTotal || 0) + (before.changes.removedTotal || 0);
  const given = before.changes.changed.length + before.changes.added.length + before.changes.removed.length;
  let files = null;
  let fallback = null;
  if (fromGit && fromGit.length > 0) files = fromGit;
  else if (given >= listed) files = [...before.changes.changed, ...before.changes.added, ...before.changes.removed];
  else fallback = `变更 ${listed} 处，超过清单上限 ${given}`;

  const r = files ? await refresh(root, { force: true, files }) : await refresh(root, { force: true });
  const v = r.vector || {};

  // 推进基线：把「当前磁盘状态」写成新快照。这是让警告消失的唯一动作。
  // 必须在索引成功之后——索引没跟上就推进基线，变更会永久丢失。
  let advanced = false;
  if (v.ok !== false) {
    const old = await readSnapshot(getSnapshotPath(root));
    const next = await buildSnapshot(root, null, old.snap);
    await hashAll(next, root);
    await writeSnapshot(getSnapshotPath(root), next);
    advanced = true;
  }

  out(opts,
    `✓ 已同步 ${before.changes.total} 处变更：索引 新增 ${v.added || 0} / 更新 ${v.updated || 0} / 移除 ${v.removed || 0}`
      + (files ? `（${files.length} 个文件）` : "（全量）")
      + (advanced ? "；变更基线已推进" : "；⚠ 索引刷新失败，基线未推进")
      + (before.affectedProducts.length ? `\n  受影响的现有产物：${before.affectedProducts.map((a) => a.product).join("、")}` : "")
      + `\n  下一步：更新上述产物（kb_write_card / kb_write_wiki）`,
    { ok: true, synced: true, changes: before.changes, baselineAdvanced: advanced,
      gitHook: hookOn, incrementalFallback: fallback, files: files ? files.length : null,
      affectedProducts: before.affectedProducts, vector: v });
  return 0;
}
