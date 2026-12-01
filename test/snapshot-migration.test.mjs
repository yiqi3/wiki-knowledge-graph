// test/snapshot-migration.test.mjs —— 旧口径快照的迁移测试
//
// 守两件事：
//   1. 旧快照里的非源码条目（runtime/ 下的编译缓存等）必须被剔除，
//      且**不计入 removed**——那是口径变了，不是文件被删了。
//      若不剔除，api.yiqion.cn 会一次性报「删了 7866 个文件」的假变更。
//   2. 迁移必须幂等：新口径建出的快照再过一遍，剔除数为 0。
import { test } from "node:test";
import assert from "node:assert/strict";
import fs from "node:fs";
import os from "node:os";
import path from "node:path";
import { migrateSnapshot } from "../lib/snapshot-store.mjs";
import { getSnapshotPath } from "../lib/paths.mjs";
import { makeProject, check } from "./_fixtures.mjs";

test("migrateSnapshot：剔除非源码条目并计数", () => {
  const old = {
    "internal/app/x.go": { size: 1, mtime: 1, hash: "h1" },
    "runtime/debug.log": { size: 2, mtime: 2, hash: "h2" },
    "runtime/.gocache/aa/bb-d": { size: 3, mtime: 3, hash: "h3" },
    "node_modules/pkg/index.js": { size: 4, mtime: 4, hash: "h4" },
  };
  const { snap, dropped } = migrateSnapshot(old);
  assert.equal(dropped, 3, "三条垃圾必须被剔除");
  assert.deepEqual(Object.keys(snap), ["internal/app/x.go"], "真实源码保留");
});

test("migrateSnapshot：幂等，新口径快照再迁一次剔除数为 0", () => {
  const clean = { "internal/app/x.go": { size: 1, mtime: 1, hash: "h" } };
  const { snap, dropped } = migrateSnapshot(clean);
  assert.equal(dropped, 0);
  assert.deepEqual(snap, clean);
  // 空/null 输入不得抛错
  assert.equal(migrateSnapshot(null).dropped, 0);
  assert.equal(migrateSnapshot({}).dropped, 0);
});

test("kb_check_changes：旧口径快照的垃圾条目不得被报成 removed", async () => {
  const base = makeProject();
  try {
    // 手工写一个「旧口径」快照：含真实源码，也含 runtime 缓存垃圾
    const snapDir = path.dirname(getSnapshotPath(base));
    fs.mkdirSync(snapDir, { recursive: true });
    fs.mkdirSync(path.join(base, "runtime", ".gocache"), { recursive: true });
    fs.writeFileSync(path.join(base, "runtime", ".gocache", "aa-d"), "cache");
    fs.writeFileSync(path.join(base, "runtime", "debug.log"), "log");
    const oldSnap = {
      "src/a.js": { size: 19, mtime: Date.now(), hash: "deadbeef" },
      "runtime/.gocache/aa-d": { size: 5, mtime: Date.now(), hash: "c1" },
      "runtime/debug.log": { size: 3, mtime: Date.now(), hash: "c2" },
    };
    fs.writeFileSync(getSnapshotPath(base), JSON.stringify(oldSnap));

    const { out } = await check(base);
    // 关键断言：垃圾条目被剔除，但绝不出现在 removed 里
    assert.equal(out.removed.includes("runtime/debug.log"), false,
      "口径迁移不得被报成文件被删除");
    assert.equal(out.removed.includes("runtime/.gocache/aa-d"), false);
    assert.equal(out.snapshotMigrated, 2, "剔除数必须透出，实际：" + out.snapshotMigrated);
    assert.ok(out.migrationNote && out.migrationNote.includes("剔除"),
      "必须说明是口径迁移而非删除");
  } finally { fs.rmSync(base, { recursive: true, force: true }); }
});

test("kb_check_changes：新口径快照不产生迁移噪音", async () => {
  const base = makeProject();
  try {
    // 先正常跑一次建基线（走新口径）
    await check(base);
    // 第二次调用：无改动、无迁移
    const { out } = await check(base);
    assert.equal(out.snapshotMigrated, undefined, "干净快照不该有迁移字段");
    assert.equal(out.total, 0, "无改动时报 0");
  } finally { fs.rmSync(base, { recursive: true, force: true }); }
});
