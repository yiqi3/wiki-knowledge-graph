// lib/index-preflight.mjs —— 大活先算清楚再动手：全量建库 / 旧库升级要派子代理去做
//
// 为什么：给大仓库建索引会产出成百上千条条目，把过程塞进主对话会把上下文撑爆
// （主对话要留着跟用户讨论）。这类活应当交给子代理，主对话只收结论。
//
// 什么算「大活」——判据机械，不靠「感觉这次算不算大」：
//   1. 首次建库（还没有索引）——用户说的「全量仓库初始化」
//   2. 标准版本不一致——用户说的「老旧版本的知识图谱要按新标准更新」
//   3. 待索引文件数超阈值——大仓库重建
// 日常小改（只点名几个文件）不触发。
import { collectFiles } from "./vector-collect.mjs";
import { DatabaseSync } from "node:sqlite";
import { readMeta, VECTOR_INDEX_VERSION } from "./index-version.mjs";

// 文件数超过这个量才算「大仓库」。实测 200 文件约 2 秒、1500 文件约 90 秒，
// 阈值取 1500 是为了「小项目别被打断」——用户明确要的是别把大活塞进主对话。
export const DELEGATE_FILE_THRESHOLD = 1500;

// 只读探测：待索引文件数 + 索引现状。绝不建表、绝不写库。
export async function preflight(targetPath, dbPath) {
  let fileCount = null;
  try {
    fileCount = (await collectFiles(targetPath)).length;
  } catch (e) {
    fileCount = null;
  }
  let indexExists = true;
  let versionStale = false;
  try {
    const db = new DatabaseSync(dbPath, { readOnly: true });
    try {
      const raw = readMeta(db, "vector_index_version");
      versionStale = raw === null ? true : Number(raw) !== VECTOR_INDEX_VERSION;
    } finally { db.close(); }
  } catch (e) {
    // 库不存在 = 首次建库
    indexExists = false;
    versionStale = true;
  }
  const big = fileCount !== null && fileCount > DELEGATE_FILE_THRESHOLD;
  // 判据分档，不是「一律派发」：
  //   小项目首次建库 —— 直接干（2 秒的事，派个子代理反而绕）
  //   大项目首次建库 / 任何仓库的旧库升级 —— 派子代理（会跑很久、产出很多）
  const mode = versionStale && indexExists ? "version_upgrade"
    : !indexExists && big ? "first_build"
    : big ? "big_repo"
    : "normal";
  return { fileCount, indexExists, versionStale, big, mode };
}

const REASON = {
  first_build: "首次建库，需要把整个仓库扫一遍",
  version_upgrade: "现有索引是旧标准下的产物，要按当前标准全库复核",
  big_repo: "仓库规模超过阈值，重建耗时长",
};

// 需要派子代理时返回说明；不需要返回 null
export function delegationAdvice(pf, targetPath) {
  if (pf.mode === "normal") return null;
  return {
    recommended: true,
    mode: pf.mode,
    reasons: [REASON[pf.mode] + (pf.fileCount === null ? "" : `（${pf.fileCount} 个文件）`)],
    why: "这类活会跑很久、产出很多，塞进主对话会把上下文占满；交给子代理，主对话只收结论。",
    how: "用 subagent 工具起一个子代理，任务里写清楚：对 " + targetPath +
      " 调用 kb_index，参数 { targetPath, confirm: true }，完成后只回报 added/updated/removed/vectorized/vectorReused 与失败原因。",
    skip: "已经派好子代理、或明确知道这次只想小改，就在调用 kb_index 时带 confirm: true 直接执行。",
  };
}
