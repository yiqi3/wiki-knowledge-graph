// test/prepare-token.test.mjs —— token 估算的回归测试
//
// 这个公式是「预算能不能装下」的唯一依据，错了会导致明明装得下却判超限
// （或反过来超限却放进去）。用真实知识文件反推验证过 7 个精确命中。
import { test } from "node:test";
import assert from "node:assert/strict";
import { estimateTokens } from "../lib/prepare/token-estimate.mjs";

test("纯中文：1 字 1 token", () => {
  assert.equal(estimateTokens("安全设计"), 4);
});

test("纯英文：4 字符 1 token", () => {
  assert.equal(estimateTokens("abcdefgh"), 2);
});

test("混合：中文按字 + 英文按 4 字符", () => {
  // 4 个中文 + 8 个英文字符 = 4 + 2 = 6
  assert.equal(estimateTokens("安全设计abcdefgh"), 6);
});

test("空值与 null 返回 0", () => {
  assert.equal(estimateTokens(""), 0);
  assert.equal(estimateTokens(null), 0);
  assert.equal(estimateTokens(undefined), 0);
});

test("非字符串输入被转成字符串处理", () => {
  assert.equal(estimateTokens(12345), Math.round(5 / 4));
});

test("换行与标点计入非 CJK 部分", () => {
  // 2 中文 + 2 个换行 = 2 + 0.5 → 3（四舍五入）
  assert.equal(estimateTokens("中文\n\n"), 3);
});
