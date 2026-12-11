// lib/tools/context.mjs —— 工具处理器共用的上下文与返回约定
// handler(ctx, args) 返回 { text, isError }；未知工具返回 null，由调度器继续找下一组
// 各模块只认 ctx，不得反向依赖 server.mjs 的内部变量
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
// 必须区分「已刷新」与「被限频跳过」——混为同一个 true 会让调用方误判同步状态，
// 而那批变更既没进索引、也不会被下次检测发现（快照已前进）→ 永久静默失同步。
// minIntervalMs 透传：测试需要显式指定限频窗口。用默认的 5 秒时，
// 并发跑测的 CPU 争抢会让首次刷新耗时接近窗口，第二次调用时窗口已过 → 断言偶发失败。
export async function autoRefresh(targetPath, { force = false, minIntervalMs } = {}) {
  try {
    const r = await pipelineRefresh(targetPath, minIntervalMs ? { force, minIntervalMs } : { force });
    return { synced: r.ok === true && r.skipped !== true, skipped: r.skipped === true };
  } catch (e) {
    return { synced: false, skipped: false, error: e.message };
  }
}

// 写入路径专用：保证「写完立刻能搜到」。
// 必须先普通刷新，被限频跳过时 force 重试一次；写入工具直接调 autoRefresh 会
// 在连续两次写入时静默跳过第二次刷新——工具报成功，新内容却搜不到。
export async function refreshAfterWrite(targetPath) {
  const first = await autoRefresh(targetPath);
  if (first.synced) return first;
  if (!first.skipped) return first; // 真失败（非限频）原样返回，由调用方决定
  const retry = await autoRefresh(targetPath, { force: true });
  return { ...retry, retried: true };
}

export function ok(text) { return { text, isError: false }; }
export function fail(text) { return { text, isError: true }; }

// 处理器可用的依赖集合：一律显式传递，不依赖模块级隐式变量
export const ctx = {
  fs, path, fg, yaml,
  autoRefresh, refreshAfterWrite, ok, fail,
  ignoreGlobs, ensureDir, writeProtected, validateWikiDoc, validateCard,
  getRepowikiRoot, getContentDir, getKnowledgeDir, getMemoryDir, getSnapshotPath,
};
