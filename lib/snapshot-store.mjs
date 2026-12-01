// lib/snapshot-store.mjs —— 快照的持久化：读 / 口径迁移 / 原子写
//
// 从 lib/tools/changes.mjs 拆出：那边加上口径迁移后到 230 行，
// 已进 200–240 区间。拆分边界是职责边界——本文件只管「快照怎么落盘、怎么读回来」，
// 变更比对与影响分析留在 changes.mjs。两者可以各自独立测试。
import { ctx } from "./tools/context.mjs";
import { isSourceFile } from "./source-set.mjs";
import { ownerOf, chownQuiet } from "./owner.mjs";

// 读快照：区分「文件不存在」（真首轮）与「文件损坏」（必须报告）。
// 早期实现把两者都吞成 {}，损坏时静默退化成「首轮建基线」——
// 用户会以为一切正常，而所有历史变更记录已经丢了。
export async function readSnapshot(snapPath) {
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

// 旧快照口径迁移：剔除非源码条目，返回剔除数量供调用方报告。
//
// 为什么需要：过滤规则收紧后，旧快照里已有的垃圾条目不会自动消失。
// 若不处理，它们会以两种方式持续污染：
//   1. 每次比对都要 stat 上万个编译缓存（性能）
//   2. 一旦这些文件被清掉（如 go clean -cache），会报出巨量 removed 假变更
//
// 必须在比对**之前**剔除，而不是比对之后再过滤 removed：
// 若直接拿新口径的 newSnap 去比对旧口径的 oldSnap，那批垃圾会全部落进 removed，
// 用户会看到一次「删了上万个文件」的假变更——比漏报更糟，
// 因为无法区分「真的删了」和「口径变了」。剔旧条目属于迁移，不是变更。
// 剔除是幂等的：新口径建出的快照再过一遍，剔除数为 0。
export function migrateSnapshot(snap) {
  const out = {};
  let dropped = 0;
  for (const [f, meta] of Object.entries(snap || {})) {
    if (isSourceFile(f)) out[f] = meta;
    else dropped++;
  }
  return { snap: out, dropped };
}

// 快照原子写：tmp + rename。裸 writeFile 中途失败会留下半个 JSON，
// 下次 JSON.parse 失败被 catch 成 {} → 静默退化成「首轮建基线」，变更历史全部丢失。
//
// 属主保持（实测隐患，2026-12-02）：MCP 服务以 root 运行，而被索引的项目目录
// 属主是 www。新写的快照文件会变成 root:root，www 用户（宝塔面板 / 站点进程）
// 随后读不到也改不了，下次以 www 身份跑工具就直接 EACCES。
// 所以：写入前记录目标文件原有属主，写完后原样恢复；文件本来不存在则跟随父目录属主。
export async function writeSnapshot(snapPath, snap) {
  const { fs, path, ensureDir } = ctx;
  const tmp = snapPath + ".tmp";
  await ensureDir(path.dirname(snapPath));
  // 属主必须在 rename 之前定好：rename 之后原文件已被替换，就取不到旧属主了
  const owner = await ownerOf(snapPath);
  await fs.writeFile(tmp, JSON.stringify(snap, null, 0), "utf8");
  await chownQuiet(tmp, owner);
  await fs.rename(tmp, snapPath);
}

// 迁移说明文案：用户看到「indexed 从 8804 掉到 882」时要知道是口径变了，
// 而不是文件被删了。不报出来就是静默行为变化。
export function migrationNote(dropped) {
  return "旧快照有 " + dropped + " 条非源码条目（运行时缓存/日志等）已按新口径剔除，不计入变更";
}
