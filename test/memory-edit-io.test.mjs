// test/memory-edit-io.test.mjs —— 记忆精确行编辑的「落盘层」回归测试（真实临时目录）
//
// 这组测试守的是另一条底线：**失败时磁盘上一个字节都不许动**。
//   - 批量 op 中任一条失败 → 整批不生效，原文逐字节不变，不留 .bak / 临时文件
//   - 读失败（权限/IO）必须中止，绝不能退化成「当成空文件覆盖」
//   - 只有内容真的变了才写盘、才产生 .bak
// 纯逻辑（校验 / 定位 / 改删插）的用例在 test/memory-edit.test.mjs。
import { test } from "node:test";
import assert from "node:assert/strict";
import fs from "node:fs";
import os from "node:os";
import path from "node:path";
import { applyOps, editMemoryFile, atomicWrite } from "../memory-edit.js";

// 临时目录夹具：跑完必删，避免测试残留污染（支持 async 回调，先等回调结束再删）
async function withTempDir(fn) {
  const dir = fs.mkdtempSync(path.join(os.tmpdir(), "memory-edit-"));
  try { return await fn(dir); } finally { fs.rmSync(dir, { recursive: true, force: true }); }
}

const BASE = "## 构建工具\n- **结论**：用 Vite\n- **更新**：2026-10-01\n";

test("批量中第 2 个 op 失败 → 整批不落盘（文件内容、.bak、临时文件都不动）", async () => {
  await withTempDir(async (dir) => {
    const file = path.join(dir, "PROJECT.md");
    fs.writeFileSync(file, BASE, "utf8");
    const snapshot = fs.readFileSync(file);
    const ops = [
      { op: "delete", find: "- **更新**：2026-10-01" }, // 第 1 条合法
      { op: "delete", find: "## 根本不存在的主题" }, // 第 2 条找不到 → 整批必须原子失败
    ];
    // 纯逻辑层先失败：applyOps 抛出，且不产生任何写盘副作用
    assert.throws(() => applyOps(BASE, ops), (e) => e.code === "NOT_FOUND");
    // 再走真实入口，确认磁盘上一个字节都没动
    await assert.rejects(() => editMemoryFile(file, ops), (e) => e.code === "NOT_FOUND");
    assert.deepEqual(fs.readFileSync(file), snapshot, "失败后原文必须逐字节不变");
    assert.deepEqual(fs.readdirSync(dir), ["PROJECT.md"], "不得留下 .bak 或临时文件");
  });
});

test("editMemoryFile：正常编辑写盘并生成 .bak，摘要可读", async () => {
  await withTempDir(async (dir) => {
    const file = path.join(dir, "PROJECT.md");
    fs.writeFileSync(file, BASE, "utf8");
    const r = await editMemoryFile(file, [{ op: "replace", find: "- **结论**：用 Vite", text: "- **结论**：用 Rollup" }]);
    assert.equal(r.ok, true);
    assert.equal(r.noop, false);
    assert.equal(r.backup, true);
    assert.equal(fs.readFileSync(file, "utf8"), "## 构建工具\n- **结论**：用 Rollup\n- **更新**：2026-10-01\n");
    assert.equal(fs.readFileSync(file + ".bak", "utf8"), BASE, ".bak 必须是改动前的原文");
    assert.match(r.summary, /第 2 行 改/);
  });
});

test("editMemoryFile：内容无实际变更时 noop 且不写盘、不产生 .bak", async () => {
  await withTempDir(async (dir) => {
    const file = path.join(dir, "PROJECT.md");
    fs.writeFileSync(file, BASE, "utf8");
    const r = await editMemoryFile(file, [{ op: "replace", find: "- **结论**：用 Vite", text: "- **结论**：用 Vite" }]);
    assert.equal(r.noop, true);
    assert.deepEqual(fs.readdirSync(dir), ["PROJECT.md"], "noop 不写盘、不产生 .bak");
  });
});

test("atomicWrite：新建目录 + 原子替换，备份只在内容变化时产生", async () => {
  await withTempDir(async (dir) => {
    const file = path.join(dir, "deep", "a.md");
    const first = await atomicWrite(file, "x\n");
    assert.equal(first.backup, false, "文件原本不存在，不产生备份");
    assert.equal(fs.readFileSync(file, "utf8"), "x\n");
    const second = await atomicWrite(file, "y\n");
    assert.equal(second.backup, true);
    assert.equal(fs.readFileSync(file + ".bak", "utf8"), "x\n");
  });
});

test("readExisting：读失败必须中止而不是当空文件覆盖（模拟 EACCES）", async () => {
  await withTempDir(async (dir) => {
    const file = path.join(dir, "PROJECT.md");
    fs.writeFileSync(file, BASE, "utf8");
    const original = fs.promises.readFile;
    fs.promises.readFile = async () => { const e = new Error("denied"); e.code = "EACCES"; throw e; };
    try {
      await assert.rejects(() => editMemoryFile(file, [{ op: "delete", find: "- **更新**：2026-10-01" }]),
        (e) => e.code === "READ_FAILED");
    } finally {
      fs.promises.readFile = original;
    }
    assert.equal(fs.readFileSync(file, "utf8"), BASE, "读失败绝不允许退化成空文件覆盖");
  });
});
