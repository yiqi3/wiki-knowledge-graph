// lib/vector-index.mjs —— 索引维护（写路径）：增量/全量刷新、语义向量入库
//
// 从 vector.js 抽出的原因：这段是 139 行，加上 vector.js 原有的检索编排会突破
// 240 行死线。职责也确实独立——「索引怎么建」与「怎么检索」是两件事。
//
// 关键约束（改这里前先读）：
//   1. 写路径只能用 openDbForWrite（会建表/去重/建唯一索引），检索路径绝不能用
//   2. 语义向量是**可选增强**：embedding 不可用时必须完整降级为纯词袋，不得报错
//   3. 增量模式下「未被点名的 chunk」必须原样保留，这是增量的核心价值
import fs from "fs/promises";
import path from "path";
import { tokenize } from "./vector-text.mjs";

// 索引库路径：与 vector.js 的 VECTOR_DB 同一布局（wiki/index/vector/v5/index.db）。
// 不 import vector.js 是为了避免循环依赖（vector.js 已转发导出本模块的 ensureFresh）。
const VECTOR_DB = path.join("wiki", "index", "vector", "v5", "index.db");
function indexPath(targetPath) {
  return path.join(targetPath, VECTOR_DB);
}
import { collectFiles, skipReason, kindOfPath } from "./vector-collect.mjs";
import { openDbForWrite } from "./vector-db.mjs";
import { getEmbedder } from "../embedding.js";

// 语义能力探测：返回 { enabled, name, dim, provider } 或 { enabled:false, reason }。
// 放在本模块是因为写路径（ensureFresh）要用它决定「是否补算向量」。
// 日志走 stderr：MCP 的 stdout 是 JSON-RPC 通道，绝不能写日志进去。
async function embeddingStatus() {
  try {
    const e = await getEmbedder();
    if (!e) return { enabled: false, reason: "未检测到可用 embedding，保持哈希向量检索" };
    return { enabled: true, provider: e.provider, name: e.name, dim: e.dim };
  } catch (err) {
    return { enabled: false, reason: `embedding 探测异常，已降级哈希向量：${err.message}` };
  }
}
import { fingerprint } from "./vector-semantic.mjs";

async function collectNamedFiles(targetPath, names) {
  const out = [];
  const skipped = [];
  for (const raw of names) {
    const rel = String(raw || "").replace(/\\/g, "/").replace(/^\.\//, "");
    if (!rel) continue;
    const reason = skipReason(rel);
    if (reason) { skipped.push({ path: rel, reason }); continue; }
    const abs = path.isAbsolute(rel) ? rel : path.join(targetPath, rel);
    try {
      const st = await fs.stat(abs);
      if (!st.isFile()) { skipped.push({ path: rel, reason: "not_a_file" }); continue; }
      out.push({ rel, kind: kindOfPath(rel), abs, mtime: st.mtimeMs, size: st.size });
    } catch (e) {
      // 文件不存在 = 增量语义里的「删除」：交给下面的「已消失则删 chunk」分支处理
      out.push({ rel, kind: kindOfPath(rel), abs, mtime: null, gone: true });
    }
  }
  return { files: out, skipped };
}

// 保证索引与磁盘一致（增量更新）：仅读变更文件内容，删除已消失的条目。
// 这是索引维护的写路径，只有它使用 openDbForWrite（建表/去重/建唯一索引在此正当）。
//
// files（可选）：只重建这些文件的 chunk，其余 chunk 原样不动。
//   不传 = 全量（旧行为，向后兼容）。存储层本就幂等（path 唯一索引 + INSERT OR REPLACE），
//   缺的只是「入口只喂变更文件」——这正是 kb_check_changes 的 added/changed 列表。
export async function ensureFresh(targetPath, { force = false, files: named = null } = {}) {
  // 语义 embedding 可选增强：仅探测并上报状态（见文件头注释的取舍），不影响索引写入
  const embedding = await embeddingStatus();
  const dbPath = indexPath(targetPath);
  let db;
  try { db = openDbForWrite(dbPath); } catch (e) { return { ok: false, error: e.message }; }
  const incremental = Array.isArray(named);
  let files, skipped = [];
  if (incremental) {
    ({ files, skipped } = await collectNamedFiles(targetPath, named));
  } else {
    files = await collectFiles(targetPath);
  }
  // byRel 只用于「已消失则删」的判定：增量模式下它是「本次点名且仍存在」的集合，
  // 因此不会误删未被点名的 chunk——这正是增量模式能保护其余条目的关键。
  const byRel = new Map(files.filter((f) => !f.gone).map((f) => [f.rel, f]));
  // 连 tokens/vec 一起读：全量重建时据此判断「这条的向量还能不能直接复用」。
  // 老库可能没有 vec 列（迁移失败），此时退回只读 id/path/mtime。
  let stored;
  try {
    stored = db.prepare("SELECT id, path, mtime, tokens, vec, vec_model FROM chunks").all();
  } catch (e) {
    stored = db.prepare("SELECT id, path, mtime FROM chunks").all();
  }
  const storedByPath = new Map(stored.map((r) => [r.path, r]));

  let added = 0, updated = 0, removed = 0;
  // 带向量的写入：老库可能没有 vec 列（迁移失败），此时回退到不带列的原语句
  let upsert;
  try {
    upsert = db.prepare(
      "INSERT OR REPLACE INTO chunks(path, kind, mtime, tokens, vec, vec_model) VALUES(?, ?, ?, ?, ?, ?)"
    );
  } catch (e) {
    upsert = {
      run: (p, k, m, t) => db.prepare("INSERT OR REPLACE INTO chunks(path, kind, mtime, tokens) VALUES(?, ?, ?, ?)").run(p, k, m, t),
    };
  }
  const del = db.prepare("DELETE FROM chunks WHERE path = ?");

  const batch = [];
  let reusedVec = 0;
  for (const f of files) {
    if (f.gone) continue;
    const old = storedByPath.get(f.rel);
    // force 在增量模式下的语义：点名即重建（调用方明确要求重建这些文件）
    if (!force && !incremental && old && Math.abs(old.mtime - f.mtime) < 1) continue;
    let text;
    try { text = await fs.readFile(f.abs, "utf8"); } catch (e) { continue; }
    const tokens = tokenize(text.slice(0, 60000));
    const tokensJson = JSON.stringify(tokens);
    // 内容一模一样（tokens 逐字相同）且已有向量 → 直接搬旧向量，不重新推理。
    // 这是全量重建的主要提速点：语义向量化占了重建耗时的八成，
    // 而 force 重建时绝大多数文件其实没变，重算纯属浪费。
    // vec_model 必须一并核对：换模型后旧向量与新模型的语义空间不一致，
    // 复用会让「新旧向量混在同一个余弦里比」，检索结果无声变坏。
    const sameModel = old && old.vec_model === embedding.name;
    const reusable = old && old.vec && sameModel && old.tokens === tokensJson ? old : null;
    if (reusable) {
      reusedVec++;
      // mtime 也一致 = 这一行与库里逐字节相同，不必再写回去。
      // 实测：全量刷新时把 1572 条原样重写要 1.5 秒，而真正变的通常只有几条。
      if (Math.abs(old.mtime - f.mtime) < 1) continue;
      batch.push([f.rel, f.kind, f.mtime, tokensJson, reusable.vec, reusable.vec_model]);
    } else {
      batch.push([f.rel, f.kind, f.mtime, tokensJson]);
    }
    if (!old) added++; else updated++;
  }

  // 语义向量：有 embedding 能力时为新/变更条目补算，存进 vec 列。
  // 这是「语义检索真正生效」的关键一步——此前 embedding 只用于上报状态，
  // 向量从未落库，所以检索永远是纯词袋（搜「登录」匹配不到「认证」）。
  // 批量提交（一次 16 条）：逐条调用推理极慢，而模型本身支持 batch。
  let vecFilled = 0;
  if (embedding && embedding.enabled) {
    const e = await getEmbedder();
    if (e) {
      // 只对「还没有向量」的条目推理：上面已把可复用的旧向量搬过来了。
      const pending = batch.filter((b) => !b[4]);
      const BATCH = 16;
      for (let i = 0; i < pending.length; i += BATCH) {
        const slice = pending.slice(i, i + BATCH);
        try {
          // 语义指纹必须**短**且**代表性**，不能直接截正文前 2000 字符。
          //
          // 实测原因：长文档与短查询的余弦天然挤在 0.34~0.43 的窄带里
          // （相关与不相关几乎无法区分，不相关文档也有 0.44~0.64）。
          // 而短对之间区分度很好（相关 0.32~0.47，不相关 0.15~0.20）。
          // 所以指纹要提取「路径 + 标题 + 首段」这类高信息密度摘要，控制在 ~300 字符。
          const texts = await Promise.all(slice.map(async ([rel]) => {
            const f = byRel.get(rel);
            if (!f) return "";
            try {
              const raw = await fs.readFile(f.abs, "utf8");
              return fingerprint(rel, raw);
            } catch (err) { return ""; }
          }));
          const vecs = await e.embed(texts);
          slice.forEach((row, k) => {
            if (vecs[k] && vecs[k].length) {
              row.push(JSON.stringify(vecs[k]), e.name);
              vecFilled++;
            }
          });
        } catch (err) {
          // 单批失败不影响词袋索引：语义是增强，不是必需
          console.error(`[embedding] 向量化失败（不影响词袋索引）：${err.message}`);
          break;
        }
      }
    }
  }
  // 全量模式：索引里有、磁盘上没有 → 删除（原有的清理语义，不变）
  // 增量模式：清理「被点名且确实已消失」的条目
  //
  // 两种模式都额外清理「按当前过滤口径根本不该进索引」的历史条目（见下方 staleSkip）。
  // 为什么必须有这一步：增量模式只删「本次点名且已消失」的条目，未被点名的脏数据
  // 永远留着。实测事故（2026-12-01）：test/fixtures/eval-queries.json 在 skipReason
  // 加了 test_fixture 规则（456690d）之后仍长期留在索引里，因为它再没被点名重建——
  // 它是评测查询原文，被索引后「查什么它都排第一」，MRR 从 0.767 假降到 0.658，
  // hitRate 也虚高。指标失真比没有指标更危险，会让人误以为改动把质量改坏了。
  // 这一步是幂等的：干净索引上 staleSkip 恒为 0。
  const goneSet = incremental ? new Set(files.filter((f) => f.gone).map((f) => f.rel)) : null;
  let staleSkip = 0;
  for (const [rel] of storedByPath) {
    const shouldDrop = incremental ? goneSet.has(rel) : !byRel.has(rel);
    if (shouldDrop) { del.run(rel); removed++; continue; }
    // 仍存在的条目：若当前口径已判它不该索引，清掉
    if (skipReason(rel) !== null) { del.run(rel); removed++; staleSkip++; }
  }
  db.exec("BEGIN");
  for (const b of batch) {
    // b 可能是 4 元（无向量）或 6 元（含 vec/vec_model），补齐缺省值
    upsert.run(b[0], b[1], b[2], b[3], b[4] ?? null, b[5] ?? null);
  }
  db.exec("COMMIT");
  db.close();
  const out = { ok: true, added, updated, removed, embedding };
  if (vecFilled > 0) out.vectorized = vecFilled;
  // 复用旧向量的条数要透出：否则「向量化了 0 条」看起来像语义没生效，
  // 实际是全部命中复用（这是期望路径，不是异常）。
  if (reusedVec > 0) out.vectorReused = reusedVec;
  // 单独报出「按口径本就不该索引」的清理数：与「文件已消失」区分开，
  // 否则调用方无法判断 removed 是磁盘变化还是口径收紧带来的。
  if (staleSkip > 0) out.staleSkipped = staleSkip;
  // 增量模式额外回报范围与跳过原因：调用方要知道「我点名的文件有几个真的重建了」
  if (incremental) {
    out.incremental = true;
    out.requested = named.length;
    out.skipped = skipped;
  }
  return out;
}

