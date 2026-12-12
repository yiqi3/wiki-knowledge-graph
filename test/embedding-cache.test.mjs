// test/embedding-cache.test.mjs —— 探测失败不得被永久缓存
//
// 守的缺陷：常驻 MCP 服务第一次探测失败（模型没下完、缓存目录不可写）后，
// 若把 null 也缓存，装好模型也必须重启服务才生效，且外部无法察觉。
//
// 不真去下载 91MB 模型：探测方案本身就是可注入的（三个 detect* 都是本模块内部函数），
// 这里通过环境变量把「模型目录」指到不可写位置制造失败，并用日志观测是否发生重探。
import { test } from "node:test";
import assert from "node:assert/strict";
import path from "node:path";
import os from "node:os";

// 先抓 stderr，再动态加载模块：避免模块顶层任何日志漏掉
function captureStderr() {
  const lines = [];
  const orig = console.error;
  console.error = (...args) => { lines.push(args.join(" ")); };
  return { lines, restore() { console.error = orig; } };
}

test("探测失败后再调用会重新探测（失败结果不缓存）", async () => {
  const savedCache = process.env.WIKI_EMBED_CACHE;
  const savedHost = process.env.WIKI_EMBED_HOST;
  const badDir = path.join(os.tmpdir(), "no-such-model-dir-" + process.pid);
  const cap = captureStderr();
  try {
    // 指向不可写路径 + 不可达镜像：确保 transformers.js 分支必然失败
    process.env.WIKI_EMBED_CACHE = badDir;
    process.env.WIKI_EMBED_HOST = "http://127.0.0.1:1/";
    const { getEmbedder } = await import("../embedding.js");

    const first = await getEmbedder();
    assert.equal(first, null, "不可写目录 + 不可达镜像下探测应失败并返回 null");
    const afterFirst = cap.lines.filter((l) => l.includes("[embedding]")).length;
    assert.ok(afterFirst > 0, "第一轮应有探测日志");

    // 第二轮不传 force、不改可用性：若失败被缓存，这一轮不会产生任何探测日志
    await getEmbedder();
    const afterSecond = cap.lines.filter((l) => l.includes("[embedding]")).length;
    assert.ok(
      afterSecond > afterFirst,
      "上一轮探测失败被缓存了：第二次调用没有重新探测，模型就绪后也拿不到"
    );
  } finally {
    cap.restore();
    if (savedCache === undefined) delete process.env.WIKI_EMBED_CACHE;
    else process.env.WIKI_EMBED_CACHE = savedCache;
    if (savedHost === undefined) delete process.env.WIKI_EMBED_HOST;
    else process.env.WIKI_EMBED_HOST = savedHost;
  }
});

test("探测成功后会缓存，重复调用不重复探测", async () => {
  const { getEmbedder } = await import("../embedding.js");
  const first = await getEmbedder();
  if (!first) return; // 本机无可用模型：缓存路径无从验证，不算失败
  const cap = captureStderr();
  try {
    const second = await getEmbedder();
    assert.equal(second, first, "成功结果必须被缓存复用（同一对象）");
    const lines = cap.lines.filter((l) => l.includes("[embedding]"));
    assert.deepEqual(lines, [], "成功结果缓存在，第二次调用不得再探测");
  } finally { cap.restore(); }
});
