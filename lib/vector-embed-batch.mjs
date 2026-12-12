// lib/vector-embed-batch.mjs —— 分批做语义向量：每批算完立刻落盘
//
// 从 vector-index.mjs 抽出的原因：加上断点接续后那段逻辑会把主文件顶过 240 行死线，
// 而「怎么算向量」与「怎么决定哪些条目要重建」确实是两件事。
//
// 关键约束（改这里前先读）：
//   1. 每批必须立即提交。整批只在最后写一次盘时，进程被杀已算好的向量全作废
//      （实测 120 个文件跑到 4 秒被杀，库里 0 条），重跑等于从头来
//   2. 单批失败不阻断：语义是增强，不是必需，失败就停在这里，词袋索引照常可用
import fs from "fs/promises";
import { fingerprint } from "./vector-semantic.mjs";
import { encodeVec } from "./vector-codec.mjs";
import { getEmbedder } from "../embedding.js";

const BATCH = 16;

// 语义指纹必须**短**且**代表性**，不能直接截正文前 2000 字符。
// 实测原因：长文档与短查询的余弦天然挤在 0.34~0.43 的窄带里（相关与不相关几乎无法区分），
// 而短对之间区分度很好（相关 0.32~0.47，不相关 0.15~0.20）。
// 所以指纹提取「路径 + 标题 + 首段」这类高信息密度摘要，控制在 ~300 字符。
async function fingerprintOf(byRel, rel) {
  const f = byRel.get(rel);
  if (!f) return "";
  try {
    const raw = await fs.readFile(f.abs, "utf8");
    return fingerprint(rel, raw);
  } catch (err) { return ""; }
}

// 为「还没有向量」的条目补算向量，每批落盘一次。
// 返回 { vecFilled, written, pending }：written 是已落盘的行（调用方不必再写一遍），
// pending 是最终仍没有向量的条数——必须透出，否则「向量只补了一部分」只能表现为检索变差。
export async function embedPending({ batch, byRel, flush, embedding }) {
  let vecFilled = 0;
  const written = new Set();
  if (!embedding || !embedding.enabled) return { vecFilled, written, pending: 0 };
  const e = await getEmbedder();
  if (!e) return { vecFilled, written, pending: 0 };

  // 只对「还没有向量」的条目推理：可复用的旧向量在上面已搬过来了。
  // 位置 6 是向量列（0-3 是 path/kind/mtime/tokens，4/5 是 tf/dl）。
  const pending = batch.filter((b) => !b[6]);
  for (let i = 0; i < pending.length; i += BATCH) {
    const slice = pending.slice(i, i + BATCH);
    let filled = 0;
    let lastErr = null;
    // 瞬时失败重试一次：并行跑整套测试时模型加载会抖动（内存/文件句柄），
    // 一次抖动就停会让库里只留下一小部分向量，而部分向量比没有向量更坏。
    for (let attempt = 0; attempt < 2 && filled === 0; attempt++) {
      try {
        const texts = await Promise.all(slice.map(([rel]) => fingerprintOf(byRel, rel)));
        const vecs = await e.embed(texts);
        slice.forEach((row, k) => {
          if (vecs[k] && vecs[k].length) {
            row[6] = encodeVec(vecs[k]);
            row[7] = e.name;
            filled++;
          }
        });
        lastErr = null;
      } catch (err) { lastErr = err; }
    }
    if (lastErr) {
      // 重试后仍失败才停：模型彻底不可用时继续跑只是把同一个错误重复两百遍
      console.error(`[embedding] 向量化失败（不影响词袋索引）：${lastErr.message}`);
      break;
    }
    vecFilled += filled;
    // 每批立即落盘：这是断点接续的落点。被杀后重跑时，已完成的行
    // 会因「tokens 与 mtime 都没变」命中向量复用，不再重新推理。
    flush(slice);
    slice.forEach((row) => written.add(row));
  }
  return { vecFilled, written, pending: pending.length - vecFilled };
}
