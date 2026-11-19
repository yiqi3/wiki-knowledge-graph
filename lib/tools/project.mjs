// lib/tools/project.mjs —— 工程级工具：扫描源码树、变更检测、知识库页面/卡片/索引写入
//
// 归组依据：全部围绕"把代码变成知识库产物"这一件事，共用写入设施与校验器。
import { ctx } from "./context.mjs";
import { writeProtected, validateWikiDoc, validateCard } from "../write.mjs";
import { buildSnapshot, hashAll, compareSnapshots } from "../snapshot.mjs";
import { buildSourceMap, mapAffected } from "../products.mjs";
import { globToRegExp } from "../glob.mjs";

export async function handle(name, args) {
  const { fs, path, fg, yaml, ok, fail, autoRefresh, ignoreGlobs, getRepowikiRoot, getContentDir, getKnowledgeDir, getSnapshotPath, ensureDir, writeProtected, validateWikiDoc, validateCard } = ctx;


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

  if (name === "kb_check_changes") {
      const { targetPath, scope } = args;
      const snapPath = getSnapshotPath(targetPath);
      // 基线始终全量保存：scope 只作检测结果的视角过滤，绝不参与快照写入（否则会污染基线，导致下次全量比对时误报 added）
      let oldSnap = {};
      try { oldSnap = JSON.parse(await fs.readFile(snapPath, "utf8")); } catch (e) { }
      const isFirst = Object.keys(oldSnap).length === 0;
      const newSnap = await buildSnapshot(targetPath, null, oldSnap);
      if (isFirst) {
        // 首轮全量算内容 hash，后续检测具备内容级复核（排除 touch 误报、捕获同 size 修改）
        await hashAll(newSnap, targetPath);
      }
      // 先比较（compareSnapshots 会为变更文件补算 hash 写回 newSnap），再写盘，保证 hash 落盘
      const diff = isFirst ? null : await compareSnapshots(oldSnap, newSnap, targetPath);
      await ensureDir(path.dirname(snapPath));
      await fs.writeFile(snapPath, JSON.stringify(newSnap, null, 0), "utf8");
      if (isFirst) {
        // 首轮仅建基线（含内容 hash），尚无历史可比对，不触发索引刷新（indexSynced=false）
        return ok(JSON.stringify({ first: true, indexed: Object.keys(newSnap).length, indexSynced: false, message: "已建立基线快照（含内容 hash），下次调用开始检测变更；首轮基线无变更可检，未触发索引刷新" }, null, 2));
      }
      const inScope = scope && scope.length
        ? (f) => scope.some((s) => globToRegExp(s).test(f))
        : () => true;
      const changed = diff.changed.filter(inScope);
      const added = diff.added.filter(inScope);
      const removed = diff.removed.filter(inScope);
      const total = changed.length + added.length + removed.length;
      // 反向映射：变更的源码文件 → 受影响的知识产物（卡片/页面），供增量更新精确定位修改点
      const srcMap = await buildSourceMap(targetPath);
      const affected = {
        changed: mapAffected(changed, srcMap),
        added: mapAffected(added, srcMap),
        removed: mapAffected(removed, srcMap),
      };
      // ---- 索引联动（需求 #11：快照与向量/图谱索引各自独立维护可能不一致）----
      // 单一变更检测源 = 快照（hash/mtime 复核）；向量/图谱索引刷新以本次检测结果为准：
      // 非首轮且检测到真实变更（changed 或 removed 非空，按全量 diff 判定，scope 仅影响返回视角）时，
      // 直接调用 autoRefresh 让索引同步刷新（pipeline.refresh 限频合并天然防抖，重复调用自动合并）。
      // 极端不一致（内容变了但 mtime/size 未变，快照复核感知不到）由 kb_index 全量重建兜底。
      const hasDiff = diff.changed.length > 0 || diff.removed.length > 0;
      let indexSynced = false;
      if (hasDiff) indexSynced = await autoRefresh(targetPath);
      const msg = hasDiff
        ? (indexSynced ? "已按快照检测结果触发索引刷新（向量/图谱以检测结果为准同步更新）" : "检测到变更但索引刷新失败，请用 kb_index 全量重建兜底")
        : "无变更无需刷新";
      return ok(JSON.stringify({ first: false, total, changed, added, removed, affected, indexSynced, message: msg }, null, 2));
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
      await autoRefresh(targetPath);
      return ok(`✅ 已写入 ${filePath}（${stats.chars} 字符，cite ${stats.cited} 文件，${stats.mermaid} 图）`);
    }

  if (name === "kb_write_card") {
      const { targetPath, cardPath, content, language = "zh" } = args;
      const { errors, stats } = validateCard(content);
      if (errors.length > 0) return fail(`[卡片校验不通过] ${errors.join("\n")}`);
      const safe = cardPath.replace(/^\/+/, "");
      const filePath = path.join(getKnowledgeDir(targetPath, language), safe);
      const res = await writeProtected(filePath, content);
      await autoRefresh(targetPath);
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
      await autoRefresh(targetPath);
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
      await autoRefresh(targetPath);
      return ok(`✅ _index.yaml 已写入 ${filePath}`);
    }
  return null;
}
