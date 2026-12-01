// test/_fixtures.mjs —— 变更检测测试共用的夹具（非测试文件，仅供 import）
//
// 为什么抽出来：changes-analyze（知识影响分析）与 changes-moves（移动检测）
// 需要同一套「临时仓库 + 引用源码的卡片」夹具。两处各写一份，改一处忘另一处时
// 会得到两套不同的 mtime 语义，测试结论互相矛盾。
import fs from "node:fs";
import os from "node:os";
import path from "node:path";

// 调 kb_check_changes：走 project.mjs（既有测试与调用方的入口），
// 顺带验证拆文件后 handle 仍然从原入口可达（向后兼容）
export async function check(targetPath, extra = {}) {
  const project = await import("../lib/tools/project.mjs");
  const res = await project.handle("kb_check_changes", { targetPath, ...extra });
  return { res, out: JSON.parse(res.text) };
}

export function makeProject() {
  const base = fs.mkdtempSync(path.join(os.tmpdir(), "cc-analyze-"));
  fs.mkdirSync(path.join(base, "src"), { recursive: true });
  fs.mkdirSync(path.join(base, "wiki", "memory"), { recursive: true });
  fs.writeFileSync(path.join(base, "src", "a.js"), "export const a = 1;\n");
  fs.writeFileSync(path.join(base, "src", "b.js"), "export const b = 2;\n");
  fs.writeFileSync(path.join(base, "wiki", "memory", "PROJECT.md"), "## 约定\n- x\n");
  return base;
}

// 写一张引用指定源码的卡片（knowledge/zh/<模块>/<名字>.md）
export function writeCard(base, moduleName, name, sourceFiles, category = "模块概述") {
  const dir = path.join(base, "wiki", "knowledge", "zh", moduleName);
  fs.mkdirSync(dir, { recursive: true });
  const fm = [
    "---",
    "kind: card",
    "name: " + name,
    "category: " + category,
    "scope:",
    "  - src/**",
    "source_files:",
    ...sourceFiles.map((s) => "  - " + s),
    "---",
    "",
    "# " + name,
    "",
    "正文内容，用来估算 token 与判定空壳。",
    "",
  ].join("\n");
  fs.writeFileSync(path.join(dir, name + ".md"), fm);
}

export const sleep = (ms) => new Promise((r) => setTimeout(r, ms));
