// 记忆 XML 污染修复：把 </conclusion> + <parameter name="sources">[...] 还原成 - **文件**： 行
//
// 污染形态（实测）：
//   - **结论**：xxxx</conclusion>
//   <parameter name="sources">["a.go","b.go"]
//   - **更新**：2026-11-25
//
// 目标形态：
//   - **结论**：xxxx
//   - **文件**：a.go
//   - **文件**：b.go
//   - **更新**：2026-11-25
//
// 原则：只做「还原」，不改任何业务结论文字。恢复不出来的一律保留原文并报告，不静默丢。
//
// 用法（需要目标目录的写权限，通常是 www 用户）：
//   node scripts/fix-memory-xml-pollution.mjs --dry-run <文件...>   只报告，不写盘
//   node scripts/fix-memory-xml-pollution.mjs <文件...>             写盘，原文件备份为 .premigration.bak
//
// 例（yz 项目）：
//   cd /www/wwwroot/yz.yiqion.cn
//   node /root/wiki-knowledge-graph/scripts/fix-memory-xml-pollution.mjs --dry-run wiki/memory/PROJECT.md wiki/memory/domains/*.md
//   node /root/wiki-knowledge-graph/scripts/fix-memory-xml-pollution.mjs wiki/memory/PROJECT.md wiki/memory/domains/*.md
//
// 为什么需要单独跑：MCP 服务的文件沙箱只允许写工作区，写 /www/wwwroot 会被拒绝。
// 实测 yz 目录属主是 www:www，需以有权限的用户执行。
import fs from "node:fs";

const DRY = process.argv.includes("--dry-run");
const files = process.argv.slice(2).filter(a => a.endsWith(".md"));

function fixContent(content) {
  const report = { sections: 0, recovered: 0, failed: [] };
  // 逐节处理：以 ## 开头为界
  const parts = content.split(/(?=^## )/m);
  const out = parts.map((sec) => {
    if (!sec.includes("</conclusion>")) return sec;
    report.sections++;
    // 1. 去掉 </conclusion>（它紧跟结论末尾）
    let s = sec.replace(/<\/conclusion>/g, "");
    // 2. 把 <parameter name="sources">[...] 换成 - **文件**： 行
    // 注意用 [ \t]* 而不是 \s*：\s 会吞掉换行符，
    // 导致替换后「- **文件**：xxx」与下一行「- **更新**：xxx」粘成一行
    // （实测踩过：阶段拆分/06-域名授权.md- **更新**：2026-11-26）。
    s = s.replace(/<parameter name="sources">(\[[^\]]*\])[ \t]*(?:<\/parameter>)?/g, (m, arrText) => {
      let arr;
      try { arr = JSON.parse(arrText); } catch (e) {
        report.failed.push({ reason: "JSON 解析失败", text: arrText.slice(0, 120) });
        return m; // 解析失败原样保留，不猜
      }
      if (!Array.isArray(arr) || arr.length === 0) return "";
      report.recovered += arr.length;
      return arr.map(f => "- **文件**：" + String(f).trim()).join("\n");
    });
    // 3. 清理可能残留的 </parameter>
    s = s.replace(/<\/parameter>/g, "");
    return s;
  });
  return { content: out.join(""), report };
}

let totalSec = 0, totalRec = 0;
for (const f of files) {
  const raw = fs.readFileSync(f, "utf8");
  const { content, report } = fixContent(raw);
  totalSec += report.sections;
  totalRec += report.recovered;
  const changed = content !== raw;
  console.log(f.split("/").slice(-2).join("/").padEnd(28)
    + " 节=" + String(report.sections).padStart(3)
    + " 恢复文件行=" + String(report.recovered).padStart(4)
    + (report.failed.length ? " 失败=" + report.failed.length : "")
    + (changed ? "" : " (无变化)"));
  if (report.failed.length) report.failed.forEach(x => console.log("    失败: " + x.reason + " | " + x.text));
  if (changed && !DRY) {
    fs.writeFileSync(f + ".premigration.bak", raw); // 迁移前备份
    fs.writeFileSync(f, content);
  }
}
console.log("\n合计: " + totalSec + " 节，恢复 " + totalRec + " 条文件依据");
console.log(DRY ? "(dry-run，未写盘)" : "(已写盘，原文件备份为 .premigration.bak)");