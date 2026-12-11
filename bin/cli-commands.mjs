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

  // 增量靠变更检测给出「哪些文件变了」。检测结果里的清单是截断过的（返回体会被
  // agent 读进上下文，不能给全量），所以清单一旦被截断就必须退回全量——
  // 只刷前 50 个文件、剩下几百个静默不刷，比全量慢一点危险得多。
  let files = null;
  let fallback = null;
  if (wantIncremental) {
    const d = await detectDrift(root);
    const c = d?.changes;
    if (!c) {
      fallback = "变更检测不可用";
    } else if (c.total === 0) {
      out(opts, "✓ 无变更，无需刷新", { ok: true, incremental: true, vector: { added: 0, updated: 0, removed: 0 }, graph: null });
      return 0;
    } else {
      const listed = (c.changedTotal || 0) + (c.addedTotal || 0) + (c.removedTotal || 0);
      const given = c.changed.length + c.added.length + c.removed.length;
      if (given < listed) fallback = `变更 ${listed} 处，超过清单上限 ${given}`;
      else files = [...c.changed, ...c.added, ...c.removed];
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

// wiki sync —— 一步完成「检测 → 有变更则刷新索引」
// 这是 git hook 应该调的命令：提交后自动让索引跟上代码。
// 刻意不自动写卡片：知识内容需要人/agent 判断，自动生成会产生没人复核的知识。
export async function cmdSync(argv) {
  const opts = parseSubArgs(argv);
  const root = resolveRepoRoot(opts.target);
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
  const r = await refresh(root, { force: true });
  const v = r.vector || {};
  out(opts,
    `✓ 已同步 ${before.changes.total} 处变更：索引 新增 ${v.added || 0} / 更新 ${v.updated || 0} / 移除 ${v.removed || 0}`
      + (before.affectedProducts.length ? `\n  受影响的现有产物：${before.affectedProducts.map((a) => a.product).join("、")}` : "")
      + `\n  下一步：更新上述产物（kb_write_card / kb_write_wiki）`,
    { ok: true, synced: true, changes: before.changes,
      affectedProducts: before.affectedProducts, vector: v });
  return 0;
}
