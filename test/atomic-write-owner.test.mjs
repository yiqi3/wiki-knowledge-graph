// test/atomic-write-owner.test.mjs —— 记忆原子写必须保持原有属主
//
// 守的是实测隐患（2026-12-02）：
//   atomicWrite 用「tmp + rename」，tmp 由 MCP 服务（root）创建，
//   rename 后正文变成 root:root，而被索引项目的 wiki/ 属主是 www。
//   实测：api.yiqion.cn 的 wiki/memory/PROJECT.md 被写成 root:root，
//   .bak 却是 www（因为 .bak 走的是另一条写路径）——两者不一致正是破绽。
import { test } from "node:test";
import assert from "node:assert/strict";
import fs from "node:fs";
import os from "node:os";
import path from "node:path";
import { atomicWrite } from "../memory-edit.js";

function tmpDir() { return fs.mkdtempSync(path.join(os.tmpdir(), "awowner-")); }

test("atomicWrite：rename 后正文属主保持（不是 tmp 的 root）", async (t) => {
  // 属主是 POSIX 概念：Windows 没有 process.getuid 也没有 chown，本用例只会报错
  if (process.platform === "win32") { t.skip("Windows 无 POSIX 属主：process.getuid 不存在，fs.chown 也不生效，测不到 rename 后属主保持"); return; }
  const dir = tmpDir();
  try {
    const f = path.join(dir, "PROJECT.md");
    fs.writeFileSync(f, "## 旧内容\n");
    if (process.getuid() !== 0) { t.skip("非 root 环境无法构造属主变化"); return; }
    let target = null;
    for (const uid of [65534, 1000, 1001]) {
      try { fs.chownSync(f, uid, uid); target = uid; break; } catch (e) { /* next */ }
    }
    if (target === null) { t.skip("无法设置测试属主"); return; }

    const res = await atomicWrite(f, "## 新内容\n");

    assert.equal(fs.statSync(f).uid, target,
      "rename 后正文必须保持原属主，否则 www 用户下次读写会 EACCES");
    assert.equal(fs.statSync(f).gid, target);
    assert.equal(fs.readFileSync(f, "utf8"), "## 新内容\n");
    assert.equal(res.backup, true);
    if (fs.existsSync(f + ".bak")) {
      assert.equal(fs.statSync(f + ".bak").uid, target, ".bak 也必须保持原属主");
    }
  } finally { fs.rmSync(dir, { recursive: true, force: true }); }
});

test("atomicWrite：新文件跟随父目录属主", async (t) => {
  // 同一条理由：新文件跟随父目录属主只能在 POSIX 下观察
  if (process.platform === "win32") { t.skip("Windows 无 POSIX 属主：process.getuid 不存在，测不到新文件跟随父目录属主"); return; }
  const dir = tmpDir();
  try {
    const sub = path.join(dir, "domains");
    fs.mkdirSync(sub, { recursive: true });
    const f = path.join(sub, "data.md");
    await atomicWrite(f, "## 新域\n");
    assert.ok(fs.existsSync(f));
    if (process.getuid() === 0) {
      assert.equal(fs.statSync(f).uid, fs.statSync(sub).uid, "新文件应跟随父目录属主");
    }
    // tmp 文件不得残留
    const leftovers = fs.readdirSync(sub).filter((n) => n.includes(".tmp-"));
    assert.deepEqual(leftovers, [], "tmp 文件必须已被 rename 消费掉");
  } finally { fs.rmSync(dir, { recursive: true, force: true }); }
});
