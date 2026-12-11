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
  // 迁移计数必须可见：用户看到「indexed 从 8804 掉到 882」时要知道是口径变了，
  // 而不是文件被删了。不报出来就是静默行为变化。
  if (migratedDropped > 0) {
    out.snapshotMigrated = migratedDropped;
    out.migrationNote = migrationNote(migratedDropped);
  }
  // 快照损坏走的正是这条路径（损坏 → 退化成首轮），警告必须在这里附加，
  // 否则 snapshotCorrupt 写对了却对调用方完全不可见，等于没修。
  if (corrupt) { out.snapshotCorrupt = true; out.warning = corrupt; }
  return out;
}

// 移动配对需要两侧都有 hash：removed 侧来自旧快照，added 侧在 buildSnapshot 里恒为 null
// （新增文件没有可继承的旧 hash，compareSnapshots 也不给新增文件补算）。
// 所以配对前先给新增文件补算 hash——这是 detectMoves 唯一的额外 I/O：每个新增文件读一次。
//
// 为什么必须「每次新增都算」，而不是等到「有 removed 时才算」：
// 文件 X 在调用 N 新增（若不算 hash，快照里就是 null），调用 N+1 被改名时，
// removed 侧拿到的 X.hash 是 null → 永远配不上对，移动识别对「新加的文件」整体失效。
// 而这次读取本来就要发生：紧接着的 autoRefresh 会为了分词把同一批文件再读一遍。
// 用一次必然发生的读取换「移动识别对新文件也有效」，是值得的。
async function hashAdded(added, newSnap, targetPath) {
  const { path } = ctx;
  // 并发读：新增文件少时无差别，但「新增一整个模块」时串行读会很慢
  await mapPool(added, FS_CONCURRENCY, async (f) => {
    const meta = newSnap[f];
    if (!meta || meta.hash) return;
    try { meta.hash = await hashFile(path.join(targetPath, f)); } catch (e) { meta.hash = null; }
  });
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
  // 清单截断：项目大、积压久时 changed/added/removed 能到上千条，
  // 返回体 45KB 里 85% 是文件名，agent 读进上下文既慢又挤掉真正要看的
  // affected（哪些知识产物受影响）。这里只截展示，总数用 *Total 字段如实给出，
  // 并在 truncatedNote 里说明怎么取全量——不允许让调用方以为「一共只有 50 条」。
  // 注意 total 用的是**截断前**的真实总数，语义不变。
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
  const { snap: oldSnapRaw, corrupt } = await readSnapshot(snapPath);
  // 口径迁移：旧快照可能是用「只按目录名忽略」的旧口径建的，里面混着 runtime/ 之类的
  // 非源码条目（api.yiqion.cn 实测 8804 条里 7866 条是运行时垃圾）。
  //
  // 必须在比对**之前**剔除，而不是比对之后再过滤 removed：
  // 若直接拿新口径的 newSnap 去比对旧口径的 oldSnap，那 7866 条垃圾会全部落进
  // removed，用户会看到一次「删了 7866 个文件」的假变更——比漏报更糟，
  // 因为无法区分「真的删了」和「口径变了」。剔旧条目属于迁移，不是变更。
  const { snap: oldSnap, dropped: migratedDropped } = migrateSnapshot(oldSnapRaw);
  const isFirst = Object.keys(oldSnap).length === 0;
  const newSnap = await buildSnapshot(targetPath, null, oldSnap);
  if (isFirst) {
    // 首轮全量算内容 hash，后续检测具备内容级复核（排除 touch 误报、捕获同 size 修改）
    await hashAll(newSnap, targetPath);
  }
  const diff = isFirst ? null : await compareSnapshots(oldSnap, newSnap, targetPath);
  // 移动配对前补齐新增文件的 hash（原因见 hashAdded 的说明）
  if (diff && wantMoves) await hashAdded(diff.added, newSnap, targetPath);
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
  if (isFirst) return ok(JSON.stringify(firstPayload(newSnap, corrupt, migratedDropped), null, 2));
  const out = await buildPayload({
    targetPath, diff, oldSnap, newSnap, scope, wantMoves, analyze, refreshResult,
  });
  // 快照损坏必须让调用方看到，不能混在正常返回里
  if (corrupt) { out.snapshotCorrupt = true; out.warning = corrupt; }
  // 迁移计数同样要透出：非首轮也可能首次撞上旧口径快照（升级后第一次调用）
  if (migratedDropped > 0) {
    out.snapshotMigrated = migratedDropped;
    out.migrationNote = migrationNote(migratedDropped);
  }
  return ok(JSON.stringify(out, null, 2));
}
