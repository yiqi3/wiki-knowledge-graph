// pipeline.js —— 索引维护编排：懒刷新（限频 + 增量），供写入类工具自动调用
// 调用边界：只有写入路径（kb_write_* / kb_memory_* / kb_check_changes 检测到变更）会调本模块。
// 检索（kb_search）刻意不调——只读查询不得触发写库，否则无写权限环境会直接失败。
import * as vector from "./vector.js";
import * as graph from "./graph.js";

const lastRefresh = new Map();
const GRAPH_MIN_INTERVAL = 60000; // 图谱全量重建至少间隔 60s

export async function refresh(targetPath, { force = false, minIntervalMs = 5000 } = {}) {
  const now = Date.now();
  const last = lastRefresh.get(targetPath) || 0;
  if (!force && now - last < minIntervalMs) return { ok: true, skipped: true };

  const out = { ok: true, skipped: false };
  out.vector = await vector.ensureFresh(targetPath, { force });

  // 图：强制重建，或向量有实际变化时重建（限频）
  const lastGraph = lastRefresh.get("graph:" + targetPath) || 0;
  const changed = (out.vector.added || 0) + (out.vector.updated || 0) + (out.vector.removed || 0);
  if (force || (changed > 0 && now - lastGraph >= GRAPH_MIN_INTERVAL)) {
    out.graph = await graph.buildGraph(targetPath);
    lastRefresh.set("graph:" + targetPath, now);
  }

  lastRefresh.set(targetPath, now);
  return out;
}

export async function rebuild(targetPath) {
  return refresh(targetPath, { force: true });
}
