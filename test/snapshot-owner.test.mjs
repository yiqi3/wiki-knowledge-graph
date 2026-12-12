// test/snapshot-owner.test.mjs —— 快照写入必须保持原有属主
//
// 守的是实测隐患（2026-12-02）：
//   MCP 服务以 root 运行，被索引的项目目录属主是 www。
//   writeSnapshot 新写的文件变成 root:root，www 用户随后读不到也改不了，
//   以 www 身份再跑工具就直接 EACCES——工具本身没报错，坏在下一次调用。
import { test } from "node:test";
import assert from "node:assert/strict";
import fs from "node:fs";
import os from "node:os";
import path from "node:path";
import { writeSnapshot } from "../lib/snapshot-store.mjs";

function tmpDir() {
  return fs.mkdtempSync(path.join(os.tmpdir(), "snapowner-"));
}

test("writeSnapshot：已有文件的属主在写入后保持不变", async (t) => {
  // 属主是 POSIX 概念：Windows 没有 process.getuid 也没有 chown，本用例只会报错
  if (process.platform === "win32") { t.skip("Windows 无 POSIX 属主：process.getuid 不存在，fs.chown 也不生效，测不到写入后属主保持"); return; }
  const dir = tmpDir();
  try {
    const snapPath = path.join(dir, "file-snapshot.json");
    fs.writeFileSync(snapPath, "{}");
    const before = fs.statSync(snapPath);
    // 非 root 环境无法 chown 到别的 uid，此时属主天然正确，跳过断言
    if (process.getuid() !== 0) {
      t.skip("非 root 环境，无法构造属主变化场景");
      return;
    }
    // 造一个不同的属主（用 nobody 常见 uid 65534；不存在则用 1000）
    let target = null;
    for (const uid of [65534, 1000, 1001]) {
      try { fs.chownSync(snapPath, uid, uid); target = uid; break; } catch (e) { /* 下一个 */ }
    }
    if (target === null) { t.skip("无法设置测试属主"); return; }

    await writeSnapshot(snapPath, { "a.js": { size: 1, mtime: 1, hash: "h" } });

    const after = fs.statSync(snapPath);
    assert.equal(after.uid, target, "写入后必须保持原有 uid，否则 www 用户会读不到");
    assert.equal(after.gid, target, "写入后必须保持原有 gid");
    // 内容确实更新了（属主保持不能以「不写入」为代价）
    const parsed = JSON.parse(fs.readFileSync(snapPath, "utf8"));
    assert.deepEqual(Object.keys(parsed), ["a.js"]);
    assert.notEqual(before.size, after.size);
  } finally { fs.rmSync(dir, { recursive: true, force: true }); }
});

test("writeSnapshot：新文件跟随父目录属主", async (t) => {
  // 同一条理由：新文件跟随父目录属主只能在 POSIX 下观察
  if (process.platform === "win32") { t.skip("Windows 无 POSIX 属主：process.getuid 不存在，测不到新文件跟随父目录属主"); return; }
  const dir = tmpDir();
  try {
    const snapPath = path.join(dir, "sub", "file-snapshot.json");
    fs.mkdirSync(path.dirname(snapPath), { recursive: true });
    await writeSnapshot(snapPath, { "b.js": { size: 2, mtime: 2, hash: "h2" } });
    assert.ok(fs.existsSync(snapPath), "文件应已创建");
    const parsed = JSON.parse(fs.readFileSync(snapPath, "utf8"));
    assert.deepEqual(Object.keys(parsed), ["b.js"]);
    // 父目录属主与文件属主一致（同 uid 才能后续以该身份读写）
    const dirStat = fs.statSync(path.dirname(snapPath));
    const fileStat = fs.statSync(snapPath);
    if (process.getuid() === 0) {
      assert.equal(fileStat.uid, dirStat.uid, "新文件应跟随父目录属主");
    }
  } finally { fs.rmSync(dir, { recursive: true, force: true }); }
});
