// lib/prepare/module-index.mjs —— 项目模块表：_index.yaml + 卡片目录 → 模块索引
//
// 这个文件解决一个此前的空白：_index.yaml / _module.yaml 一直被「写入」和「计数」，
// 却从未被任何读取路径消费（见 docs/ARCH-REVIEW.md §1.1 的 grep 证据）。
// kb_prepare 的模块导航是它们的第一个消费者。
//
// 两个必须处理的坑（都有实测依据，见 docs/P1-DESIGN.md §3.1 / §3.2）：
//   1. scope 尾斜杠：globToRegExp("internal/config/") 对 internal/config/config.go
//      返回 false，而 _index.yaml 里 12 个模块的 scope 全部以 "/" 结尾。
//      不归一化 = 模块匹配 100% 静默失配（看起来接通了，实际一条都没命中）。
//   2. 隐式模块：卡片目录「横切主题」有 6 张卡（含 3 张 HIGH），
//      但不在 _index.yaml 的 12 个模块里。只认 _index.yaml 会漏掉全部 HIGH 层主体。
import fs from "fs/promises";
import path from "path";
import fg from "fast-glob";
import * as yaml from "js-yaml";
import { getKnowledgeDir } from "../paths.mjs";
import { globToRegExp } from "../glob.mjs";

// scope 归一化：把「目录前缀」写法转成标准 glob。
// 例："internal/config/" → "internal/config/**"；"**" 原样返回；已含通配符的原样返回。
// 这是 §3.2 那个坑的唯一解——不改 globToRegExp 本身，因为它对真正的 glob 是对的。
export function normalizeScopePattern(pat) {
  const s = String(pat || "").trim();
  if (!s) return "";
  // 已是 glob（含 * ? [ {）时原样返回
  if (/[*?[{]/.test(s)) return s;
  // 有扩展名 → 精确文件（如 internal/api/handlers_frp.go），原样返回
  if (path.extname(s)) return s;
  // 目录前缀（以 / 结尾）→ 补 ** 让它能匹配目录下的文件。
  // 这是本模块最关键的修正：globToRegExp("internal/config/") 对
  // internal/config/config.go 返回 false，而 12 个模块的 scope 全部是这种写法。
  if (s.endsWith("/")) return s + "**";
  // 无扩展名、无尾斜杠：可能是根目录文件（Makefile、Dockerfile），也可能是目录名。
  // 这里只返回它本身；"它下面的文件"由 scopeVariants 补一个候选。
  return s;
}

// 一个 scope 写法可能对应多个候选 glob（上面的「根目录文件 or 目录名」二义性）。
// 单独抽出来而不是在 normalizeScopePattern 里拼花括号——globToRegExp 不支持
// {a,b} 展开（实测："{Makefile,Makefile/**}" 对 "Makefile" 返回 false）。
function scopeVariants(pat) {
  const s = String(pat || "").trim();
  if (!s) return [];
  const primary = normalizeScopePattern(s);
  if (!primary) return [];
  // 无通配符、无扩展名、无尾斜杠时才需要额外试「目录下所有文件」
  if (/[*?[{]/.test(s) || path.extname(s) || s.endsWith("/")) return [primary];
  return [primary, primary + "/**"];
}

// scope 匹配：任一条归一化后命中即算命中。
// 单独抽出来是为了让「全域 scope」能被调用方识别（score 降权在 candidates 层做）。
export function matchScope(scopePatterns, filePath) {
  if (!Array.isArray(scopePatterns) || scopePatterns.length === 0) return false;
  const f = String(filePath || "").replace(/^.\//, "").replace(/\\/g, "/");
  if (!f) return false;
  return scopePatterns.some((pat) =>
    scopeVariants(pat).some((glob) => {
      try {
        return globToRegExp(glob).test(f);
      } catch (e) {
        // 非法 glob 不抛错，当作不命中——模块表是辅助信息，不该让检索整体失败
        return false;
      }
    })
  );
}

// 读一个 _module.yaml，字段不全时用 _index.yaml 的值兜底
async function readModuleYaml(absPath) {
  try {
    const doc = yaml.load(await fs.readFile(absPath, "utf8")) || {};
    return {
      title: String(doc.title || ""),
      scope: (doc.scope || []).map(String),
      sourceFiles: (doc.source_files || []).map(String),
      dependsOn: (doc.depends_on || []).map(String),
      relatedTo: (doc.related_to || []).map(String),
    };
  } catch (e) {
    return null;
  }
}

function emptyModule() {
  return { title: "", scope: [], sourceFiles: [], dependsOn: [], relatedTo: [], implicit: false };
}

// 加载模块表：_index.yaml 的 modules ∪ 卡片目录集合
// 后者补进来的标记 implicit: true（无 depends_on、无 scope，只能靠产物路径反推命中）
export async function loadModuleIndex(targetPath, { language = "zh" } = {}) {
  const knowledgeDir = getKnowledgeDir(targetPath, language);
  const indexPath = path.join(knowledgeDir, "_index.yaml");

  let doc;
  try {
    doc = yaml.load(await fs.readFile(indexPath, "utf8")) || {};
  } catch (e) {
    // 索引不存在时不是致命错误：卡片目录本身还能提供隐式模块。
    // 但要如实告诉调用方「显式模块表不可用」，否则模块导航会静默退化为空。
    doc = null;
  }

  const modules = new Map();
  if (doc && doc.modules && typeof doc.modules === "object") {
    for (const [key, v] of Object.entries(doc.modules)) {
      if (!key) continue; // 根模块 '' 不是可导航的业务模块，跳过
      modules.set(key, {
        title: String((v && v.title) || key),
        scope: ((v && v.scope) || []).map(String),
        sourceFiles: ((v && v.source_files) || []).map(String),
        dependsOn: ((v && v.depends_on) || []).map(String),
        relatedTo: ((v && v.related_to) || []).map(String),
        implicit: false,
      });
    }
  }

  // 用 _module.yaml 补全显式模块的字段（_index.yaml 里这些字段常为空数组）
  for (const [key, mod] of modules) {
    const extra = await readModuleYaml(path.join(knowledgeDir, key, "_module.yaml"));
    if (!extra) continue;
    if (!mod.title) mod.title = extra.title;
    if (mod.scope.length === 0) mod.scope = extra.scope;
    if (mod.sourceFiles.length === 0) mod.sourceFiles = extra.sourceFiles;
    if (mod.dependsOn.length === 0) mod.dependsOn = extra.dependsOn;
    if (mod.relatedTo.length === 0) mod.relatedTo = extra.relatedTo;
  }

  // 隐式模块：卡片目录里存在、但 _index.yaml 没有的目录
  // 实测缺的是「横切主题」——6 张卡含 3 张 HIGH，漏掉它等于漏掉 HIGH 层主体
  let dirs = [];
  try {
    dirs = await fg("*", { cwd: knowledgeDir, onlyDirectories: true, unique: true });
  } catch (e) {
    dirs = [];
  }
  for (const dir of dirs) {
    if (modules.has(dir)) continue;
    modules.set(dir, { ...emptyModule(), title: dir, implicit: true });
  }

  return {
    ok: true,
    modules,
    // 显式模块表是否可用：false 表示 _index.yaml 读不到，只有隐式模块
    hasExplicitIndex: doc !== null,
  };
}
