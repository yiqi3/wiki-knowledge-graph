// lib/owner.mjs —— 写入时的属主保持（单一来源）
//
// 为什么必须有这一层（实测隐患，2026-12-02）：
//   MCP 服务以 root 运行，而被索引项目的目录属主是 www（宝塔面板/站点进程）。
//   任何「写文件」都会让文件变成 root:root，www 随后读不到也改不了——
//   工具本身不报错，坏在下一次以 www 身份访问时 EACCES/403。
//
// 实测事故：api.yiqion.cn 的 wiki/memory/PROJECT.md 被 kb_memory_write 写成
// root:root，而 .bak 仍是 www（两条写路径各自为政），属主不一致正是破绽。
//
// 规则统一为：沿用目标文件原有属主；文件本不存在则跟随父目录属主。
// 非 root 身份跑时 chown 会失败，但那时属主天然正确，所以失败一律不阻断写入。
//
// 三处写路径（writeProtected / atomicWrite / writeSnapshot）都调本模块，
// 禁止再各自抄一份——「属主会变成 root」这个坑已经踩过一次，不能再有第二种实现。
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
