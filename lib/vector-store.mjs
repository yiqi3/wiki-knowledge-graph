// lib/vector-store.mjs —— chunks 表的读写语句（索引维护专用）
//
// 从 vector-index.mjs 抽出：加上 tf/dl 两列后，读旧行 + 建 upsert + 分批 flush
// 会把主文件顶过 240 行死线，而「这一行怎么落库」与「哪些行需要重建」是两件事。
// 只被写路径使用；检索路径一律走 vector-db.mjs 的 openDbReadOnly。
import { packTf } from "./vector-codec.mjs";
import { normIndexKey } from "./source-set.mjs";

// 读旧行：用于判断「内容没变则复用旧向量」。缺列（迁移失败）时退回只读基础列。
export function readStored(db) {
  try {
    return db.prepare("SELECT id, path, mtime, tokens, vec, vec_model, tf, dl FROM chunks").all();
  } catch (e) {
    try {
      return db.prepare("SELECT id, path, mtime, tokens, vec, vec_model FROM chunks").all();
    } catch (e2) {
      return db.prepare("SELECT id, path, mtime FROM chunks").all();
    }
  }
}

// 行元组：前 6 项固定，向量与模型名可选（第 7、8 项）。
// 定长位置而不是对象：一次建库要跑几十万次，对象解构的开销在这里不是零。
export function makeRow(rel, kind, mtime, tokens, tf, dl, vec = null, model = null) {
  // 兜底归一化：未来任何新增的收集入口忘了转正斜杠，也不会让同一文件落两行/删不掉行
  return [normIndexKey(rel), kind, mtime, tokens, packTf(tf), dl, vec, model];
}

// 写入器：一次调用 = 一个事务。分批提交是断点接续的落点（见 vector-index.mjs 的 flush）。
export function makeWriter(db) {
  let stmt;
  try {
    stmt = db.prepare(
      "INSERT OR REPLACE INTO chunks(path, kind, mtime, tokens, tf, dl, vec, vec_model) VALUES(?, ?, ?, ?, ?, ?, ?, ?)"
    );
  } catch (e) {
    stmt = null;
  }
  const legacy = () => db.prepare("INSERT OR REPLACE INTO chunks(path, kind, mtime, tokens) VALUES(?, ?, ?, ?)");
  return (rows) => {
    if (!rows.length) return;
    const s = stmt || legacy();
    db.exec("BEGIN");
    try {
      for (const r of rows) {
        if (stmt) s.run(r[0], r[1], r[2], r[3], r[4] ?? null, r[5] ?? null, r[6] ?? null, r[7] ?? null);
        else s.run(r[0], r[1], r[2], r[3]);
      }
      db.exec("COMMIT");
    } catch (e) {
      // 事务必须回滚：留下半批会让「每批落盘」的断点位置与库内容对不上
      try { db.exec("ROLLBACK"); } catch (e2) { /* 已回滚或连接已失效 */ }
      throw e;
    }
  };
}
