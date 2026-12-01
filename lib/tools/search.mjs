// lib/tools/search.mjs —— 检索与图谱工具：读知识页、混合检索、重建索引、图谱查询
import { ctx } from "./context.mjs";
import { search as vectorSearch, ensureFresh as vectorEnsureFresh } from "../../vector.js";
import { verifyIndex as vectorVerify } from "../vector-verify.mjs";
import { safeReadUnder } from "../safe-path.mjs";
import { handlePrepare } from "./prepare.mjs";
import { detectDrift } from "../prepare/drift.mjs";
import { buildGraph, queryGraph } from "../../graph.js";

export async function handle(name, args) {
  const { fs, path, ok, fail, getRepowikiRoot, getContentDir, getKnowledgeDir, ensureDir, writeProtected, validateWikiDoc, validateCard } = ctx;


  if (name === "kb_read_knowledge") {
      const { targetPath, relPath } = args;
      // 统一以 wiki/ 为安全根：knowledge/ 与 zh|en/content/ 都在它下面，
      // 用一个根做校验比"按前缀选两个根"更不容易漏校验（旧实现就是漏的）。
      // 路径参数一律按不可信输入处理，见 lib/safe-path.mjs 的五层校验。
      const wikiRoot = getRepowikiRoot(targetPath);
      const res = await safeReadUnder(wikiRoot, relPath);
      if (!res.ok) return fail(`读取知识失败[${res.code}]: ${res.message}`);
      return ok(JSON.stringify({ path: res.path, bytes: res.content.length, content: res.content }, null, 2));
    }

  if (name === "kb_prepare") return handlePrepare(args, { ok, fail });

  if (name === "kb_search") {
      const { targetPath, query, topN = 5, scope = "all", algorithm = "tfidf" } = args;
      // scope → 向量 kind：wiki/knowledge 在索引里同属 kind=wiki（知识卡片位于 wiki/knowledge/**），memory/source 各自对应。
      // 也就是说 knowledge 只是 wiki 的别名，不构成独立范围——保留它只为不破坏既有调用方
      // （schema 描述已注明等价），不是遗留未接线的分支。
      // 另一条边界：本函数只读索引，绝不触发刷新。新增/变更的文件必须先由 kb_index
      // 或写入类工具进索引，检索才可能命中（见 lib/tools/schema-search.mjs 的 kb_index 描述）。
      const kind = scope === "all" ? null
        : scope === "memory" ? "memory"
        : scope === "source" ? "source"
        : "wiki";
      // algorithm 透传给向量层；未知值由 vector-rank 的 normalizeAlgorithm 回落 tfidf，
      // 不在这里校验——检索不该因为一个可选参数写错就整个失败
      const res = await vectorSearch(targetPath, query, { topN, kind, algorithm });
      // 漂移检测：检索是 agent 每问项目问题都会走的路，把「知识库该更新了」挂在这里，
      // 才能保证它一定会看到。检测只读、失败静默（见 lib/prepare/drift.mjs 头注释）。
      const drift = await detectDrift(targetPath);
      // 检索失败可能是结构化错误（索引不存在 / 权限 / 结构不匹配），
      // 要让用户看到具体 code 与修复指引，而不是 "[object Object]"。
      if (!res.ok) {
        const err = typeof res.error === "string" ? { code: "search_failed", message: res.error } : res.error;
        const base = `检索失败[${err.code}]: ${err.message}`;
        // 关键修正：索引不存在时，底层文案一律是「请运行 kb_index 构建」，
        // 但知识库根本没建时这是个**错误的修复动作**——实测照做后 kb_index 成功
        // （added:3），再检索却只有 total:1 且零命中，agent 会误以为「库建好了只是没内容」。
        // 这里用 drift 状态覆盖成正确的指引。
        if (drift && drift.status === "not_initialized") return fail(`${base}\n\n${drift.hint}`);
        return fail(drift && drift.hint ? `${base}\n\n${drift.hint}` : base);
      }
      // 成功路径：drift 只放摘要 + 可执行 hint，避免把全量源码清单塞进检索结果
      if (drift) {
        // 只透出摘要：uncoveredDirs 是「按目录的补卡清单」，全量列出来会把
        // 检索结果挤成少数派（实测 drift 占返回体 54%，hits 仅 6%）。
        // 完整清单在 kb_prepare 的 drift 里，需要时走那边。
        res.drift = {
          status: drift.status,
          coverage: drift.coverage,
          changes: drift.changes,
          affectedProducts: drift.affectedProducts,
          uncoveredTotal: drift.uncoveredTotal,
          // 只留前 3 个目录：够 agent 判断「该往哪补」，又不至于吃掉上下文
          uncoveredDirs: (drift.uncoveredDirs || []).slice(0, 3),
          hint: drift.hint,
          // repeated 必须透出：调用方据此知道这是重复提示（已精简），
          // 漏掉它会让「去重生效了」看起来像「没生效」——实测踩过。
          repeated: drift.repeated === true,
        };
      }
      return ok(JSON.stringify(res, null, 2));
    }

  if (name === "kb_index") {
      const { targetPath, scope = "all", files = null, verify = false } = args;
      // verify：只读校验，绝不重建。校验对象就是索引本身，所以留在 kb_index 这个唯一入口，
      // 不为它新开工具（审计 §5.2 的判断：索引操作不该散成两个入口）。
      if (verify) {
        const v = await vectorVerify(targetPath);
        // 索引不存在/损坏时 verifyIndex 返回结构化错误，照原样透出，不要伪装成「一致」
        if (!v.ok) return fail(JSON.stringify({ ok: false, verify: v }, null, 2));
        return ok(JSON.stringify({ ok: true, verify: v }, null, 2));
      }
      // 按 scope 精确控制，各自只执行一次（chunks.path 唯一约束保证幂等）
      const doVec = scope === "all" || scope === "vector";
      const doGraph = scope === "all" || scope === "graph";
      // files：增量重建。只重建点名文件的 chunk，其余 chunk 原样不动（存储层本就幂等）。
      // 传 files 时不 force 全量：force 在增量模式下的语义变成「点名即重建」。
      const incremental = Array.isArray(files) && files.length > 0;
      const v = doVec
        ? await vectorEnsureFresh(targetPath, incremental ? { files, force: true } : { force: true })
        : { ok: true, skipped: true };
      // 增量模式下图谱无法按文件增量（两遍处理的语义依赖全量，见 lib/graph/build.mjs 的取舍），
      // 只有显式 scope=graph 才重建，避免一次增量索引顺手做 O(全仓) 建图。
      const doGraphNow = incremental ? scope === "graph" : doGraph;
      const g = doGraphNow ? await buildGraph(targetPath) : null;
      const out = { vector: v, graph: g ? { nodes: g.nodes, edges: g.edges } : null };
      if (incremental) {
        out.mode = "incremental";
        out.graphRebuilt = doGraphNow;
      }
      return ok(JSON.stringify(out, null, 2));
    }

  if (name === "kb_graph_query") {
      const { targetPath, node = null, kind = null, depth = 1 } = args;
      const res = await queryGraph(targetPath, { node, kind, depth });
      if (!res.ok) return fail(res.error);
      return ok(JSON.stringify(res, null, 2));
    }
  return null;
}
