// lib/tools/changes.mjs —— 变更检测与知识影响分析（kb_check_changes）
//
// 从 lib/tools/project.mjs 拆出：那个文件已 173 行，加上 analyze / detectMoves / 移动配对
// 会越过 240 行死线。拆分的边界就是职责边界——本文件只负责「检测源码变更并给出影响」，
// 知识库写入（kb_write_*）留在 project.mjs。
//
// 旧返回字段一个都没删（AGENTS.md §2.3 与多个 skill 引用 affected.changed/added/removed），
// 新字段一律并行添加：moved（移动配对）、analysis（知识影响分析）。
import { ctx } from "./context.mjs";
import { buildSnapshot, hashAll, hashFile, compareSnapshots } from "../snapshot.mjs";
import { buildSourceMap, mapAffected } from "../products.mjs";
import { globToRegExp } from "../glob.mjs";
import { detectMoves } from "../move-detect.mjs";
import { analyzeImpact } from "../impact.mjs";
import { loadModuleIndex } from "../prepare/module-index.mjs";
import { loadUnits } from "../prepare/units.mjs";

// 读快照：区分「文件不存在」（真首轮）与「文件损坏」（必须报告）。
// 早期实现把两者都吞成 {}，损坏时静默退化成「首轮建基线」——
// 用户会以为一切正常，而所有历史变更记录已经丢了。
async function readSnapshot(snapPath) {
  const { fs } = ctx;
  try {
    const raw = await fs.readFile(snapPath, "utf8");
    try {
      return { snap: JSON.parse(raw) || {}, corrupt: null };
    } catch (e) {
      return { snap: {}, corrupt: "快照 JSON 解析失败：" + e.message + "（已重建基线，历史变更记录不可恢复）" };
    }
  } catch (e) {
    // 只有 ENOENT 才是真首轮；其它读失败（权限、IO）必须报出来
    if (e.code !== "ENOENT") return { snap: {}, corrupt: "快照读取失败：" + e.message };
    return { snap: {}, corrupt: null };
  }
}

// 快照原子写：tmp + rename。裸 writeFile 中途失败会留下半个 JSON，
// 下次 JSON.parse 失败被 catch 成 {} → 静默退化成「首轮建基线」，变更历史全部丢失。
async function writeSnapshot(snapPath, snap) {
  const { fs, path, ensureDir } = ctx;
  const tmp = snapPath + ".tmp";
  await ensureDir(path.dirname(snapPath));
  await fs.writeFile(tmp, JSON.stringify(snap, null, 0), "utf8");
  await fs.rename(tmp, snapPath);
}

// 首轮：只建基线（含内容 hash），无历史可比对，不触发索引刷新
function firstPayload(newSnap, corrupt) {
  const out = {
    first: true,
    indexed: Object.keys(newSnap).length,
    indexSynced: false,
    message: "已建立基线快照（含内容 hash），下次调用开始检测变更；首轮基线无变更可检，未触发索引刷新",
  };
  // 快照损坏走的正是这条路径（损坏 → 退化成首轮），警告必须在这里附加，
  // 否则 snapshotCorrupt 写对了却对调用方完全不可见，等于没修。
  if (corrupt) { out.snapshotCorrupt = true; out.warning = corrupt; }
  return out;
}

// 移动配对需要两侧都有 hash：removed 侧来自旧快照，added 侧在 buildSnapshot 里是 null
// （新增文件没有可继承的旧 hash，compareSnapshots 也不给新增文件补算）。
// 所以开了移动检测时先给新增文件补算 hash——这是 detectMoves 唯一的额外成本，
// 且只读「新增」这一小撮文件，不是全仓。顺带让快照里的 hash 保持完整：
// 否则一个文件新增时 hash 为 null，等它下次被删除时永远配不上对（移动识别永久失效）。
async function hashAdded(added, newSnap, targetPath) {
  const { path } = ctx;
  for (const f of added) {
    const meta = newSnap[f];
    if (!meta || meta.hash) continue;
    try { meta.hash = await hashFile(path.join(targetPath, f)); } catch (e) { meta.hash = null; }
  }
}

// 移动配对：把 from 路径的被引用产物带上，调用方才知道「改名后哪些卡片的
// source_files 还写着老路径、需要一起改」。配对本身零成本（快照里已有 hash）。
function attachMoveProducts(moved, srcMap) {
  return moved.map((m) => {
    const hit = mapAffected([m.from], srcMap);
    return { from: m.from, to: m.to, productsNeedUpdate: hit[m.from] || [] };
  });
}

// 知识影响分析：只在 analyze=true 且确有变更时执行。
// 成本 = 读「本次变更命中的产物」正文 + 一批 stat + 加载模块表/单元；
// 不扫全库产物、不读全库源码。这就是 analyze 默认关闭的原因（任务书性能要求）。
async function runAnalysis({ targetPath, changed, added, removed, affected, srcMap }) {
  let moduleIndex = null;
  let units = [];
  // 模块表与单元只用于 uncovered 的「建议模块 / 参考卡」；两者失败都不得让分析整体失败，
  // 降级成空即可（缺口报告少一点建议，但引用/过期/悬空三条事实照常给出）。
  try { moduleIndex = await loadModuleIndex(targetPath); } catch (e) { moduleIndex = null; }
  try {
    const u = await loadUnits(targetPath);
    units = u && u.ok ? u.units : [];
  } catch (e) { units = []; }
  return analyzeImpact({ targetPath, changed, added, removed, affected, srcMap, moduleIndex, units });
}

// 变更结果组装：旧字段原样保留，新字段并行添加
async function buildPayload({ targetPath, diff, oldSnap, newSnap, scope, wantMoves, analyze, refreshResult }) {
  const inScope = scope && scope.length
    ? (f) => scope.some((s) => globToRegExp(s).test(f))
    : () => true;
  const changed = diff.changed.filter(inScope);
  const added = diff.added.filter(inScope);
  const removed = diff.removed.filter(inScope);
  const total = changed.length + added.length + removed.length;
  // 反向映射：变更的源码文件 → 受影响的知识产物（卡片/页面），供增量更新精确定位修改点
  const srcMap = await buildSourceMap(targetPath);
  const affected = {
    changed: mapAffected(changed, srcMap),
    added: mapAffected(added, srcMap),
    removed: mapAffected(removed, srcMap),
  };
  // 移动配对按「全量 diff」算再按 scope 过滤：scope 只过滤视角，
  // 若先过滤再配对，被过滤掉的一侧会让配对整体失效（同一文件既在 scope 内又在 scope 外）。
  //
  // ⚠ 与审计 §6.3 的一处有意偏离：审计建议配对成功后「从 removed 剔除老路径、
  // 从 added 剔除新路径」，这里**不剔除**。理由是任务书把向后兼容列为硬要求：
  // 只读 removed/added 的既有调用方（AGENTS.md §2.3 的用法、skill 里的清理流程）
  // 若发现「明明删了文件，removed 却是空的」，会漏掉本该做的知识清理动作——
  // 那是静默行为变化，比多报一条难查得多。moved 已完整承载 from/to，
  // 新调用方按 moved 精确配对即可；宁可多报也不漏报（审计 §6.3 末句同一原则）。
  let moved = [];
  if (wantMoves && (diff.added.length > 0 || diff.removed.length > 0)) {
    const pairs = detectMoves(diff.removed, diff.added, oldSnap, newSnap).moved;
    moved = attachMoveProducts(pairs.filter((m) => inScope(m.from) || inScope(m.to)), srcMap);
  }
  const hasDiff = diff.changed.length > 0 || diff.added.length > 0 || diff.removed.length > 0;
  // 索引已在推进快照前强制刷新过（见 handle 里的顺序说明），这里只回报结果
  const indexSynced = hasDiff ? refreshResult.synced : false;
  const msg = hasDiff
    ? "已按快照检测结果触发索引刷新（向量/图谱以检测结果为准同步更新）"
    : "无变更无需刷新";
  const out = { first: false, total, changed, added, removed, affected, indexSynced, message: msg };
  // detectMoves=false 时不产出 moved：让「没开这项能力」与「开了但没配对成功」
  // 在返回值上可区分（前者字段缺失，后者为空数组）
  if (wantMoves) out.moved = moved;
  // total === 0 时短路：不做分析（任务书性能要求），也不白读产物
  if (analyze && total > 0) {
    out.analysis = await runAnalysis({ targetPath, changed, added, removed, affected, srcMap });
  }
  return out;
}

export async function handle(name, args) {
  if (name !== "kb_check_changes") return null;
  const { ok, fail, autoRefresh, getSnapshotPath } = ctx;
  const { targetPath, scope, analyze = false, detectMoves: wantMoves = true } = args;
  const snapPath = getSnapshotPath(targetPath);
  // 基线始终全量保存：scope 只作检测结果的视角过滤，绝不参与快照写入
  // （否则会污染基线，导致下次全量比对时误报 added）
  const { snap: oldSnap, corrupt } = await readSnapshot(snapPath);
  const isFirst = Object.keys(oldSnap).length === 0;
  const newSnap = await buildSnapshot(targetPath, null, oldSnap);
  if (isFirst) {
    // 首轮全量算内容 hash，后续检测具备内容级复核（排除 touch 误报、捕获同 size 修改）
    await hashAll(newSnap, targetPath);
  }
  const diff = isFirst ? null : await compareSnapshots(oldSnap, newSnap, targetPath);
  // 移动配对前补齐新增文件的 hash（见 hashAdded 的说明）；关掉移动检测时不做这份额外 I/O
  // 只在「可能真有移动」时补算：没有 removed 就无从配对，纯新增时零额外成本。
  // 有 removed 时补算全部新增文件（每个只读一次，且这批文件本来就要被索引刷新读一遍），
  // 换来的是「新增时 hash 即完整」——否则一个新文件在快照里永远 hash=null，
  // 它日后被改名时永远配不上对，移动识别对这个文件永久失效。
  if (diff && wantMoves && diff.removed.length > 0) await hashAdded(diff.added, newSnap, targetPath);
  // 顺序至关重要：必须先确认索引能跟上，再推进快照。
  // 早期实现先写快照、后 autoRefresh，而 autoRefresh 在 5 秒限频内会静默跳过——
  // 结果是快照前进了、索引没更新、下次检测显示「无变更」→ 那批变更永久丢失且无法发现。
  // 必须包含 added：新建模块/新建测试是最常见的开发动作，漏掉它 = 新增文件永远进不了索引。
  const hasDiffEarly = !isFirst
    && (diff.changed.length > 0 || diff.added.length > 0 || diff.removed.length > 0);
  let refreshResult = { synced: true, skipped: false };
  if (hasDiffEarly) refreshResult = await autoRefresh(targetPath, { force: true });
  if (hasDiffEarly && !refreshResult.synced) {
    // 索引没跟上 → 绝不推进快照，让下次调用还能检测到同一批变更
    return fail(JSON.stringify({
      error: "索引刷新失败，快照未推进（下次调用会重新检测到这批变更）",
      detail: refreshResult.error || (refreshResult.skipped ? "刷新被限频跳过" : "未知原因"),
      changed: diff.changed.length, added: diff.added.length, removed: diff.removed.length,
      recovery: "请检查数据库可用性后重试，或运行 kb_index 全量重建",
    }, null, 2));
  }
  await writeSnapshot(snapPath, newSnap);
  if (isFirst) return ok(JSON.stringify(firstPayload(newSnap, corrupt), null, 2));
  const out = await buildPayload({
    targetPath, diff, oldSnap, newSnap, scope, wantMoves, analyze, refreshResult,
  });
  // 快照损坏必须让调用方看到，不能混在正常返回里
  if (corrupt) { out.snapshotCorrupt = true; out.warning = corrupt; }
  return ok(JSON.stringify(out, null, 2));
}
