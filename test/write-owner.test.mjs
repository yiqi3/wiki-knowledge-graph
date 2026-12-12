// test/write-owner.test.mjs —— 知识库写入必须保持原有属主
//
// 守的是实测隐患（2026-12-02）：
//   MCP 服务以 root 运行，被索引项目目录属主是 www。
//   writeProtected 直接 writeFile 会让 wiki/ 下的知识产物变成 root:root，
//   宝塔面板/站点进程（www）随后读不到也改不了——工具不报错，坏在下一次访问。
import { test } from "node:test";
import assert from "node:assert/strict";
import fs from "node:fs";
import os from "node:os";
import path from "node:path";
import { writeProtected } from "../lib/write.mjs";

function tmpDir() { return fs.mkdtempSync(path.join(os.tmpdir(), "writeowner-")); }

test("writeProtected：已有文件属主保持不变（含 .bak 备份）", async (t) => {
  // 属主是 POSIX 概念：Windows 没有 process.getuid 也没有 chown，本用例只会报错
  if (process.platform === "win32") { t.skip("Windows 无 POSIX 属主：process.getuid 不存在，fs.chown 也不生效，测不到属主保持语义"); return; }
  const dir = tmpDir();
  try {
    const f = path.join(dir, "a.md");
    fs.writeFileSync(f, "old content");
    if (process.getuid() !== 0) { t.skip("非 root 环境无法构造属主变化"); return; }
    let target = null;
    for (const uid of [65534, 1000, 1001]) {
      try { fs.chownSync(f, uid, uid); target = uid; break; } catch (e) { /* next */ }
    }
    if (target === null) { t.skip("无法设置测试属主"); return; }

    await writeProtected(f, "new content");

    assert.equal(fs.statSync(f).uid, target, "正文文件必须保持原属主");
    assert.equal(fs.readFileSync(f, "utf8"), "new content");
    const bak = f + ".bak";
    if (fs.existsSync(bak)) {
      assert.equal(fs.statSync(bak).uid, target, ".bak 备份也必须保持原属主");
      assert.equal(fs.readFileSync(bak, "utf8"), "old content");
    }
  } finally { fs.rmSync(dir, { recursive: true, force: true }); }
});

test("writeProtected：新文件跟随父目录属主", async (t) => {
  // 同一条理由：新文件跟随父目录属主只能在 POSIX 下观察
  if (process.platform === "win32") { t.skip("Windows 无 POSIX 属主：process.getuid 不存在，测不到新文件跟随父目录属主"); return; }
  const dir = tmpDir();
  try {
    const sub = path.join(dir, "wiki", "memory");
    fs.mkdirSync(sub, { recursive: true });
    const f = path.join(sub, "NEW.md");
    await writeProtected(f, "fresh");
    assert.ok(fs.existsSync(f));
    if (process.getuid() === 0) {
      assert.equal(fs.statSync(f).uid, fs.statSync(sub).uid, "新文件应跟随父目录属主");
    }
  } finally { fs.rmSync(dir, { recursive: true, force: true }); }
});
