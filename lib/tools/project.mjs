// lib/tools/project.mjs —— 工程级工具：扫描源码树、知识库页面/卡片/索引写入
// 变更检测实现在 changes.mjs，这里转派一次以保持既有 import 入口不变
// 本模块共用写入设施与校验器，不自行拼路径
import { ctx } from "./context.mjs";
import { handle as handleChanges } from "./changes.mjs";

export async function handle(name, args) {
  const { fs, path, fg, yaml, ok, fail, autoRefresh, refreshAfterWrite, toRel, ignoreGlobs, getRepowikiRoot, getContentDir, getKnowledgeDir, ensureDir, writeProtected, validateWikiDoc, validateCard } = ctx;

  // 变更检测转派（拆文件后仍从本模块可达，向后兼容既有 import）
  const changes = await handleChanges(name, args);
  if (changes) return changes;

  if (name === "kb_scan_project") {
      const { targetPath, include, exclude } = args;
      const files = await fg(include && include.length ? include : ["**/*"], {
        cwd: targetPath,
        ignore: ignoreGlobs(["**/.git/**"].concat(exclude || [])),
        onlyFiles: true,
        dot: true,
        unique: true,
      });
      return ok(JSON.stringify({ count: files.length, files }, null, 2));
    }

  if (name === "kb_write_wiki") {
      const { targetPath, pagePath, content, language = "zh", strict = true } = args;
      const { errors, stats } = validateWikiDoc(content);
      if (strict && errors.length > 0) {
        return fail(`[质量校验不通过] ${errors.length} 项：\n${errors.map((e, i) => `  ${i + 1}. ${e}`).join("\n")}\n\n请补齐后重新提交。\n当前统计: ${JSON.stringify(stats)}`);
      }
      const safe = pagePath.replace(/^\/+/, "");
      const filePath = safe.startsWith(language + "/content/") ? path.join(getRepowikiRoot(targetPath), safe) : path.join(getContentDir(targetPath, language), safe);
      const res = await writeProtected(filePath, content);
      await refreshAfterWrite(targetPath, { files: [toRel(targetPath, filePath)] });
      return ok(`✅ 已写入 ${filePath}（${stats.chars} 字符，cite ${stats.cited} 文件，${stats.mermaid} 图）`);
    }

  if (name === "kb_write_card") {
      const { targetPath, cardPath, content, language = "zh" } = args;
      const { errors, stats } = validateCard(content);
      if (errors.length > 0) return fail(`[卡片校验不通过] ${errors.join("\n")}`);
      const safe = cardPath.replace(/^\/+/, "");
      const filePath = path.join(getKnowledgeDir(targetPath, language), safe);
      const res = await writeProtected(filePath, content);
      await refreshAfterWrite(targetPath, { files: [toRel(targetPath, filePath)] });
      return ok(`✅ 卡片已写入 ${filePath}（${stats.chars} 字符）`);
    }

  if (name === "kb_write_module_yaml") {
      const { targetPath, modulePath, data, language = "zh" } = args;
      const safe = modulePath.replace(/^\/+/, "");
      const doc = {
        schema_version: 1,
        module_path: data.module_path || safe.replace(/\//g, "."),
        title: data.title || safe,
        scope: data.scope || [],
        source_files: data.source_files || [],
        depends_on: data.depends_on || [],
        related_to: data.related_to || [],
      };
      const filePath = path.join(getKnowledgeDir(targetPath, language), safe, "_module.yaml");
      await writeProtected(filePath, yaml.dump(doc, { indent: 4, lineWidth: -1 }));
      await refreshAfterWrite(targetPath, { files: [toRel(targetPath, filePath)] });
      return ok(`✅ _module.yaml 已写入 ${filePath}`);
    }

  if (name === "kb_write_index_yaml") {
      const { targetPath, modules, branch = "", language = "zh" } = args;
      const doc = {
        schema_version: 1,
        locale: language === "en" ? "en-US" : "zh-CN",
        branch,
        nodes_managed: true,
        exported_at: new Date().toISOString().replace("T", " ").slice(0, 19) + "Z",
        modules,
      };
      const filePath = path.join(getKnowledgeDir(targetPath, language), "_index.yaml");
      await writeProtected(filePath, yaml.dump(doc, { indent: 4, lineWidth: -1 }));
      await refreshAfterWrite(targetPath, { files: [toRel(targetPath, filePath)] });
      return ok(`✅ _index.yaml 已写入 ${filePath}`);
    }
  return null;
}
