// test/context-tier.test.mjs —— 上下文分级与全量注入的回归测试
//
// 守的是一个被上游限制推翻的判断：不能照搬 Anthropic 的「20 万 token 以内全塞」。
// 用户实测上游模型可能只支持 12 万窗口，照搬会直接超限。
//
// 另守一个实测事实：本项目自身 145 个文件约 29.5 万 token——
// 一个中等仓库就远超门槛，「小项目」比直觉中少得多。
import { test } from "node:test";
import assert from "node:assert/strict";
import fs from "node:fs";
import os from "node:os";
import path from "node:path";
import { decideTier, estimateTokens, injectBudget, contextLimit } from "../lib/context-tier.mjs";
import { tryFullInject } from "../lib/prepare/full-inject.mjs";

function makeProject({ cardSize = 100, cardCount = 1 } = {}) {
  const base = fs.mkdtempSync(path.join(os.tmpdir(), "tier-"));
  const dir = path.join(base, "wiki", "knowledge", "zh", "模块");
  fs.mkdirSync(dir, { recursive: true });
  for (let i = 0; i < cardCount; i++) {
    const body = "## 结论\n- **结论**：" + "内容".repeat(Math.ceil(cardSize / 2));
    fs.writeFileSync(path.join(dir, "卡" + i + ".md"), body);
  }
  return base;
}

test("阈值按上游窗口的 30% 计算，不照搬 20 万", () => {
  const saved = process.env.WIKI_CTX_LIMIT;
  try {
    delete process.env.WIKI_CTX_LIMIT;
    assert.equal(contextLimit(), 120000, "默认按 12 万窗口，保守于 Anthropic 的 20 万");
    assert.equal(injectBudget(), 36000, "注入预算 = 窗口的 30%");
    process.env.WIKI_CTX_LIMIT = "200000";
    assert.equal(injectBudget(), 60000, "可配置：20 万窗口 → 6 万预算");
  } finally {
    if (saved === undefined) delete process.env.WIKI_CTX_LIMIT;
    else process.env.WIKI_CTX_LIMIT = saved;
  }
});

test("中文 token 估算必须偏保守（1 汉字约 1 token，不能少算）", () => {
  assert.equal(estimateTokens("登录鉴权"), 4, "4 个汉字应算 4 token");
  const mixed = estimateTokens("登录 auth");
  assert.ok(mixed >= 4, "中英混合不能低估：" + mixed);
  assert.equal(estimateTokens(""), 0);
});

test("知识库小 → full；知识库大 → rag，且必须给出依据数字", async () => {
  const small = makeProject({ cardSize: 100, cardCount: 1 });
  try {
    const d = await decideTier(small);
    assert.equal(d.mode, "full", "小知识库应走全量注入");
    assert.ok(d.reason.includes(String(d.budget)), "理由里必须带预算数字，便于复核");
  } finally { fs.rmSync(small, { recursive: true, force: true }); }

  // 造一个超过 3.6 万 token 的知识库
  const big = makeProject({ cardSize: 20000, cardCount: 4 });
  try {
    const d = await decideTier(big);
    assert.equal(d.mode, "rag", "超预算应走检索，不能硬塞导致请求超限");
    assert.ok(d.knowledgeTokens > d.budget);
  } finally { fs.rmSync(big, { recursive: true, force: true }); }
});

test("全量注入：装得下就整篇给，装不下就返回 null 走检索", async () => {
  const small = makeProject({ cardSize: 100, cardCount: 2 });
  try {
    const r = await tryFullInject(small);
    assert.ok(r, "小库应能全量注入");
    assert.equal(r.mode, "full_inject");
    assert.equal(r.provided.length, 2);
    // 必须带正文，否则「全量注入」名不副实
    assert.ok(r.provided[0].text.length > 0);
  } finally { fs.rmSync(small, { recursive: true, force: true }); }

  const big = makeProject({ cardSize: 20000, cardCount: 4 });
  try {
    const r = await tryFullInject(big);
    assert.equal(r, null, "超预算必须返回 null，交给检索路径");
  } finally { fs.rmSync(big, { recursive: true, force: true }); }
});

test("空知识库不做全量注入（没有知识可给）", async () => {
  const base = fs.mkdtempSync(path.join(os.tmpdir(), "tier-empty-"));
  try {
    const r = await tryFullInject(base);
    assert.equal(r, null, "没有知识产物时全量注入无意义");
  } finally { fs.rmSync(base, { recursive: true, force: true }); }
});
