// test/drift.test.mjs —— 知识库漂移检测回归测试
//
// 守的是用户实测反馈的两个问题：
//   ① 代码改了，AI 不主动更新知识库 → 必须能从检索/准备结果里看到「已过期」
//   ② 知识库缺某块但源码里有，AI 不回去补 → 必须能看到「有缺口」及具体目录
//
// 另有一条硬约束必须钉死：**检测只读**。
// kb_search 的既有契约是「只读，不触发刷新」（无写权限环境靠它才能检索），
// 若漂移检测顺手推进了快照或写了索引，契约就破了，且会复现审计修过的
// 「静默丢失」模式（看一眼就把未同步标记消费掉）。
import { test } from "node:test";
import assert from "node:assert/strict";
import fs from "node:fs";
import os from "node:os";
import path from "node:path";
import { detectDrift } from "../lib/prepare/drift.mjs";
import { buildSnapshot, hashAll } from "../lib/snapshot.mjs";
import { getSnapshotPath } from "../lib/paths.mjs";

function makeProject({ withCard = false } = {}) {
  const base = fs.mkdtempSync(path.join(os.tmpdir(), "drift-"));
  fs.mkdirSync(path.join(base, "src", "auth"), { recursive: true });
  fs.mkdirSync(path.join(base, "src", "api"), { recursive: true });
  fs.writeFileSync(path.join(base, "src", "auth", "login.js"), "export function login(){return 1}");
  fs.writeFileSync(path.join(base, "src", "api", "list.js"), "export function list(){return []}");
  if (withCard) {
    fs.mkdirSync(path.join(base, "wiki", "knowledge", "zh", "auth"), { recursive: true });
    fs.writeFileSync(
      path.join(base, "wiki", "knowledge", "zh", "auth", "登录设计.md"),
      "---\nkind: card\nname: 登录设计\ncategory: 业务逻辑\nscope: [src/auth/**]\nsource_files: [src/auth/login.js]\n---\n\n## 登录\n走 JWT。\n",
    );
  }
  return base;
}

async function writeBaseline(base) {
  const snap = await buildSnapshot(base);
  await hashAll(snap, base);
  fs.mkdirSync(path.join(base, "wiki", ".meta"), { recursive: true });
  fs.writeFileSync(getSnapshotPath(base), JSON.stringify(snap));
  return snap;
}

test("没有任何知识产物时状态为 not_initialized，且 hint 明确拆穿 kb_index 误解", async () => {
  const base = makeProject();
  try {
    const d = await detectDrift(base);
    assert.equal(d.status, "not_initialized");
    // 源码目录必须按目录聚合给出，否则 agent 不知道从哪开始建卡
    assert.ok(d.dirs.length > 0, "应给出源码目录分布");
    assert.ok(d.dirs.some((x) => x.dir === "src/auth"));
    // 文案必须点破「kb_index 不产生知识」——这是实测中 AI 被误导的直接原因
    assert.match(d.hint, /kb_index/);
    assert.match(d.hint, /不产生知识/);
    assert.match(d.hint, /kb_write_card/);
  } finally {
    fs.rmSync(base, { recursive: true, force: true });
  }
});

test("有知识库但无快照基线时状态为 no_baseline，不得谎称无变更", async () => {
  const base = makeProject({ withCard: true });
  try {
    const d = await detectDrift(base);
    assert.equal(d.status, "no_baseline");
    // 关键：不能返回 clean——「检测不了」不等于「没问题」
    assert.notEqual(d.status, "clean");
    assert.match(d.hint, /kb_check_changes/);
  } finally {
    fs.rmSync(base, { recursive: true, force: true });
  }
});

test("源码改动后状态为 stale，并给出受影响的现有产物", async () => {
  const base = makeProject({ withCard: true });
  try {
    await writeBaseline(base);
    fs.writeFileSync(path.join(base, "src", "auth", "login.js"), "export function login(){return 42}");
    const d = await detectDrift(base);
    assert.equal(d.status, "stale");
    assert.equal(d.changes.total, 1);
    assert.deepEqual(d.changes.changed, ["src/auth/login.js"]);
    // 只报「代码变了」不够——必须指出该更新哪个知识文件
    assert.ok(d.affectedProducts.length > 0, "应给出受影响产物");
    assert.match(d.affectedProducts[0].product, /登录设计\.md/);
    assert.match(d.hint, /知识库已过期/);
  } finally {
    fs.rmSync(base, { recursive: true, force: true });
  }
});

test("代码未变但有源码从未被引用时状态为 gap，并按目录给出缺口", async () => {
  const base = makeProject({ withCard: true });
  try {
    await writeBaseline(base);
    const d = await detectDrift(base);
    assert.equal(d.status, "gap");
    assert.equal(d.changes.total, 0);
    // src/api/list.js 没有任何卡片引用它 → 必须出现在缺口里
    assert.ok(d.uncoveredDirs.some((x) => x.dir === "src/api"));
    assert.match(d.hint, /知识库有缺口/);
  } finally {
    fs.rmSync(base, { recursive: true, force: true });
  }
});

test("变更清单必须截断：大批量变更时返回体不得随变更数线性膨胀", async () => {
  // 复刻实测场景：项目积压上千处变更后，每次检索都把上千个文件名读进上下文。
  // 检测挂在每一次 kb_search 上，这条约束不守住，「用久了变慢」会复现。
  const base = makeProject({ withCard: true });
  try {
    await writeBaseline(base);
    // 造 120 个变更文件（远超 50 条的展示上限）
    for (let i = 0; i < 120; i++) {
      fs.writeFileSync(path.join(base, "src", "auth", "m" + i + ".js"), "export const x" + i + " = 1");
    }
    const d = await detectDrift(base);
    assert.equal(d.status, "stale");
    // 总数必须如实给出，不能被截断后的长度冒充
    assert.equal(d.changes.total, 120);
    assert.equal(d.changes.addedTotal, 120);
    // 展示被截断
    assert.ok(d.changes.added.length <= 50, "清单必须截断到 50 条内");
    // 提示文案里的「等 N 个」必须用真实总数，不能写成「等 50 个」
    assert.match(d.hint, /120 个/, "提示必须报真实总数，实际：" + d.hint);
    assert.ok(!/等 50 个/.test(d.hint), "不得把截断后的长度当成总数");
  } finally {
    fs.rmSync(base, { recursive: true, force: true });
  }
});

test("检测必须只读：不得推进快照、不得改写快照文件", async () => {
  const base = makeProject({ withCard: true });
  try {
    await writeBaseline(base);
    const before = fs.readFileSync(getSnapshotPath(base), "utf8");
    fs.writeFileSync(path.join(base, "src", "auth", "login.js"), "export function login(){return 99}");
    const d1 = await detectDrift(base);
    assert.equal(d1.status, "stale");
    // 快照内容一个字节都不能变：否则「看一眼检索结果」就把未同步标记消费掉了
    assert.equal(fs.readFileSync(getSnapshotPath(base), "utf8"), before);
    // 再检测一次仍必须是 stale（证明状态没被消费）
    const d2 = await detectDrift(base);
    assert.equal(d2.status, "stale");
  } finally {
    fs.rmSync(base, { recursive: true, force: true });
  }
});

test("快照损坏时降级为 no_baseline，不抛错也不谎称干净", async () => {
  const base = makeProject({ withCard: true });
  try {
    fs.mkdirSync(path.join(base, "wiki", ".meta"), { recursive: true });
    fs.writeFileSync(getSnapshotPath(base), "{ 坏掉的 JSON");
    const d = await detectDrift(base);
    assert.equal(d.status, "no_baseline");
  } finally {
    fs.rmSync(base, { recursive: true, force: true });
  }
});

test("非法 targetPath 返回 null 而不是抛错（检测是附加能力，不得拖垮检索）", async () => {
  assert.equal(await detectDrift(null), null);
  assert.equal(await detectDrift(""), null);
  const d = await detectDrift(path.join(os.tmpdir(), "根本不存在的目录-" + Date.now()));
  assert.ok(d === null || typeof d === "object");
});
