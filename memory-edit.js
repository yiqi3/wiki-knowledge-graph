// memory-edit.js —— 长期记忆的「精确行编辑」引擎（kb_memory_write 的精确修改通道）· 对外门面
// 职责分层：
//   纯逻辑（校验 / 唯一命中定位 / 改删插 / 变更清单）→ lib/memory-edit-ops.mjs，不碰磁盘，可独立单测
//   磁盘 IO（读既有内容 / .bak 备份 / 临时文件 rename 原子写）→ 本文件，只负责「怎么安全落盘」
// 落盘：写前备份 <file>.bak，再写临时文件 + rename 原子替换（避免写一半把记忆文件截断）。
// 门面约定：本文件继续对外导出 editMemoryFile / atomicWrite / applyOps / formatChanges / MemoryEditError，
//   调用方（server.mjs、lib/tools/memory.mjs）的 import 路径与行为都不变。

import fs from "fs/promises";
import path from "path";
import { applyOps, formatChanges, MemoryEditError } from "./lib/memory-edit-ops.mjs";
import { ownerOf, chownQuiet } from "./lib/owner.mjs";

// 对外再导出：保持 memory-edit.js 作为唯一门面，纯逻辑实现下沉到 lib/ 后调用方无感
export { applyOps, formatChanges, MemoryEditError };

// ---------- 原子写：.bak 备份 + 临时文件 rename ----------

// 读既有内容：只有「文件不存在」才算空文件；其它读失败（权限/IO）必须中止，绝不能当成空文件覆盖
async function readExisting(filePath) {
  try {
    return await fs.readFile(filePath, "utf8");
  } catch (e) {
    if (e.code === "ENOENT") return null;
    throw new MemoryEditError("READ_FAILED", `记忆文件读取失败（${e.code || e.message}），已中止以免误覆盖`);
  }
}

// 属主保持见 lib/owner.mjs（三处写路径共用同一实现，不再各写一份）
export async function atomicWrite(filePath, content, prev) {
  await fs.mkdir(path.dirname(filePath), { recursive: true });
  const old = prev === undefined ? await readExisting(filePath) : prev;
  // 必须在写 tmp 之前取属主：rename 之后原文件已被替换，就取不到了
  const owner = await ownerOf(filePath);
  if (old !== null && old !== content) {
    try {
      await fs.writeFile(filePath + ".bak", old, "utf8");
      await chownQuiet(filePath + ".bak", owner);
    } catch (e) { /* 备份失败不阻塞写入 */ }
  }
  const tmp = `${filePath}.tmp-${process.pid}-${Date.now()}`;
  await fs.writeFile(tmp, content, "utf8");
  await chownQuiet(tmp, owner); // 关键：rename 前给 tmp 设好属主，rename 后才不会变成 root
  await fs.rename(tmp, filePath); // 同目录 rename 为原子替换
  return { backup: old !== null && old !== content };
}

// ---------- 对外的精确编辑入口：读原文 → 精确改行 → 原子落盘 ----------

export async function editMemoryFile(filePath, ops) {
  const old = (await readExisting(filePath)) ?? "";
  const { text, changes } = applyOps(old, ops);
  if (text === old) {
    return { ok: true, noop: true, filePath, changes: [], summary: "无实际变更（未写盘）" };
  }
  const { backup } = await atomicWrite(filePath, text, old);
  return {
    ok: true,
    noop: false,
    filePath,
    backup,
    changes,
    summary: formatChanges(changes).join("\n"),
  };
}
