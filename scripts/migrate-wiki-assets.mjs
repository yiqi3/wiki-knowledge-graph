// scripts/migrate-wiki-assets.mjs —— 旧版知识资产迁移工具
//
// 依据 docs/AUDIT-LEGACY.md 第 8 章的 12 步方案实现其中可自动化的部分。
//
// 设计原则（来自任务书 2.4 / 2.5）：
//   索引迁移 ≠ 知识迁移。索引是技术产物，可重建；知识正文/记忆/页面关系/
//   卡片元数据/源码关联 必须完整保留。所以本工具**只搬知识，不动索引**，
//   并在搬完后单独报告索引状态（是否落后、是否需要重建）。
//
//   未经完整验证不删除旧版数据。本工具**从不删除**任何文件，只做：
//     清单 → 校验 → dry-run → 复制 → 复核
//   删除 .bak 之类需要人工确认的动作，只输出建议命令，不执行。
//
// 用法：
//   node scripts/migrate-wiki-assets.mjs --source <旧仓库根> [--target <新仓库根>] --inventory
//   node scripts/migrate-wiki-assets.mjs --source <旧仓库根> [--target <新仓库根>] --dry-run
//   node scripts/migrate-wiki-assets.mjs --source <旧仓库根> [--target <新仓库根>] --apply
//
// 不传 --target 时默认 target === source（原地校验/原地备份，用于先验证结构）。
import fs from "node:fs";
import path from "node:path";
import crypto from "node:crypto";

// 要迁移的知识资产（相对 wiki/）。索引与 .meta 不在此列——它们是派生物。
const ASSET_DIRS = ["knowledge", "zh", "en", "memory"];
const ASSET_FILES = [".meta"]; // 只报告，不迁移
// 永不迁移：索引（派生）、快照（要重建）、备份（审计已判定可弃）
const NEVER_MIGRATE = [/^index\//, /^\.meta\//, /\.bak$/, /\.premigration\.bak$/];

function parseArgs(argv) {
  const out = { source: null, target: null, mode: null };
  for (let i = 2; i < argv.length; i++) {
    const a = argv[i];
    if (a === "--source") out.source = argv[++i];
    else if (a === "--target") out.target = argv[++i];
    else if (a === "--inventory") out.mode = "inventory";
    else if (a === "--dry-run") out.mode = "dry-run";
    else if (a === "--apply") out.mode = "apply";
  }
  if (!out.source) { console.error("缺少 --source <旧仓库根>"); process.exit(2); }
  if (!out.target) out.target = out.source;
  if (!out.mode) out.mode = "inventory";
  return out;
}

function sha256(buf) {
  return crypto.createHash("sha256").update(buf).digest("hex");
}

// 递归列出 wiki 下的知识文件（排除索引/快照/备份）
function listAssets(wikiRoot) {
  const out = [];
  const walk = (dir, rel) => {
    if (!fs.existsSync(dir)) return;
    for (const e of fs.readdirSync(dir, { withFileTypes: true })) {
      const abs = path.join(dir, e.name);
      const r = rel ? rel + "/" + e.name : e.name;
      if (e.isDirectory()) { walk(abs, r); continue; }
      if (NEVER_MIGRATE.some((re) => re.test(r))) continue;
      out.push({ rel: r, abs, size: fs.statSync(abs).size });
    }
  };
  for (const d of ASSET_DIRS) walk(path.join(wikiRoot, d), d);
  return out.sort((a, b) => a.rel.localeCompare(b.rel));
}

// 按类型统计（用于清单与迁移后复核）
function classify(rel) {
  if (rel.startsWith("knowledge/")) {
    if (rel.endsWith("_index.yaml")) return "index-yaml";
    if (rel.endsWith("_module.yaml")) return "module-yaml";
    return "card";
  }
  if (rel.startsWith("zh/content/") || rel.startsWith("en/content/")) return "page";
  if (rel.startsWith("memory/")) return "memory";
  return "other";
}

function summarize(assets) {
  const byType = {};
  for (const a of assets) {
    const t = classify(a.rel);
    byType[t] = (byType[t] || 0) + 1;
  }
  return byType;
}

// 报告索引状态（只读，不重建）
function reportIndex(wikiRoot) {
  const idx = path.join(wikiRoot, "index");
  const out = { present: fs.existsSync(idx), files: [] };
  if (!out.present) return out;
  const walk = (d) => {
    for (const e of fs.readdirSync(d, { withFileTypes: true })) {
      const p = path.join(d, e.name);
      if (e.isDirectory()) walk(p);
      else out.files.push({ rel: path.relative(idx, p), size: fs.statSync(p).size });
    }
  };
  walk(idx);
  return out;
}

function main() {
  const { source, target, mode } = parseArgs(process.argv);
  const srcWiki = path.join(source, "wiki");
  const dstWiki = path.join(target, "wiki");

  if (!fs.existsSync(srcWiki)) {
    console.error("源 wiki 目录不存在：" + srcWiki);
    process.exit(2);
  }

  const assets = listAssets(srcWiki);
  const byType = summarize(assets);
  const totalBytes = assets.reduce((s, a) => s + a.size, 0);

  console.log("=".repeat(70));
  console.log("知识资产清单  source=" + srcWiki);
  console.log("=".repeat(70));
  console.log("文件数: " + assets.length + "  总字节: " + totalBytes);
  console.log("按类型: " + JSON.stringify(byType, null, 0));

  const idx = reportIndex(srcWiki);
  console.log("\n索引状态: " + (idx.present ? idx.files.length + " 个文件（不迁移，按审计结论可直接复用）" : "无索引目录"));
  if (idx.present) idx.files.forEach((f) => console.log("  " + f.rel + "  " + f.size + "B"));

  if (mode === "inventory") {
    console.log("\n--- 逐文件清单 ---");
    assets.forEach((a) => console.log("  [" + classify(a.rel).padEnd(12) + "] " + a.rel + "  " + a.size + "B"));
    return;
  }

  // dry-run / apply 共用：算目标路径、检查冲突
  const plan = assets.map((a) => ({
    ...a,
    dstAbs: path.join(dstWiki, a.rel),
    hash: sha256(fs.readFileSync(a.abs)),
  }));

  let willCopy = 0, willSkip = 0, conflicts = [];
  for (const p of plan) {
    if (fs.existsSync(p.dstAbs)) {
      const dstHash = sha256(fs.readFileSync(p.dstAbs));
      if (dstHash === p.hash) willSkip++;
      else conflicts.push(p);
    } else willCopy++;
  }

  console.log("\n--- 迁移计划 ---");
  console.log("待复制: " + willCopy + "  已存在且相同（跳过）: " + willSkip + "  内容冲突: " + conflicts.length);
  if (conflicts.length) {
    console.log("\n冲突文件（目标已存在且内容不同，不会覆盖）：");
    conflicts.forEach((c) => console.log("  " + c.rel));
    console.log("\n处理建议：人工确认保留哪一版。本工具不覆盖、不删除。");
  }

  if (mode === "dry-run") {
    console.log("\n(dry-run，未写盘)");
    return;
  }

  // apply：先全量备份，再复制，再逐文件 hash 复核
  const stamp = new Date().toISOString().replace(/[:.]/g, "-");
  const backupDir = path.join(dstWiki, ".migration-backup", stamp);
  fs.mkdirSync(backupDir, { recursive: true });

  console.log("\n--- 执行 ---");
  let copied = 0, backed = 0;
  for (const p of plan) {
    if (fs.existsSync(p.dstAbs)) {
      // 已存在的先备份（即使内容相同也备份，保证可回滚）
      const bDst = path.join(backupDir, p.rel);
      fs.mkdirSync(path.dirname(bDst), { recursive: true });
      fs.copyFileSync(p.dstAbs, bDst);
      backed++;
      const dstHash = sha256(fs.readFileSync(p.dstAbs));
      if (dstHash === p.hash) continue;
      continue; // 冲突不覆盖，已在计划里报告
    }
    fs.mkdirSync(path.dirname(p.dstAbs), { recursive: true });
    fs.copyFileSync(p.abs, p.dstAbs);
    copied++;
  }

  // 复核：逐文件 hash 比对
  let verified = 0, mismatched = [];
  for (const p of plan) {
    if (!fs.existsSync(p.dstAbs)) { mismatched.push({ rel: p.rel, why: "目标缺失" }); continue; }
    const h = sha256(fs.readFileSync(p.dstAbs));
    if (h === p.hash) verified++;
    else mismatched.push({ rel: p.rel, why: "hash 不一致" });
  }

  console.log("复制 " + copied + " 个，备份 " + backed + " 个到 " + backupDir);
  console.log("hash 复核通过 " + verified + "/" + plan.length);
  if (mismatched.length) {
    console.log("\n复核失败：");
    mismatched.forEach((m) => console.log("  " + m.rel + "  (" + m.why + ")"));
    process.exitCode = 1;
  }

  console.log("\n--- 后续（需人工执行）---");
  console.log("1. 重建快照基线：调用 kb_check_changes（首次会建基线，hash 覆盖率 100%）");
  console.log("2. 校验索引：kb_index verify（本工具不动索引，索引落后需自行决定是否重建）");
  console.log("3. 删除 .bak 属破坏性操作，本工具不执行。确认后再手动删除。");
  console.log("4. 回滚：把 " + backupDir + " 下的文件复制回原位");
}

main();
