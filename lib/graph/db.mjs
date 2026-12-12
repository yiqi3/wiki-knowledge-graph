// lib/graph/db.mjs —— 图谱库的位置与 schema（单一来源）
//
// 谁在用：lib/graph/{build,query}.mjs；对外统一从 graph.js 门面导出 graphDbPath。
// 说明：schema 只在这里定义一次，建图（build）与查询（query）共用同一个 openDb，
//       避免两处各写一份 CREATE TABLE 走偏。
import { mkdirSync } from "node:fs";
import path from "path";
import { DatabaseSync } from "node:sqlite";
import { ensureMetaTable } from "../index-version.mjs";

export const GRAPH_DIR = path.join("wiki", "index", "graph", "v4");
export const GRAPH_DB = path.join(GRAPH_DIR, "graph.db");

// 仓库内的图谱库绝对路径
export async function graphDbPath(targetPath) {
  return path.join(targetPath, GRAPH_DB);
}

// 打开（必要时创建）图谱库。表结构：
//   nodes / edges —— 图谱本体；snap —— 上次建图的源码 rel->mtime 快照
export function openDb(dbPath) {
  mkdirSync(path.dirname(dbPath), { recursive: true });
  const db = new DatabaseSync(dbPath);
  db.exec(`
    CREATE TABLE IF NOT EXISTS nodes(
      id INTEGER PRIMARY KEY,
      kind TEXT NOT NULL,
      name TEXT NOT NULL,
      file TEXT NOT NULL,
      line INTEGER NOT NULL DEFAULT 0
    );
    CREATE TABLE IF NOT EXISTS edges(
      id INTEGER PRIMARY KEY,
      type TEXT NOT NULL,
      src INTEGER NOT NULL,
      dst INTEGER NOT NULL,
      file TEXT NOT NULL,
      line INTEGER NOT NULL DEFAULT 0
    );
    CREATE UNIQUE INDEX IF NOT EXISTS idx_nodes_uniq ON nodes(kind, name, file);
    CREATE INDEX IF NOT EXISTS idx_nodes_name ON nodes(name);
    CREATE INDEX IF NOT EXISTS idx_edges_src ON edges(src);
    CREATE INDEX IF NOT EXISTS idx_edges_dst ON edges(dst);
    -- 快照表：记录上次建图时各源码文件 rel -> mtime，用于「无变更不重建」判定（见 buildGraph）
    CREATE TABLE IF NOT EXISTS snap(
      rel TEXT PRIMARY KEY,
      mtime REAL NOT NULL
    );
  `);
  // line 列：调用发生在第几行。老库没有这列，用 ALTER 补（不重建，保住已有节点与边）
  try {
    const cols = db.prepare("PRAGMA table_info(edges)").all().map((c) => c.name);
    if (!cols.includes("line")) db.exec("ALTER TABLE edges ADD COLUMN line INTEGER NOT NULL DEFAULT 0");
  } catch (e) { /* 迁移失败不阻塞建图，调用行号降级为 0 */ }
  // meta 表：记「这个图谱是用哪一版抽取规则建的」，规则升级时据此重算（见 lib/index-version.mjs）
  ensureMetaTable(db);
  return db;
}
