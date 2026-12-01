// test/prepare-recall.test.mjs —— 过度召回的回归测试
//
// 真实反例（yiqi-panel）：改 internal/config/config.go 时，
// 「第三方登录接入」卡片因为 source_files 里含 config.go 被 L1 命中，
// 而它 category=外部集成 → 永远 HIGH → 占掉一个 HIGH 名额，
// 触发层间熔断，把配置系统自己的概述(489t)/架构(347t) 全挤进 gap。
// 但那张卡的主体讲的是 OAuth/HMAC 与绑定校验，跟「改配置加载」无关。
//
// 修复：source_files 命中但 scope 不覆盖该文件时，降 score 并降一档 tier。
// 本测试钉死这个行为——如果谁把降档逻辑删了，这里必须挂。
import { test } from "node:test";
import assert from "node:assert/strict";
import fs from "node:fs";
import os from "node:os";
import path from "node:path";
import { prepare } from "../lib/prepare/index.mjs";

// 造一个复现该问题的 fixture：
//   A 卡：scope 覆盖 config/，source_files 含 config.go → 讲的就是这个模块
//   B 卡：scope 是 auth/**，source_files 也含 config.go → 只是把 config 当配置项引用
//   两张卡 category 都是 HIGH 类
function makeFixture() {
  const base = fs.mkdtempSync(path.join(os.tmpdir(), "prep-recall-"));
  const K = path.join(base, "wiki", "knowledge", "zh");
  const S = path.join(base, "internal");
  for (const d of [K + "/配置系统", K + "/横切主题", S + "/config", S + "/auth"]) {
    fs.mkdirSync(d, { recursive: true });
  }
  fs.writeFileSync(path.join(S, "config", "config.go"), "package config");
  fs.writeFileSync(path.join(S, "auth", "auth.go"), "package auth");

  // 这张讲的就是配置模块：scope 覆盖 config/
  fs.writeFileSync(path.join(K, "配置系统", "架构设计.md"), [
    "---", "name: 配置系统架构", "category: 模块架构",
    "scope:", "  - 'internal/config/**'",
    "source_files:", "  - internal/config/config.go",
    "---", "# 架构", "内容".repeat(120),
  ].join("\n"));

  // 这张主体讲外部集成：scope 是 auth/，但 source_files 也提到 config.go
  fs.writeFileSync(path.join(K, "横切主题", "外部集成.md"), [
    "---", "name: 外部集成", "category: 外部集成",
    "scope:", "  - 'internal/auth/**'",
    "source_files:", "  - internal/config/config.go", "  - internal/auth/auth.go",
    "---", "# 外部集成", "内容".repeat(250),
  ].join("\n"));

  return { base };
}

test("source_files 命中但 scope 不覆盖 → 降 tier，不占 HIGH 名额", async () => {
  const { base } = makeFixture();
  try {
    const r = await prepare(base, {
      files: ["internal/config/config.go"],
      budget: { maxTokens: 8000, maxItems: 10 },
    });
    const ext = r.provided.find((p) => p.path.includes("外部集成"));
    const arch = r.provided.find((p) => p.path.includes("架构设计"));
    assert.ok(ext, "外部集成卡仍应被提供（source_files 是真证据，不排除）");
    assert.ok(arch, "配置系统架构必须被提供——不能被外部集成挤掉");
    // 关键：外部集成原本 category=外部集成 → HIGH，降档后应为 NORMAL
    assert.equal(ext.tier, "NORMAL", "scope 不一致的卡片必须降一档，实际 tier=" + ext.tier);
    // why 要说明「可能只作配置引用」，让 agent 知道相关度不高
    assert.ok(/scope 不覆盖/.test(ext.why), "why 应说明降权原因，实际：" + ext.why);
  } finally { fs.rmSync(base, { recursive: true, force: true }); }
});

test("scope 覆盖目标文件时 → 不降档，正常参与 HIGH", async () => {
  const { base } = makeFixture();
  try {
    const r = await prepare(base, {
      files: ["internal/auth/auth.go"],
      budget: { maxTokens: 8000, maxItems: 10 },
    });
    const ext = r.provided.find((p) => p.path.includes("外部集成"));
    assert.ok(ext, "外部集成卡应被提供");
    // 它的 scope 覆盖 auth.go → 讲的确实是这个模块 → 不降档
    assert.equal(ext.tier, "HIGH", "scope 覆盖时必须保持 HIGH，实际 tier=" + ext.tier);
    assert.ok(!/scope 不覆盖/.test(ext.why), "scope 覆盖时 why 不应说降权");
  } finally { fs.rmSync(base, { recursive: true, force: true }); }
});

test("降档只降一档，不跨到底（source_files 仍是真证据）", async () => {
  const { base } = makeFixture();
  try {
    const r = await prepare(base, {
      files: ["internal/config/config.go"],
      budget: { maxTokens: 8000, maxItems: 10 },
    });
    const ext = r.provided.find((p) => p.path.includes("外部集成"));
    assert.ok(ext, "不应被完全排除");
    assert.notEqual(ext.tier, "LOW", "不应直接降到 LOW——命中仍是真证据");
  } finally { fs.rmSync(base, { recursive: true, force: true }); }
});
