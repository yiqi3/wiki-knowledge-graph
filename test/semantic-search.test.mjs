// test/semantic-search.test.mjs —— 语义检索与忽略规则的回归测试
//
// 这组测试守三个已实测的缺陷：
//   1. embedding 只上报状态、从不参与打分 → 语义检索形同虚设
//   2. 语义分与词袋分混合后阈值失效 → 不相关任务也能供给知识
//   3. lib/vector-collect.mjs 自抄一份 IGNORE 常量，漏掉前缀规则 →
//      仓库里的 .tmp-yz-backup-* 等临时备份目录被当源码索引进库
//
// 第 2 条最危险：它不报错，只是让「不得假装掌握」这条底线失守。
import { test } from "node:test";
import assert from "node:assert/strict";
import { applyScoreFloor, fingerprint } from "../lib/vector-semantic.mjs";
import { ignoreGlobs, IGNORE_PREFIXES } from "../lib/ignore.mjs";

test("相关度下限按「相对最强命中」判定，项目越大返回越干净", () => {
  // 模拟项目用久后：1 条强命中 + 一堆词袋碰巧共享二元组的噪声
  // 阈值 = 最强命中 × 0.15 = 0.09。0.09 恰好等于阈值（>= 通过），
  // 所以噪声取 0.05 以下才确定被剔除——这正是「相对下限」的语义，
  // 不是「只留第一名」。测试数据必须体现这个边界。
  const scored = [
    { path: "a.md", score: 0.60 },
    { path: "b.md", score: 0.05 },
    { path: "c.md", score: 0.03 },
    { path: "d.md", score: 0.01 },
  ];
  const r = applyScoreFloor(scored, 4);
  assert.equal(r.kept.length, 1, "只有最强命中通过下限");
  assert.equal(r.dropped, 3, "剔除数必须如实报告，否则调用方以为库里只有 1 条");
});

test("精确命中永不因分数低被剔除（确定性证据优先）", () => {
  const scored = [
    { path: "a.md", score: 0.60 },
    { path: "ident.md", score: 0.02, exact: 3 },
  ];
  const r = applyScoreFloor(scored, 2);
  assert.ok(r.kept.some((h) => h.path === "ident.md"),
    "exact>0 是标识符/路径字面命中，分数低只说明 chunk 短，不能剔除");
});

test("语义指纹必须短且含路径，不能是正文截断", () => {
  const raw = "# 配置加载机制\n\n配置加载负责解析配置文件、校验参数。\n\n## 细节\n更多内容。";
  const fp = fingerprint("lib/config/loader.mjs", raw);
  // 路径是代码场景最强的语义信号之一，必须保留
  assert.ok(fp.includes("lib/config/loader.mjs"), "指纹应含路径");
  assert.ok(fp.includes("配置加载机制"), "指纹应含标题");
  // 长度必须受控：长文本与短查询的余弦会挤在窄带里失去区分度
  assert.ok(fp.length <= 300, `指纹应 ≤300 字符，实际 ${fp.length}`);
});

test("忽略规则必须覆盖 .tmp- 前缀目录（防止临时备份污染索引）", () => {
  const globs = ignoreGlobs();
  // 实测污染源：.tmp-yz-backup-20261201-170827 / .tmp-yz-memory
  assert.ok(globs.some((g) => g.includes(".tmp-")),
    "必须按前缀忽略 .tmp-*，只匹配精确名 'tmp' 拦不住 .tmp-yz-backup-*");
  assert.ok(IGNORE_PREFIXES.includes(".tmp-"));
  // 精确名规则仍要保留
  assert.ok(globs.some((g) => g === "**/node_modules/**"));
});

test("忽略规则支持 unignore 放开指定目录（Web UI 覆盖率统计要用）", () => {
  const globs = ignoreGlobs([], ["wiki"]);
  assert.ok(!globs.some((g) => g === "**/wiki/**"), "unignore 后不该再忽略 wiki");
});
