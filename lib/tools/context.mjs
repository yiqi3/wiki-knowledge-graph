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
export async function autoRefresh(targetPath, { force = false, minIntervalMs, files = null } = {}) {
  try {
    const opts = { force };
    if (minIntervalMs) opts.minIntervalMs = minIntervalMs;
    if (Array.isArray(files) && files.length) opts.files = files;
    const r = await pipelineRefresh(targetPath, opts);
    return { synced: r.ok === true && r.skipped !== true, skipped: r.skipped === true };
  } catch (e) {
    return { synced: false, skipped: false, error: e.message };
  }
}

// 写入路径专用：保证「写完立刻能搜到」。
// 必须先普通刷新，被限频跳过时 force 重试一次；写入工具直接调 autoRefresh 会
// 在连续两次写入时静默跳过第二次刷新——工具报成功，新内容却搜不到。
// files：调用方刚写过的文件（相对仓库根）。传了就只重建这几条 chunk——
// 写一张卡片不该触发全库重建（实测大库上每次写卡要 2~3 秒，全在重扫无关文件）。
export async function refreshAfterWrite(targetPath, { files = null } = {}) {
  const first = await autoRefresh(targetPath, { files });
  if (first.synced) return first;
  if (!first.skipped) return first; // 真失败（非限频）原样返回，由调用方决定
  const retry = await autoRefresh(targetPath, { force: true, files });
  return { ...retry, retried: true };
}

// 写入文件的仓库相对路径（增量刷新用）。仓库外的文件（全局记忆）保留绝对路径，
// 索引层的 kindOfPath 认得绝对路径就是 memory，别在这里转成 ../.. 那种相对路径。
export function toRel(targetPath, absPath) {
  const rel = path.relative(targetPath, absPath);
  if (!rel || rel.startsWith("..") || path.isAbsolute(rel)) return absPath;
  return rel.split(path.sep).join("/");
}

export function ok(text) { return { text, isError: false }; }
export function fail(text) { return { text, isError: true }; }

// 处理器可用的依赖集合：一律显式传递，不依赖模块级隐式变量
export const ctx = {
  fs, path, fg, yaml,
  autoRefresh, refreshAfterWrite, toRel, ok, fail,
  ignoreGlobs, ensureDir, writeProtected, validateWikiDoc, validateCard,
  getRepowikiRoot, getContentDir, getKnowledgeDir, getMemoryDir, getSnapshotPath,
};
