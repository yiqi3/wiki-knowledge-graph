// lib/tools/changes.mjs —— 变更检测与知识影响分析（kb_check_changes）
// 旧返回字段一个都不能删（affected.changed/added/removed 被外部流程与 skill 引用），新字段只并行添加
import { ctx } from "./context.mjs";
import { buildSnapshot, hashAll, hashFile, compareSnapshots } from "../snapshot.mjs";
import { buildSourceMap, mapAffected } from "../products.mjs";
import { readSnapshot, migrateSnapshot, writeSnapshot, migrationNote } from "../snapshot-store.mjs";
import { globToRegExp } from "../glob.mjs";
import { detectMoves } from "../move-detect.mjs";
import { analyzeImpact } from "../impact.mjs";
import { loadModuleIndex } from "../prepare/module-index.mjs";
import { loadUnits } from "../prepare/units.mjs";
import { capChangeLists, capAffected, DEFAULT_LIMIT } from "../list-cap.mjs";
import { mapPool, FS_CONCURRENCY } from "../concurrency.mjs";

// 首轮：只建基线（含内容 hash），无历史可比对，不触发索引刷新
function firstPayload(newSnap, corrupt, migratedDropped = 0) {
  const out = {
    first: true,
    indexed: Object.keys(newSnap).length,
    indexSynced: false,
    message: "已建立基线快照（含内容 hash），下次调用开始检测变更；首轮基线无变更可检，未触发索引刷新",
  };
  // 迁移计数必须透出：否则调用方会把口径变化误读成「文件被删了」（静默行为变化）
  if (migratedDropped > 0) {
    out.snapshotMigrated = migratedDropped;
    out.migrationNote = migrationNote(migratedDropped);
  }
  // 快照损坏会退化成首轮走到这条路径，警告必须在这里附加，否则对调用方完全不可见
  if (corrupt) { out.snapshotCorrupt = true; out.warning = corrupt; }
  return out;
}

// 移动配对需要两侧都有 hash：removed 侧来自旧快照，added 侧在 buildSnapshot 里恒为 null。
// 新增文件必须当场补算——否则它下次被改名时 removed 侧 hash 为 null，
// 移动识别对「新加的文件」整体失效。这是 detectMoves 唯一的额外 I/O。
async function hashAdded(added, newSnap, targetPath) {
  const { path } = ctx;
  // 并发读：新增一整个模块时串行读会很慢
  await mapPool(added, FS_CONCURRENCY, async (f) => {
    const meta = newSnap[f];
    if (!meta || meta.hash) return;
    try { meta.hash = await hashFile(path.join(targetPath, f)); } catch (e) { meta.hash = null; }
  });
}

// 移动配对：带上 from 路径的被引用产物，调用方才知道改名后哪些卡片的 source_files 要一起改
function attachMoveProducts(moved, srcMap) {
  return moved.map((m) => {
    const hit = mapAffected([m.from], srcMap);
    return { from: m.from, to: m.to, productsNeedUpdate: hit[m.from] || [] };
  });
}

// 知识影响分析：只在 analyze=true 且确有变更时执行。
// 只读「本次变更命中的产物」，不扫全库产物、不读全库源码——这是它默认关闭的原因。
async function runAnalysis({ targetPath, changed, added, removed, affected, srcMap }) {
  let moduleIndex = null;
  let units = [];
  // 模块表与单元只用于 uncovered 的建议，失败不得让分析整体失败：降级成空即可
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
  // 移动配对按「全量 diff」算再按 scope 过滤：先过滤会让被过滤掉的一侧让配对整体失效。
  // 配对成功后不从 removed/added 剔除（有意偏离审计建议）：只读这两项的既有调用方
  // 若看到「删了文件但 removed 为空」会漏掉知识清理——宁可多报也不漏报。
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
  // 清单截断：积压久时三个清单能到上千条，读进上下文会挤掉真正要看的 affected。
  // 只截展示，total 用截断前的真实总数，不允许让调用方以为「一共只有 50 条」。
  const lists = capChangeLists({ changed, added, removed }, DEFAULT_LIMIT);
  const out = {
    first: false,
    total,
    ...lists,
    // affected 同样按上限截断（每个分类各自的条目数），语义与清单一致
    affected: capAffected(affected, DEFAULT_LIMIT),
    indexSynced,
    message: msg,
  };
  // detectMoves=false 时不产出 moved：让「没开」与「开了没配对成功」在返回值上可区分
  if (wantMoves) out.moved = moved;
  // total === 0 时短路：不做分析，也不白读产物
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
  const { snap: oldSnapRaw, corrupt } = await readSnapshot(snapPath);
  // 口径迁移：旧快照可能混着旧口径下的运行时垃圾，必须在比对**之前**剔除。
  // 比对后再过滤 removed 不够——那批条目会先落进 removed，变成「删了几千个文件」的
  // 假变更，且无法区分「真的删了」与「口径变了」。剔旧条目属于迁移，不是变更。
  const { snap: oldSnap, dropped: migratedDropped } = migrateSnapshot(oldSnapRaw);
  const isFirst = Object.keys(oldSnap).length === 0;
  const newSnap = await buildSnapshot(targetPath, null, oldSnap);
  if (isFirst) {
    // 首轮全量算内容 hash：后续检测才能排除 touch 误报、捕获同 size 修改
    await hashAll(newSnap, targetPath);
  }
  const diff = isFirst ? null : await compareSnapshots(oldSnap, newSnap, targetPath);
  // 移动配对前补齐新增文件的 hash（原因见 hashAdded 的说明）
  if (diff && wantMoves) await hashAdded(diff.added, newSnap, targetPath);
  // 顺序至关重要：必须先确认索引能跟上，再推进快照。
  // 先写快照后刷新时，限频跳过会让快照前进而索引未更新 → 下次检测显示「无变更」，变更永久丢失。
  // 必须包含 added：新建模块/测试是最常见的开发动作，漏掉等于新增文件永远进不了索引。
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
  if (isFirst) return ok(JSON.stringify(firstPayload(newSnap, corrupt, migratedDropped), null, 2));
  const out = await buildPayload({
    targetPath, diff, oldSnap, newSnap, scope, wantMoves, analyze, refreshResult,
  });
  // 快照损坏必须让调用方看到
  if (corrupt) { out.snapshotCorrupt = true; out.warning = corrupt; }
  // 迁移计数同样要透出：非首轮也可能首次撞上旧口径快照
  if (migratedDropped > 0) {
    out.snapshotMigrated = migratedDropped;
    out.migrationNote = migrationNote(migratedDropped);
  }
  return ok(JSON.stringify(out, null, 2));
}
