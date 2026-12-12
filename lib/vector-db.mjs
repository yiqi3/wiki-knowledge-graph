// lib/vector-db.mjs —— 向量索引数据库的两种打开方式：写（索引维护）与只读（检索/统计）
//
// 为什么拆出来：vector.js 原本只有一个 openDb，里面顺手执行了建表、去重、建唯一索引
// 三条写语句。检索（search）也走这个函数，于是「检索即写库」——在无写权限的环境
// （只读挂载、容器只读层、chmod 444 的库文件）里 kb_search 直接失败并返回
// "attempt to write a readonly database"，检索全废，而不是降级成只读查询。
// 现在按用途一分为二：写路径只在索引维护（ensureFresh）时用，检索一律只读。
import { mkdirSync, statSync, accessSync, constants } from "node:fs";
import path from "path";
import { DatabaseSync } from "node:sqlite";
import { ensureMetaTable } from "./index-version.mjs";

// chunks 表的必需列：只读打开时用来识别「旧版本索引」或「这个路径上根本不是索引库」
const REQUIRED_COLUMNS = ["id", "path", "kind", "mtime", "tokens"];

function fail(code, message) {
  return { ok: false, error: { code, message } };
}

// 写路径：仅供 ensureFresh（索引构建 / 增量更新）使用。
// 建表、去重、建唯一索引是索引维护的正当职责，保留在此处；检索路径不得调用本函数。
export function openDbForWrite(dbPath) {
  mkdirSync(path.dirname(dbPath), { recursive: true });
  const db = new DatabaseSync(dbPath);
  db.exec(`
    CREATE TABLE IF NOT EXISTS chunks(
      id INTEGER PRIMARY KEY,
      path TEXT NOT NULL,
      kind TEXT NOT NULL,
      mtime REAL NOT NULL,
      tokens TEXT NOT NULL
    );
    CREATE INDEX IF NOT EXISTS idx_chunks_path ON chunks(path);
  `);
  // 语义向量列：可选增强，老库自动迁移。
  // 为什么用 ALTER 而不是改 CREATE：老索引文件里已有数据，重建代价高且会丢增量信息。
  // 列可为空——没有 embedding 能力时留空，检索自动降级为纯词袋，行为与升级前一致。
  // 新增两列同样是 ALTER：老库原地升级，不删列不重建。
  // vec 改为无类型列存 float32 字节；SQLite 无类型列，老库的 JSON 文本行照旧可读。
  // tf 存预计算词频（扁平 [词,次数,...]），dl 是词总数（BM25 的 avgdl 要用）。
  // 两者留空时检索端退回从 tokens 现算，老库重建前仍能正常检索。
  try {
    const cols = db.prepare("PRAGMA table_info(chunks)").all().map((c) => c.name);
    if (!cols.includes("vec")) db.exec("ALTER TABLE chunks ADD COLUMN vec");
    if (!cols.includes("vec_model")) db.exec("ALTER TABLE chunks ADD COLUMN vec_model TEXT");
    if (!cols.includes("tf")) db.exec("ALTER TABLE chunks ADD COLUMN tf TEXT");
    if (!cols.includes("dl")) db.exec("ALTER TABLE chunks ADD COLUMN dl INTEGER");
  } catch (e) { /* 迁移失败不阻塞索引维护，检索端会按缺列降级 */ }
  // path 必须唯一：INSERT OR REPLACE 才能幂等（否则 kb_index 双 force 会产生同 path 多行）
  db.exec("DELETE FROM chunks WHERE id NOT IN (SELECT MIN(id) FROM chunks GROUP BY path)");
  db.exec("CREATE UNIQUE INDEX IF NOT EXISTS idx_chunks_path_uniq ON chunks(path)");
  // meta 表：记「这个索引是用哪一版标准建的」，标准升级时据此复核（见 lib/index-version.mjs）
  ensureMetaTable(db);
  return db;
}

// 只读路径：检索（search）与统计（kb_stats）专用，绝不执行任何 DDL/DML。
// 返回 { ok: true, db } 或 { ok: false, error: { code, message } }——
// 结构化错误让上层能给出「去建索引 / 去修权限 / 去重建索引」的具体指引，
// 而不是把原始 SQLite 报错直接甩给用户。
export function openDbReadOnly(dbPath) {
  // 先自己判「存在且可读」：SQLite 对「文件不存在」和「无读权限」都只报
  // "unable to open database file"，无法区分，而这两种情况的修复动作完全不同。
  try {
    if (!statSync(dbPath).isFile()) return fail("index_unavailable", "索引不存在，请运行 kb_index 构建");
  } catch (e) {
    return fail("index_unavailable", "索引不存在，请运行 kb_index 构建");
  }
  try {
    accessSync(dbPath, constants.R_OK);
  } catch (e) {
    return fail("index_permission_denied", "索引文件不可读，请检查文件权限后重试");
  }

  let db;
  try {
    // ⚠ 选项名必须是驼峰 readOnly。实测：写成小写 readonly 时 node:sqlite 不报错、
    // 静默忽略，打开成功且写入照样成功——「只读」形同虚设，检索又会写库。
    // 该行为在 test/readonly.test.mjs 里用「写入必须抛错」钉死，改这行前先跑测试。
    db = new DatabaseSync(dbPath, { readOnly: true });
  } catch (e) {
    return fail(classifyOpenError(e), `索引打开失败：${e.message}`);
  }

  if (schemaMismatch(db)) {
    db.close();
    return fail("index_schema_mismatch", "索引结构不匹配，请运行 kb_index 重建");
  }
  return { ok: true, db };
}

// 打开失败归类：权限类问题与其它失败给不同修复指引
function classifyOpenError(e) {
  const msg = String((e && e.message) || e);
  if (/unable to open|permission denied|EACCES|EPERM|readonly database/i.test(msg)) {
    return "index_permission_denied";
  }
  return "index_unavailable";
}

// 表不存在或缺必需列 → 结构不匹配（旧版本索引 / 该路径不是索引库 / 文件损坏）
function schemaMismatch(db) {
  try {
    const cols = db.prepare("PRAGMA table_info(chunks)").all();
    if (cols.length === 0) return true;
    const have = new Set(cols.map((c) => c.name));
    return REQUIRED_COLUMNS.some((c) => !have.has(c));
  } catch (e) {
    return true;
  }
}
