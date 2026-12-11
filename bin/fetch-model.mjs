// bin/fetch-model.mjs —— 预下载语义模型（可选，不下载也能跑）
//
// 为什么不再把模型放进仓库：bge-small 的 onnx 模型 91MB，超过 Gitee 单文件 50MB 限制，
// 每次 clone 都要拉这份二进制，而它只是「语义检索增强」，缺了会降级为纯词袋，不影响主流程。
//
// transformers.js 首次用到时会自动下载（走 hf-mirror），本脚本只是把「下载」这一步
// 提前到安装阶段，供离线部署、CI 或想一次装好的场景使用。
import { getEmbedder } from "../embedding.js";

const embedder = await getEmbedder({ force: true });
if (embedder) {
  console.log(`✓ 语义模型已就绪：${embedder.name}（dim=${embedder.dim}）`);
  process.exit(0);
}
console.error("✗ 模型不可用。可能原因：@huggingface/transformers 未安装、网络不可达、或缓存目录不可写。");
console.error("  这不影响主流程——检索会自动降级为纯词袋。");
process.exit(1);
