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
      // 快照读取：区分「文件不存在」（真首轮）与「文件损坏」（必须报告）。
      // 早期实现把两者都吞成 {}，损坏时静默退化成「首轮建基线」——
      // 用户会以为一切正常，而所有历史变更记录已经丢了。
      let oldSnap = {};
      let snapshotCorrupt = null;
      try {
        const raw = await fs.readFile(snapPath, "utf8");
        try { oldSnap = JSON.parse(raw) || {}; } catch (e) {
          snapshotCorrupt = "快照 JSON 解析失败：" + e.message + "（已重建基线，历史变更记录不可恢复）";
        }
      } catch (e) {
        if (e.code !== "ENOENT") snapshotCorrupt = "快照读取失败：" + e.message;
      }
      const isFirst = Object.keys(oldSnap).length === 0;
      const newSnap = await buildSnapshot(targetPath, null, oldSnap);
      if (isFirst) {
        // 首轮全量算内容 hash，后续检测具备内容级复核（排除 touch 误报、捕获同 size 修改）
        await hashAll(newSnap, targetPath);
      }
      // 先比较（compareSnapshots 会为变更文件补算 hash 写回 newSnap）
      const diff = isFirst ? null : await compareSnapshots(oldSnap, newSnap, targetPath);
      // 顺序至关重要：必须先确认索引能跟上，再推进快照。
      // 早期实现先写快照、后 autoRefresh，而 autoRefresh 在 5 秒限频内会静默跳过——
      // 结果是快照前进了、索引没更新、下次检测显示「无变更」→ 那批变更永久丢失且无法发现。
      // 现在的顺序：有变更时先 force 刷新索引，只有刷新成功（或无需刷新）才落盘快照。
      // 必须包含 added：新建模块/新建测试是最常见的开发动作，
      // 漏掉它 = 新增文件永远进不了索引，而快照已记录 → 永久静默丢失（与 P0-1 同一模式）。
      const hasDiffEarly = !isFirst
        && (diff.changed.length > 0 || diff.added.length > 0 || diff.removed.length > 0);
      let refreshResult = { synced: true, skipped: false };
      if (hasDiffEarly) refreshResult = await autoRefresh(targetPath, { force: true });
      if (hasDiffEarly && !refreshResult.synced) {
        // 索引没跟上 → 绝不推进快照，让下次调用还能检测到同一批变更
        return fail(JSON.stringify({
          error: "索引刷新失败，快照未推进（下次调用会重新检测到这批变更）",
          detail: refreshResult.error || (refreshResult.skipped ? "刷新被限频跳过" : "未知原因"),
          changed: diff.changed.length, added: diff.added.length, removed: diff.removed.length,
          recovery: "请检查数据库可用性后重试，或运行 kb_index 全量重建",
        }, null, 2));
      }
      // 快照原子写：tmp + rename。裸 writeFile 中途失败会留下半个 JSON，
      // 下次 JSON.parse 失败被 catch 成 {} → 静默退化成「首轮建基线」，变更历史全部丢失。
      const tmpSnap = snapPath + ".tmp";
      await ensureDir(path.dirname(snapPath));
      await fs.writeFile(tmpSnap, JSON.stringify(newSnap, null, 0), "utf8");
      await fs.rename(tmpSnap, snapPath);
      if (isFirst) {
        // 首轮仅建基线（含内容 hash），尚无历史可比对，不触发索引刷新（indexSynced=false）
        const firstOut = { first: true, indexed: Object.keys(newSnap).length, indexSynced: false, message: "已建立基线快照（含内容 hash），下次调用开始检测变更；首轮基线无变更可检，未触发索引刷新" };
        // 快照损坏走的正是这条路径（损坏 → 退化成首轮），警告必须在这里附加，
        // 否则 snapshotCorrupt 写对了却对调用方完全不可见，等于没修。
        if (snapshotCorrupt) { firstOut.snapshotCorrupt = true; firstOut.warning = snapshotCorrupt; }
        return ok(JSON.stringify(firstOut, null, 2));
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
      const hasDiff = diff.changed.length > 0 || diff.added.length > 0 || diff.removed.length > 0;
      // 索引已在推进快照前强制刷新过（见上方顺序说明），这里只回报结果
      const indexSynced = hasDiff ? refreshResult.synced : false;
      const msg = hasDiff
        ? "已按快照检测结果触发索引刷新（向量/图谱以检测结果为准同步更新）"
        : "无变更无需刷新";
      const out = { first: false, total, changed, added, removed, affected, indexSynced, message: msg };
      // 快照损坏必须让调用方看到，不能混在正常返回里
      if (snapshotCorrupt) { out.snapshotCorrupt = true; out.warning = snapshotCorrupt; }
      return ok(JSON.stringify(out, null, 2));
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
