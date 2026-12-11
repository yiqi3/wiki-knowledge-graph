// lib/prepare/drift.mjs —— 知识库漂移检测（只读）
//
// 解决的问题（用户实测反馈的两条）：
//   ① 代码改了，AI 不主动更新知识库；
//   ② 知识库缺某块、但源码里有，AI 不回去补。
//
// 根因不在 AI 懒惰，而在**信号不存在**：kb_search / kb_prepare 这两个 AI 必调的工具
// 返回里没有任何「你该更新知识库了」的信息，agent 无从得知，自然不会去做。
// 本模块只做一件事：把「漂移事实」算出来，交给调用方拼进返回值。
//
// 三条不可动摇的边界：
//   1. **只读**。绝不写快照、绝不刷新索引、绝不调用 pipeline.refresh。
//      原因：kb_search 的既有契约是「只读，不触发刷新」（见 lib/tools/search.mjs 注释
//      与 pipeline.js 头注释），无写权限环境靠这条契约才能正常检索。违反它会让检索失败。
//   2. **不推进快照**。这与 kb_check_changes 的分工是刻意的：
//      若这里也推进快照，agent 看一眼检索结果就把「未同步」标记消费掉了，
//      之后永远检测不到——这正是审计 P0-1/G-A 修过的「静默丢失」模式，不能再造一次。
//   3. **失败静默降级**。检测是附加信息，任何异常都返回 null，绝不让检索整体失败。
import fs from "fs/promises";
import path from "path";
import fg from "fast-glob";
import { getSnapshotPath } from "../paths.mjs";
import { buildSnapshot, compareSnapshots } from "../snapshot.mjs";
import { buildSourceMap, mapAffected, collectSourceFiles } from "../products.mjs";
import { driftHintOf } from "./drift-hint.mjs";
import { capList } from "../list-cap.mjs";
import { createHash } from "crypto";

// 重复提示抑制。
//
// 为什么必须有：初版每次检索都完整返回同一段提示，实测 kb_search 返回 4951 字节
// 其中 drift 占 2671 字节（54%），而检索结果本身只有 299 字节（6%）。
// 项目用越久、缺口越多，这段提示就越长，且**每问一次重复一遍**——
// 有效信号被稀释，主观感受就是「用久了 AI 变笨」。
//
// 策略：同一 targetPath 下，内容完全相同的提示在 TTL 内只给全文一次，
// 之后降级为精简版（保留状态 + 关键数字 + 下一步动作，省略详细清单）。
// 内容一变（新增变更、覆盖率变化）hash 就变，立刻恢复全文。
// 进程重启缓存清空，可接受（MCP 常驻进程，重启即新会话）。
const REPEAT_TTL_MS = 15 * 60 * 1000;
const seen = new Map();

// 变更清单在返回体里的展示上限。
// 为什么是 50 而不是全量：这段检测挂在每一次 kb_search 上，agent 每问一个项目问题
// 都会把它读进上下文。实测 1143 处积压变更时清单占 38.9KB/45.8KB（85%），
// 而 agent 真正需要的是「哪些知识产物受影响」+「有多少变更」，不是全部文件名。
// 需要全量时走 kb_check_changes（它另有 scope 参数可缩小范围）。
const DRIFT_LIST_LIMIT = 50;

function dedupeHint(targetPath, d) {
  const hash = createHash("sha1").update(d.status + "|" + d.hint).digest("hex");
  const now = Date.now();
  const prev = seen.get(targetPath);
  if (prev && prev.hash === hash && now - prev.at < REPEAT_TTL_MS) {
    prev.at = now;
    prev.count += 1;
    // 精简版仍必须可执行：只去掉清单，保留状态、覆盖率与下一步
    const brief = d.status === "not_initialized"
      ? `【知识库未建立·同上】仍无任何知识产物。下一步：kb_write_card 建卡。`
      : `【知识库漂移·同上】状态 ${d.status}，覆盖率 ${d.coverage}，`
        + `${d.changes?.total || 0} 处未同步变更。下一步见首次提示。`;
    return { ...d, hint: brief, repeated: true, repeatCount: prev.count };
  }
  seen.set(targetPath, { hash, at: now, count: 0 });
  return { ...d, repeated: false };
}

// 漂移状态优先级：越靠前越严重，用于在多条事实里选主状态
const STATUS_RANK = { not_initialized: 4, stale: 3, no_baseline: 2, gap: 1, clean: 0 };

// 未覆盖源码按目录聚合：agent 需要的是「去补哪个目录的卡」，
// 不是 300 行文件清单（那份清单它读不完，也就不会动手）。
function groupByDir(files, suggestedOf) {
  const map = new Map();
  for (const f of files) {
    const dir = f.includes("/") ? f.slice(0, f.lastIndexOf("/")) : ".";
    if (!map.has(dir)) map.set(dir, { dir, count: 0, samples: [], suggestedModule: "" });
    const e = map.get(dir);
    e.count += 1;
    if (e.samples.length < 3) e.samples.push(path.basename(f));
    if (!e.suggestedModule) {
      try { e.suggestedModule = suggestedOf(f) || ""; } catch (err) { e.suggestedModule = ""; }
    }
  }
  // 排序必须**稳定且确定**：先按数量降序，数量相同再按目录名升序。
  // 只按 count 排序时，同数量的目录顺序取决于 Map 插入顺序，
  // 而插入顺序来自 fast-glob 的返回顺序（不保证稳定）——实测同一目录连续两次
  // 检测会给出 m0/m1/m2 与 m0/m2/m1 两种顺序，导致提示文本每次不同、
  // 去重 hash 每次都变，重复提示抑制**完全失效**。
  return [...map.values()].sort((a, b) => b.count - a.count || a.dir.localeCompare(b.dir));
}

// 知识库是否为空：只看卡片与页面，**不能看记忆**。
// 记忆是语言无关且任何仓库都能读到 GLOBAL.md，用它判断会让空项目误判成「有知识库」。
async function countProducts(targetPath) {
  const wikiRoot = path.join(targetPath, "wiki");
  const [cards, pages] = await Promise.all([
    fg(["knowledge/**/*.md"], { cwd: wikiRoot, onlyFiles: true, unique: true }).catch(() => []),
    fg(["zh/content/**/*.md", "en/content/**/*.md"], { cwd: wikiRoot, onlyFiles: true, unique: true }).catch(() => []),
  ]);
  return { cards: cards.length, pages: pages.length };
}

// 读快照：读不到（首轮/损坏）一律当作「无基线」，不抛错。
// 注意不能把损坏当成「无变更」——那等于谎称知识库是最新的。
async function readSnapshot(targetPath) {
  try {
    const raw = await fs.readFile(getSnapshotPath(targetPath), "utf8");
    const parsed = JSON.parse(raw);
    if (!parsed || typeof parsed !== "object") return { snap: null, corrupt: true };
    return { snap: parsed, corrupt: false };
  } catch (e) {
    if (e.code === "ENOENT") return { snap: null, corrupt: false };
    return { snap: null, corrupt: true };
  }
}

// 主检测入口。返回 null 表示「检测不了/不适用」，调用方据此不加字段。
// 绝不抛错：所有内部异常都收敛成 null。
export async function detectDrift(targetPath, { suggestedOf = () => "" } = {}) {
  if (!targetPath || typeof targetPath !== "string") return null;
  try {
    const [{ cards, pages }, srcFiles] = await Promise.all([
      countProducts(targetPath),
      collectSourceFiles(targetPath).catch(() => []),
    ]);
    const productCount = cards + pages;

    // 情形一：完全没有知识产物。此时谈「过期/缺口」没有意义，
    // 唯一该说的是「知识库没建」以及「源码在哪、该按什么粒度建」。
    if (productCount === 0) {
      const dirs = groupByDir(srcFiles, suggestedOf);
      const d = {
        status: "not_initialized",
        cardCount: 0,
        pageCount: 0,
        sourceTotal: srcFiles.length,
        dirs,
        changes: { total: 0, changed: [], added: [], removed: [] },
        affectedProducts: [],
        uncoveredDirs: dirs,
        coverage: "0.0%",
      };
      return dedupeHint(targetPath, { ...d, hint: driftHintOf(d) });
    }

    // 情形二：有知识库，比对快照判断源码是否漂移。
    const { snap, corrupt } = await readSnapshot(targetPath);
    const srcMap = await buildSourceMap(targetPath).catch(() => new Map());
    let changes = { total: 0, changed: [], added: [], removed: [] };
    let affectedProducts = [];
    let status = "clean";

    if (!snap || corrupt) {
      status = "no_baseline";
    } else {
      // 与 kb_check_changes 同一套比对逻辑（buildSnapshot 继承旧 hash + compareSnapshots 内容级复核），
      // 不另写一份，否则两处判定必然漂移。
      const newSnap = await buildSnapshot(targetPath, null, snap);
      const diff = await compareSnapshots(snap, newSnap, targetPath);
      changes = {
        total: diff.changed.length + diff.added.length + diff.removed.length,
        // 清单必须截断：检测挂在每一次 kb_search 上，而 kb_search 的返回体
        // 会被 agent 全量读进上下文。实测 api.yiqion.cn 积压 1143 处变更时，
        // 这段清单 38.9KB（整个返回体 45.8KB），而真正可执行的「受影响产物」只有 2.4KB。
        // 截断只影响展示，总数照常给出（changedTotal 等），不会让调用方误判。
        changed: capList(diff.changed, DRIFT_LIST_LIMIT)[0],
        added: capList(diff.added, DRIFT_LIST_LIMIT)[0],
        removed: capList(diff.removed, DRIFT_LIST_LIMIT)[0],
        changedTotal: diff.changed.length,
        addedTotal: diff.added.length,
        removedTotal: diff.removed.length,
      };
      if (changes.total > 0) {
        status = "stale";
        // 受影响产物：让 agent 知道「改哪个知识文件」，而不是只知道「代码变了」
        const hit = mapAffected([...diff.changed, ...diff.added, ...diff.removed], srcMap);
        affectedProducts = Object.entries(hit)
          .map(([source, products]) => ({ sources: [source], product: products.join(", ") }))
          .slice(0, 10);
      }
    }

    // 未覆盖源码：有知识库但某些源码从未被任何产物引用 = 「知识库里没有但代码里有」。
    // 这是「不补卡」问题的主体，与「变更」无关，所以独立于快照检测。
    const covered = new Set(srcMap.keys());
    const uncovered = srcFiles.filter((f) => !covered.has(f) && ![...covered].some((c) => f.endsWith("/" + c) || c.endsWith("/" + f)));
    const coverage = srcFiles.length > 0
      ? ((srcFiles.length - uncovered.length) / srcFiles.length * 100).toFixed(1) + "%"
      : "100.0%";
    if (status === "clean" && uncovered.length > 0) status = "gap";

    const d = {
      status,
      cardCount: cards,
      pageCount: pages,
      sourceTotal: srcFiles.length,
      uncoveredTotal: uncovered.length,
      uncoveredDirs: groupByDir(uncovered, suggestedOf),
      changes,
      affectedProducts,
      coverage,
    };
    return dedupeHint(targetPath, { ...d, hint: driftHintOf(d) });
  } catch (e) {
    // 检测是附加能力：失败不干扰主流程，也不制造噪音
    return null;
  }
}
