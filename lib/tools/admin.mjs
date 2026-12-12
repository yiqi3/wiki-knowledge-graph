// lib/tools/admin.mjs —— 维护类工具：知识清理、版本回滚、统计视图、初始化探测
import { ctx } from "./context.mjs";
import { scanProducts, collectSourceFiles, collectCoverageFiles, buildSourceMap, mapAffected, isShellProduct } from "../products.mjs";
import { buildSnapshot, hashAll, compareSnapshots } from "../snapshot.mjs";
import { DatabaseSync } from "node:sqlite";
import { installHooks, hookStatus } from "../../bin/git-hook.mjs";
import { graphDbPath } from "../../graph.js";
import { indexPath as vectorIndexPath } from "../../vector.js";
import { openDbReadOnly } from "../vector-db.mjs";
import { GLOBAL_MEMORY_DIR } from "../memory.mjs";

export async function handle(name, args) {
  // autoRefresh / refreshAfterWrite 必须解构进来：kb_rollback 与 kb_cleanup 都在用，
  // 漏掉会让这两个工具一调用就抛 ReferenceError。
  const { fs, path, fg, ok, fail, autoRefresh, refreshAfterWrite, toRel, getRepowikiRoot, getKnowledgeDir, getMemoryDir, ensureDir, writeProtected, validateWikiDoc, validateCard } = ctx;


  if (name === "kb_cleanup") {
      const { targetPath, dryRun = true } = args;
      const products = await scanProducts(targetPath);
      const srcFiles = new Set(await collectSourceFiles(targetPath));
      const exists = (ref) => srcFiles.has(ref) || [...srcFiles].some((f) => f.endsWith("/" + ref));
      const candidates = [];
      for (const p of products) {
        // 空壳判据统一在 products.isShellProduct（kb_prepare 的 stale 判定也用它）
        if (isShellProduct(p.refs, exists)) candidates.push({ product: p.product, refs: p.refs });
      }
      const moved = [];
      if (!dryRun && candidates.length > 0) {
        const trashDir = path.join(getRepowikiRoot(targetPath), ".meta", "trash", new Date().toISOString().slice(0, 10));
        for (const c of candidates) {
          const abs = path.join(path.join(targetPath, "wiki"), c.product);
          try {
            await ensureDir(trashDir);
            const dest = path.join(trashDir, path.basename(c.product));
            await fs.rename(abs, dest);
            moved.push({ product: c.product, archived: path.relative(targetPath, dest) });
          } catch (e) { /* 单个失败不影响其余 */ }
        }
        // 归档是把文件移出 wiki/，索引侧要按「这些路径已消失」处理，
        // 所以显式点名它们（增量模式据此删 chunk），而不是全量重建。
        // product 是相对 wiki/ 的路径，索引里的 key 带 wiki/ 前缀。
        await refreshAfterWrite(targetPath, { files: candidates.map((c) => "wiki/" + c.product) });
      }
      return ok(JSON.stringify({ ok: true, dryRun, total: products.length, candidates, archived: moved.length, moved }, null, 2));
    }

  if (name === "kb_rollback") {
      const { targetPath, relPath = null } = args;
      if (!relPath) {
        const backups = await fg(["wiki/**/*.bak"], { cwd: targetPath, onlyFiles: true, dot: true, unique: true });
        return ok(JSON.stringify({ ok: true, total: backups.length, backups }, null, 2));
      }
      const abs = path.join(path.join(targetPath, "wiki"), relPath.replace(/^\/+/, ""));
      const bak = abs + ".bak";
      let content;
      try { content = await fs.readFile(bak, "utf8"); } catch (e) {
        return fail(`恢复失败：${e.message}（无 .bak 备份？）`);
      }
      await writeProtected(abs, content);
      await refreshAfterWrite(targetPath, { files: [toRel(targetPath, abs)] });
      return ok(`✅ 已从备份恢复 ${relPath}（恢复前版本已存为 .bak）`);
    }

  if (name === "kb_stats") {
      const { targetPath } = args;
      const wikiRoot = path.join(targetPath, "wiki");
      const pages = await fg(["zh/content/**/*.md", "en/content/**/*.md"], { cwd: wikiRoot, onlyFiles: true, unique: true });
      const cards = await fg(["knowledge/**/*.md"], { cwd: wikiRoot, onlyFiles: true, unique: true });
      const secCount = async (p) => { try { return (await fs.readFile(p, "utf8")).split("\n").filter((l) => l.startsWith("## ")).length; } catch (e) { return 0; } };
      const [memProject, memGlobal] = await Promise.all([
        secCount(path.join(wikiRoot, "memory", "PROJECT.md")),
        secCount(path.join(GLOBAL_MEMORY_DIR, "GLOBAL.md")),
      ]);
      // 统计是纯读操作：向量库走 openDbReadOnly（绝不建表/去重/建索引），
      // 图谱库用 readOnly 打开，避免统计顺带写库。
      let chunks = 0, nodes = 0, edges = 0;
      try {
        const v = openDbReadOnly(vectorIndexPath(targetPath));
        if (v.ok) {
          chunks = v.db.prepare("SELECT COUNT(*) c FROM chunks").get().c;
          v.db.close();
        }
      } catch (e) { /* 索引未构建或结构不符：统计降级为 0，不阻断其余字段 */ }
      try {
        const gdb = new DatabaseSync(await graphDbPath(targetPath), { readOnly: true });
        nodes = gdb.prepare("SELECT COUNT(*) c FROM nodes").get().c;
        edges = gdb.prepare("SELECT COUNT(*) c FROM edges").get().c;
        gdb.close();
      } catch (e) { /* 图谱未构建 */ }
      // 源码覆盖率：被知识产物引用的源码文件比例。
      // 分母必须用 collectCoverageFiles（排除 test/）——测试不要求建卡，
      // 算进分母会把「测试没建卡」显示成「知识库缺口」，与 Web UI / drift 口径打架。
      const srcFiles = await collectCoverageFiles(targetPath);
      const srcMap = await buildSourceMap(targetPath);
      const referenced = new Set();
      for (const [ref] of srcMap) {
        for (const sf of srcFiles) if (sf === ref || sf.endsWith("/" + ref)) { referenced.add(sf); break; }
      }
      const cov = srcFiles.length ? (referenced.size / srcFiles.length) * 100 : 0;
      return ok(JSON.stringify({
        ok: true,
        wiki: { pages: pages.length, cards: cards.length, memory: { project: memProject, global: memGlobal } },
        index: { chunks, graph: { nodes, edges } },
        source: { total: srcFiles.length, referenced: referenced.size, coverage: cov.toFixed(1) + "%" },
      }, null, 2));
    }

  if (name === "kb_init") {
      const { targetPath } = args;
      const indexExists = await fs.access(path.join(getKnowledgeDir(targetPath), "_index.yaml")).then(() => true).catch(() => false);
      if (!indexExists) {
        return ok(JSON.stringify({
          status: "not_initialized",
          message: "知识库不存在，请调用 kb_scan_project + kb_check_changes 建立基线，然后按 SKILL.md 流程生成。",
          next_steps: [
            "1. kb_scan_project targetPath=" + targetPath,
            "2. kb_check_changes targetPath=" + targetPath + " (首次会建立基线快照)",
            "3. 通读 README、config、入口文件理解架构",
            "4. 按模块生成知识卡片 (kb_write_card + kb_write_module_yaml)",
            "5. 生成 Repo Wiki (kb_write_wiki)",
            "6. 生成 _index.yaml (kb_write_index_yaml)"
          ]
        }, null, 2));
      }
      // 知识库已存在，返回统计。
      // 本文件未从 ctx 解构 getSnapshotPath，不要在这里引用它（否则直接抛 ReferenceError）
      let cardCount = 0, moduleCount = 0;
      try {
        const files = await fg("**/*.md", { cwd: path.join(targetPath, "wiki", "knowledge"), onlyFiles: true });
        cardCount = files.length;
        const modules = await fg("**/_module.yaml", { cwd: path.join(targetPath, "wiki", "knowledge"), onlyFiles: true });
        moduleCount = modules.length;
      } catch (e) { }

      // 自动装 git hook：知识库建好之后，「提交后自动同步」本就该是默认行为，
      // 让用户再记一条 wiki hook install 是多余的一步。
      // 装不上不影响本工具（可能不是 git 仓库、或 hooks 目录不可写），如实报告即可。
      let hook = null;
      try {
        const st = hookStatus(targetPath);
        if (st.ok && st.hooks.every((h) => h.installed)) hook = { installed: true, alreadyOn: true };
        else {
          const r = installHooks(targetPath);
          hook = r.ok ? { installed: true, alreadyOn: false, hooks: r.installed } : { installed: false, error: r.error };
        }
      } catch (e) {
        hook = { installed: false, error: e.message };
      }

      return ok(JSON.stringify({
        status: "initialized",
        cards: cardCount,
        modules: moduleCount,
        gitHook: hook,
        message: "知识库已存在，可使用 kb_check_changes 检测变更并增量更新。"
          + (hook?.installed ? "（已自动挂上提交后同步）" : ""),
      }, null, 2));
    }
  return null;
}
