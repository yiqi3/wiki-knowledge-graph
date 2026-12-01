// test/prepare-module-index.test.mjs —— 模块索引的回归测试
//
// 最关键的用例是「scope 尾斜杠归一化」：globToRegExp("internal/config/")
// 对 internal/config/config.go 返回 false，而 _index.yaml 里 12 个模块的
// scope 全部以 "/" 结尾。不做归一化 = 模块导航 100% 静默失配，
// 而且不报错、看起来一切正常。这条必须钉死。
import { test } from "node:test";
import assert from "node:assert/strict";
import fs from "node:fs";
import os from "node:os";
import path from "node:path";
import { loadModuleIndex, matchScope, normalizeScopePattern } from "../lib/prepare/module-index.mjs";

function makeFixture({ indexYaml = null, dirs = [] } = {}) {
  const base = fs.mkdtempSync(path.join(os.tmpdir(), "mod-idx-"));
  const kdir = path.join(base, "wiki", "knowledge", "zh");
  fs.mkdirSync(kdir, { recursive: true });
  if (indexYaml) fs.writeFileSync(path.join(kdir, "_index.yaml"), indexYaml);
  for (const d of dirs) {
    fs.mkdirSync(path.join(kdir, d), { recursive: true });
    fs.writeFileSync(path.join(kdir, d, "概述.md"), "---\nkind: x\nname: y\n---\n正文");
  }
  return { base, kdir };
}

test("scope 尾斜杠归一化：目录前缀能匹配目录下文件（关键回归）", () => {
  assert.equal(matchScope(["internal/config/"], "internal/config/config.go"), true);
});

test("scope 已是 glob 写法时也匹配", () => {
  assert.equal(matchScope(["internal/config/**"], "internal/config/config.go"), true);
});

test("scope 全域 ** 匹配任意路径", () => {
  assert.equal(matchScope(["**"], "anything/x.go"), true);
});

test("精确文件 scope 只匹配该文件", () => {
  assert.equal(matchScope(["internal/api/handlers_frp.go"], "internal/api/handlers_frp.go"), true);
  assert.equal(matchScope(["internal/api/handlers_frp.go"], "internal/api/other.go"), false);
});

test("无扩展名的根目录文件（Makefile）能匹配自身", () => {
  assert.equal(matchScope(["Makefile"], "Makefile"), true);
  assert.equal(matchScope(["Makefile"], "other/x.go"), false);
});

test("不相关的 scope 不匹配", () => {
  assert.equal(matchScope(["internal/config/"], "cmd/main.go"), false);
});

test("空 scope 数组不匹配任何东西", () => {
  assert.equal(matchScope([], "a.go"), false);
  assert.equal(matchScope(null, "a.go"), false);
});

test("normalizeScopePattern：尾斜杠补 **", () => {
  assert.equal(normalizeScopePattern("internal/config/"), "internal/config/**");
});

test("normalizeScopePattern：glob 原样返回", () => {
  assert.equal(normalizeScopePattern("internal/config/**"), "internal/config/**");
  assert.equal(normalizeScopePattern("**"), "**");
});

test("_index.yaml 不存在时仍能工作（返回隐式模块）", async () => {
  const { base } = makeFixture({ dirs: ["模块A"] });
  try {
    const r = await loadModuleIndex(base);
    assert.equal(r.ok, true);
    assert.equal(r.hasExplicitIndex, false);
    assert.equal(r.modules.has("模块A"), true);
    assert.equal(r.modules.get("模块A").implicit, true);
  } finally { fs.rmSync(base, { recursive: true, force: true }); }
});

test("隐式模块：卡片目录存在但不在 _index.yaml 里（横切主题的真实场景）", async () => {
  const indexYaml = [
    "schema_version: 1",
    "modules:",
    "    配置系统:",
    "        title: 配置系统",
    "        scope:",
    "            - internal/config/",
  ].join("\n");
  const { base } = makeFixture({ indexYaml, dirs: ["配置系统", "横切主题"] });
  try {
    const r = await loadModuleIndex(base);
    assert.equal(r.ok, true);
    // 显式模块
    assert.equal(r.modules.get("配置系统").implicit, false);
    assert.deepEqual(r.modules.get("配置系统").scope, ["internal/config/"]);
    // 隐式模块必须被合并进来，否则会漏掉全部 HIGH 层主体
    assert.equal(r.modules.has("横切主题"), true);
    assert.equal(r.modules.get("横切主题").implicit, true);
  } finally { fs.rmSync(base, { recursive: true, force: true }); }
});

test("_module.yaml 补全 _index.yaml 里为空的字段", async () => {
  const indexYaml = [
    "modules:",
    "    配置系统:",
    "        title: 配置系统",
    "        scope: []",
  ].join("\n");
  const { base, kdir } = makeFixture({ indexYaml, dirs: ["配置系统"] });
  try {
    fs.writeFileSync(path.join(kdir, "配置系统", "_module.yaml"),
      "module_path: 配置系统\ntitle: 配置系统与参数词典\nscope:\n  - internal/config/\ndepends_on:\n  - 核心框架\n");
    const r = await loadModuleIndex(base);
    const m = r.modules.get("配置系统");
    assert.deepEqual(m.scope, ["internal/config/"]);
    assert.deepEqual(m.dependsOn, ["核心框架"]);
  } finally { fs.rmSync(base, { recursive: true, force: true }); }
});
