// embedding.js —— 语义 embedding 可插拔接口（IMPROVEMENTS.md #6 骨架）
// 职责：探测本机可用的 embedding 方案并返回统一 embedder；无可用方案时返回 null 降级。
// 探测顺序：onnxruntime-node → transformers.js → OpenAI 兼容 API → 降级 null（走哈希向量）。
// 环境变量：WIKI_EMBED_MODEL / WIKI_EMBED_DIM / OPENAI_API_KEY / WIKI_EMBED_API_URL / WIKI_EMBED_API_MODEL
// 接入点：vector.js 的 ensureFresh / search 调用 getEmbedder()；可选依赖全用动态 import，缺失静默降级。

// 日志一律走 stderr：stdio MCP 模式下 stdout 是 JSON-RPC 协议通道，写非 JSON 内容会破坏协议。
import { fileURLToPath } from "node:url";

// 模块级缓存：只缓存成功的探测结果；失败不缓存，下次调用会重探（force=true 也重探）。
// 失败也缓存会让常驻进程永远停在降级状态——模型装好了也得重启服务才生效。
let cachedEmbedder; // undefined=未成功过；对象=可用 embedder
let probePromise = null; // 并发探测去重：多次调用共享同一个探测 Promise

// 推理线程上限：本地模型默认吃满所有核，大项目批量向量化时会把整台机器拖死。
// 环境变量 WIKI_EMBED_THREADS 可调；单核机器取 1，避免 0 线程导致会话报错。
const EMBED_THREADS = (() => {
  const raw = Number(process.env.WIKI_EMBED_THREADS);
  return Number.isFinite(raw) && raw >= 1 ? Math.floor(raw) : 2;
})();

// 把线程上限塞进 onnxruntime 的 session 选项；不支持的字段会被忽略。
// 只在探测处拼一次，embed 调用路径不再改全局 env（避免请求之间互相影响）。
function withThreadOptions(sessionOptions = {}) {
  return { ...sessionOptions, intraOpNumThreads: EMBED_THREADS, interOpNumThreads: 1 };
}

/**
 * 归一化向量（L2）：API/本地模型输出原始向量时归一化，便于后续余弦比较
 * @param {number[]} vec 原始向量
 * @returns {number[]} L2 归一化后的向量
 */
function normalize(vec) {
  let norm = 0;
  for (const v of vec) norm += v * v;
  norm = Math.sqrt(norm);
  if (norm === 0) return vec;
  return vec.map((v) => v / norm);
}

// ---- 方案 1：onnxruntime-node（本地 ONNX 推理，模型路径由 WIKI_EMBED_MODEL 指定）----
async function detectOnnxRuntime() {
  // 未配置模型路径则直接跳过：没有模型文件就无法构造 session，探测无意义
  const modelPath = process.env.WIKI_EMBED_MODEL;
  if (!modelPath) {
    console.error("[embedding] 跳过 onnxruntime-node：未设置 WIKI_EMBED_MODEL 模型路径");
    return null;
  }
  let ort;
  try {
    // 动态 import：包未安装时抛 MODULE_NOT_FOUND，try/catch 容错降级
    ort = await import("onnxruntime-node");
  } catch (e) {
    console.error(`[embedding] onnxruntime-node 不可用（未安装）：${e.code || e.message}`);
    return null;
  }
  try {
    // 创建推理会话；模型文件缺失/格式错误等异常在此捕获
    const session = await ort.InferenceSession.create(modelPath);
    const inputName = session.inputNames[0];
    // 从模型元数据推断维度；推断失败时用环境变量兜底
    let dim = Number(process.env.WIKI_EMBED_DIM) || 512;
    try {
      const shape = session.inputMetadata[inputName]?.shape;
      if (shape && shape.length >= 2 && shape[shape.length - 1] > 0) {
        dim = shape[shape.length - 1]; // [batch, hidden] 最后一维即向量维度
      }
    } catch (_) { /* 元数据缺失时保留兜底维度 */ }
    console.error(`[embedding] 已接入 onnxruntime-node 本地模型：${modelPath}（dim=${dim}）`);
    return {
      name: `onnx:${modelPath}`,
      provider: "local",
      dim,
      // 骨架占位：ONNX 模型需先文本 → token（input_ids/attention_mask）再推理，
      // tokenizer 不在本模块职责内。真接入时在此实现：
      //   1. 用 WordPiece/BPE 对 texts 分词并 pad 到固定长度
      //   2. session.run(feeds) 取输出层向量，normalize 后返回
      //   3. 向量维度以模型输出为准（可用 WIKI_EMBED_DIM 兜底）
      async embed() {
        throw new Error(
          "[embedding] onnxruntime 路径为骨架占位：请先接入 tokenizer（如 @huggingface/transformers）实现文本→token，再完成 embed()"
        );
      },
    };
  } catch (e) {
    console.error(`[embedding] onnxruntime-node 模型加载失败：${e.message}`);
    return null;
  }
}

// ---- 方案 2：transformers.js（纯 JS 推理，可本地模型路径或在线模型名）----
async function detectTransformersJs() {
  let tf;
  try {
    // 动态 import：包未安装时静默降级
    tf = await import("@huggingface/transformers");
  } catch (e) {
    console.error(`[embedding] @huggingface/transformers 不可用（未安装）：${e.code || e.message}`);
    return null;
  }
  const modelName = process.env.WIKI_EMBED_MODEL || "Xenova/bge-small-zh-v1.5";
  try {
    // 镜像走 env.remoteHost（不认 HF_ENDPOINT）；缓存落仓库内 .cache/hf，避开 ~/.cache 不可写。
    // 必须 fileURLToPath：Windows 下 URL.pathname 带前导斜杠（/E:/...），拼盘符会变成 E:\E:\...
    const cacheDir = process.env.WIKI_EMBED_CACHE || fileURLToPath(new URL("./.cache/hf", import.meta.url));
    try {
      if (tf.env) {
        if (process.env.WIKI_EMBED_HOST) tf.env.remoteHost = process.env.WIKI_EMBED_HOST;
        else if (!tf.env.remoteHost || tf.env.remoteHost.includes("huggingface.co")) {
          // 未显式指定时优先走镜像：国内直连 huggingface.co 基本不可用
          tf.env.remoteHost = "https://hf-mirror.com/";
        }
        tf.env.cacheDir = cacheDir;
      }
    } catch (_) { /* env 结构变化时不影响主流程 */ }
    // feature-extraction pipeline：输出句子向量（mean pooling + L2 归一化）
    // session_options 限制推理线程数：不传时 onnxruntime 默认吃满全部核。
    const extractor = await tf.pipeline("feature-extraction", modelName, {
      pooling: "mean",
      normalize: true,
      session_options: withThreadOptions(),
    });
    console.error(`[embedding] 已接入 transformers.js：${modelName}（线程上限=${EMBED_THREADS}）`);
    return {
      name: `transformers:${modelName}`,
      provider: "local",
      dim: Number(process.env.WIKI_EMBED_DIM) || 512,
      async embed(texts) {
        const out = await extractor(texts, { pooling: "mean", normalize: true });
        // 兼容不同版本返回形态：Tensor（.tolist()）/ 嵌套数组 / 普通数组
        const arr = typeof out?.tolist === "function" ? out.tolist() : out;
        const rows = Array.isArray(arr) && Array.isArray(arr[0]) ? arr : [arr];
        return rows.map((r) => normalize(Array.from(r)));
      },
    };
  } catch (e) {
    console.error(`[embedding] transformers.js 模型加载失败：${e.message}`);
    return null;
  }
}

// ---- 方案 3：OpenAI 兼容 embedding API（需 API Key）----
async function detectApi() {
  const key = process.env.OPENAI_API_KEY || process.env.WIKI_EMBED_API_KEY;
  if (!key) {
    console.error("[embedding] 跳过 API：未设置 OPENAI_API_KEY / WIKI_EMBED_API_KEY");
    return null;
  }
  const base = (process.env.WIKI_EMBED_API_URL || "https://api.openai.com/v1").replace(/\/$/, "");
  const model = process.env.WIKI_EMBED_API_MODEL || "text-embedding-3-small";
  console.error(`[embedding] 已接入 OpenAI 兼容 API：${model} @ ${base}`);
  return {
    name: `api:${model}`,
    provider: "api",
    dim: Number(process.env.WIKI_EMBED_DIM) || 1536,
    async embed(texts) {
      const resp = await fetch(`${base}/embeddings`, {
        method: "POST",
        headers: { "Content-Type": "application/json", Authorization: `Bearer ${key}` },
        body: JSON.stringify({ model, input: texts }),
      });
      if (!resp.ok) throw new Error(`embedding API ${resp.status}: ${await resp.text()}`);
      const data = await resp.json();
      // API 返回顺序可能与入参一致但保险起见按 index 排序
      const byIndex = [...data.data].sort((a, b) => a.index - b.index);
      return byIndex.map((d) => normalize(d.embedding));
    },
  };
}

// 核心探测流程：按优先级逐个尝试，全部失败返回 null（降级）
async function probe() {
  // 依次尝试三种方案，命中即返回；每一步失败都不影响后续与主流程
  const onnx = await detectOnnxRuntime();
  if (onnx) return onnx;
  const tf = await detectTransformersJs();
  if (tf) return tf;
  const api = await detectApi();
  if (api) return api;
  // 全部不可用 → 明确降级日志，返回 null（调用方保持哈希向量检索）
  console.error("[embedding] 未检测到可用 embedding（本地模型/API 均不可用），保持哈希向量检索");
  return null;
}

/** 获取 embedder（可插拔入口）；force=true 忽略缓存重探；无可用方案返回 null 表示降级且不缓存 */
export async function getEmbedder({ force = false } = {}) {
  if (!force && cachedEmbedder) return cachedEmbedder;
  // 并发去重：探测进行中时后续调用直接复用同一个 Promise
  if (!probePromise) {
    probePromise = probe().finally(() => {
      // 探测结束后释放 Promise 引用，但保留缓存结果
      probePromise = null;
    });
  }
  const found = await probePromise;
  // 只缓存成功结果：失败保留 undefined，下次调用重新探测
  if (found) cachedEmbedder = found;
  return found;
}
