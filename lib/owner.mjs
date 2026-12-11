// lib/owner.mjs —— 写入时的属主保持（单一来源）
// 服务以 root 跑、被索引目录属主是 www：任何写文件都会变成 root:root，
// www 随后读不到也改不了，而工具本身不报错——坏在下一次访问才暴露。
// 规则：沿用目标文件原有属主；文件不存在则跟随父目录。
// chown 失败一律不阻断：非 root 跑时属主天然正确。
// 所有写路径都必须走本模块，禁止再抄一份——坑已踩过一次。
import fs from "fs/promises";
import path from "path";

// 目标文件「应该属于谁」：优先已有文件自身，否则跟随父目录；都取不到返回 null
export async function ownerOf(filePath) {
  try {
    const st = await fs.stat(filePath);
    return { uid: st.uid, gid: st.gid };
  } catch (e) {
    try {
      const pst = await fs.stat(path.dirname(filePath));
      return { uid: pst.uid, gid: pst.gid };
    } catch (e2) { return null; }
  }
}

// 尽力把 p 的属主设为 owner。任何失败都静默忽略：
//   - 非 root 身份没有 chown 权限（此时属主天然正确）
//   - 文件系统不支持（如某些挂载）
//   - 平台没有 fs.chown
export async function chownQuiet(p, owner) {
  if (!owner || typeof fs.chown !== "function") return;
  try { await fs.chown(p, owner.uid, owner.gid); } catch (e) { /* 保持原样 */ }
}
