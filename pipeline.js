// pipeline.js —— 索引维护编排：懒刷新（限频 + 增量），供写入类工具自动调用
// 调用边界：只有写入路径（kb_write_* / kb_memory_* / kb_check_changes 检测到变更）会调本模块。
// 检索（kb_search）刻意不调——只读查询不得触发写库，否则无写权限环境会直接失败。
import * as vector from "./vector.js";
import * as graph from "./graph.js";
import { heavyGate } from "./lib/concurrency.mjs";

const lastRefresh = new Map();
const GRAPH_MIN_INTERVAL = 60000; // 图谱全量重建至少间隔 60s

// files：只刷新点名的文件（增量）。不传 = 全量。
// 增量模式下图谱不重建：建图是两遍处理、依赖全量，按文件增量和它语义冲突。
export async function refresh(targetPath, { force = false, minIntervalMs = 5000, files = null } = {}) {
  // 限频必须「同步判定 + 同步占位」：时间戳在开始前记，且中间不能有 await。
  const now = Date.now();
  const last = lastRefresh.get(targetPath) || 0;
  if (!force && now - last < minIntervalMs) return { ok: true, skipped: true };
  lastRefresh.set(targetPath, now); // 同步占位：在第一个 await 之前完成

  const out = { ok: true, skipped: false };
  const incremental = Array.isArray(files) && files.length > 0;
  // 整个刷新（向量 + 图谱）进同一个闸门：并发调用不叠加，后到的排队等待
  return heavyGate(targetPath)(async () => {
    out.vector = incremental
      ? await vector.ensureFresh(targetPath, { force: true, files })
      : await vector.ensureFresh(targetPath, { force });

    // 图：增量模式跳过（见上方注释）；否则强制重建，或向量有实际变化时重建（限频）
    const lastGraph = lastRefresh.get("graph:" + targetPath) || 0;
    const changed = (out.vector.added || 0) + (out.vector.updated || 0) + (out.vector.removed || 0);
    if (!incremental && (force || (changed > 0 && now - lastGraph >= GRAPH_MIN_INTERVAL))) {
      out.graph = await graph.buildGraph(targetPath);
      lastRefresh.set("graph:" + targetPath, now);
    }

    return out;
  });
}

export async function rebuild(targetPath) {
  return refresh(targetPath, { force: true });
}
