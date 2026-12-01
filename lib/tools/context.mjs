// lib/tools/context.mjs —— 工具处理器共用的上下文与返回约定
//
// 为什么单独抽出来：原先 18 个工具挤在 server.mjs 一个 411 行的 executeTool 里
// （远超 50 行函数上限），改一个工具要在大段 if 链里穿行。现在按业务域拆到
// lib/tools/*.mjs，每个模块只认这个上下文对象，不再依赖 server.mjs 的内部变量。
//
// 约定：
//   handler(ctx, args) -> { text, isError }
//   未知工具返回 null（由调度器继续找下一组，找不到再报错）
import fs from "fs/promises";
import path from "path";
import fg from "fast-glob";
import * as yaml from "js-yaml";
import { refresh as pipelineRefresh } from "../../pipeline.js";
import { ignoreGlobs } from "../ignore.mjs";
import {
  getRepowikiRoot, getContentDir, getKnowledgeDir, getMemoryDir, getSnapshotPath,
} from "../paths.mjs";
import { ensureDir, writeProtected, validateWikiDoc, validateCard } from "../write.mjs";

// 索引刷新：pipeline.refresh 内部有限频合并与增量更新，失败不阻塞写入流程。
//
// 返回值语义必须区分「刷新了」与「被限频跳过了」——早期实现把两者都返回 true，
// 导致 kb_check_changes 在「快照已落盘、索引却因 5 秒限频被跳过」时报告 indexSynced=true。
// 后果：那批变更既没进索引，也不会被下次检测发现（快照已前进）→ 永久静默失同步。
// 现在返回 { synced, skipped }，由调用方决定是否要 force 重试。
export async function autoRefresh(targetPath, { force = false } = {}) {
  try {
    const r = await pipelineRefresh(targetPath, { force });
    return { synced: r.ok === true && r.skipped !== true, skipped: r.skipped === true };
  } catch (e) {
    return { synced: false, skipped: false, error: e.message };
  }
}

// 写入路径专用：保证「写完立刻能搜到」。
//
// 为什么不能用裸 autoRefresh：pipeline.refresh 有 5 秒限频（minIntervalMs=5000），
// 限频内返回 { skipped: true } 且**什么都不做**。写入工具此前全部调裸 autoRefresh，
// 于是「连续两次 kb_write_card（间隔 <5s）」时第二次的索引刷新被静默跳过——
// 工具返回成功，但新内容搜不到，也没有任何提示。
// 实测：两次 refresh 间隔 0ms → 第二次 skipped=true。
//
// 这里先普通刷新，被跳过就 force 重试一次。只在写入路径用：
// 写入是低频显式操作，强刷的代价远小于「写成功却搜不到」的困惑。
export async function refreshAfterWrite(targetPath) {
  const first = await autoRefresh(targetPath);
  if (first.synced) return first;
  if (!first.skipped) return first; // 真失败（非限频）原样返回，由调用方决定
  const retry = await autoRefresh(targetPath, { force: true });
  return { ...retry, retried: true };
}

export function ok(text) { return { text, isError: false }; }
export function fail(text) { return { text, isError: true }; }

// 处理器可用的依赖集合（显式传递，避免再出现"某函数没定义"的运行时错误）
export const ctx = {
  fs, path, fg, yaml,
  autoRefresh, refreshAfterWrite, ok, fail,
  ignoreGlobs, ensureDir, writeProtected, validateWikiDoc, validateCard,
  getRepowikiRoot, getContentDir, getKnowledgeDir, getMemoryDir, getSnapshotPath,
};
