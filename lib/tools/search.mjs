// lib/tools/search.mjs —— 检索与图谱工具：读知识页、混合检索、重建索引、图谱查询
import { ctx } from "./context.mjs";
import { search as vectorSearch, ensureFresh as vectorEnsureFresh, indexPath as vectorIndexPath } from "../../vector.js";
import { verifyIndex as vectorVerify } from "../vector-verify.mjs";
import { safeReadUnder } from "../safe-path.mjs";
import { handlePrepare } from "./prepare.mjs";
import { detectDrift } from "../prepare/drift.mjs";
import { buildGraph, queryGraph } from "../../graph.js";
import { linkSearchHits } from "../search-graph.mjs";
import { preflight, delegationAdvice } from "../index-preflight.mjs";
import { heavyGate } from "../concurrency.mjs";

export async function handle(name, args) {
  const { fs, path, ok, fail, getRepowikiRoot, getContentDir, getKnowledgeDir, ensureDir, writeProtected, validateWikiDoc, validateCard } = ctx;


  if (name === "kb_read_knowledge") {
      const { targetPath, relPath } = args;
      // 统一以 wiki/ 为安全根：knowledge/ 与 zh|en/content/ 都在它下面，
      // 按前缀选多个根容易漏校验。路径参数一律按不可信输入处理，见 lib/safe-path.mjs。
      const wikiRoot = getRepowikiRoot(targetPath);
      const res = await safeReadUnder(wikiRoot, relPath);
      if (!res.ok) return fail(`读取知识失败[${res.code}]: ${res.message}`);
      return ok(JSON.stringify({ path: res.path, bytes: res.content.length, content: res.content }, null, 2));
    }

  if (name === "kb_prepare") return handlePrepare(args, { ok, fail });

  if (name === "kb_search") {
      const { targetPath, query, topN = 5, scope = "all", algorithm = "tfidf" } = args;
      // scope → 向量 kind：知识卡片与 Repo Wiki 在索引里同属 kind=wiki，knowledge 只是它的别名
      // （保留别名只为不破坏既有调用方，不是未接线的分支）。
      // 本函数只读索引、绝不触发刷新：新增或变更的文件必须先经 kb_index 或写入类工具进索引。
      const kind = scope === "all" ? null
        : scope === "memory" ? "memory"
        : scope === "source" ? "source"
        : "wiki";
      // algorithm 透传给向量层，未知值由 normalizeAlgorithm 回落 tfidf；
      // 不在这里校验——检索不该因为一个可选参数写错就整个失败
      const res = await vectorSearch(targetPath, query, { topN, kind, algorithm });
      // 漂移检测挂在这里，是因为检索是 agent 每问项目问题都会走的路。
      // 检测只读、失败静默（见 lib/prepare/drift.mjs 头注释）。
      const drift = await detectDrift(targetPath);
      // 失败可能是结构化错误（索引不存在 / 权限 / 结构不匹配），
      // 必须透出 code 与修复指引，而不是 "[object Object]"。
      if (!res.ok) {
        const err = typeof res.error === "string" ? { code: "search_failed", message: res.error } : res.error;
        const base = `检索失败[${err.code}]: ${err.message}`;
        // 底层文案一律是「请运行 kb_index 构建」，但知识库根本没建时那是错误的修复动作
        // （照做后索引建成却零命中）。这里用 drift 状态覆盖成正确的指引。
        if (drift && drift.status === "not_initialized") return fail(`${base}\n\n${drift.hint}`);
        return fail(drift && drift.hint ? `${base}\n\n${drift.hint}` : base);
      }
      // 成功路径：drift 只放摘要 + 可执行 hint，避免把全量源码清单塞进检索结果
      if (drift) {
        // 只透出摘要：uncoveredDirs 全量列出来会把检索结果挤成少数派。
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
          // repeated 必须透出：漏掉它会让「去重生效了」看起来像「没生效」
          repeated: drift.repeated === true,
        };
      }
      // 图谱联动：把「命中的文件」变成「命中的函数/接口 + 行号 + 谁在调它」。
      // 只在成功且有命中时做，失败一律静默——联动是增强，不能让检索本身变脆。
      if (res.ok && Array.isArray(res.hits) && res.hits.length) {
        try {
          const linked = await linkSearchHits(targetPath, query, res.hits.map((h) => h.path));
          if (linked) res.linked = linked;
        } catch (e) { /* 联动失败不影响检索结果 */ }
      }
      return ok(JSON.stringify(res, null, 2));
    }

  if (name === "kb_index") {
      const { targetPath, scope = "all", files = null, verify = false, confirm = false } = args;
      // verify：只读校验，绝不重建。索引操作不该散成两个入口，所以留在 kb_index。
      if (verify) {
        const v = await vectorVerify(targetPath);
        // 索引不存在/损坏时照原样透出结构化错误，不要伪装成「一致」
        if (!v.ok) return fail(JSON.stringify({ ok: false, verify: v }, null, 2));
        return ok(JSON.stringify({ ok: true, verify: v }, null, 2));
      }
      // 大活先问一句：全量建库 / 旧库按新标准复核，会把成百上千条塞进调用方上下文。
      // 这类活该派子代理做，主对话只收结论。判据是机械的（文件数 / 标准版本），
      // 不靠「感觉这次算不算大」；confirm:true 表示已经派好、直接干。
      // 只探测不执行，探测失败不挡路。
      if (!confirm && !Array.isArray(files)) {
        try {
          const pf = await preflight(targetPath, vectorIndexPath(targetPath));
          const advice = delegationAdvice(pf, targetPath);
          if (advice) return ok(JSON.stringify({ ok: false, delegated: true, preflight: pf, advice }, null, 2));
        } catch (e) { /* 探测失败按正常流程走，不能因此挡住建索引 */ }
      }
      // 按 scope 精确控制，各自只执行一次（chunks.path 唯一约束保证幂等）
      const doVec = scope === "all" || scope === "vector";
      const doGraph = scope === "all" || scope === "graph";
      // files：只重建点名文件的 chunk，其余原样不动（存储层本就幂等）。
      // force 在增量模式下的语义是「点名即重建」。
      const incremental = Array.isArray(files) && files.length > 0;
      // 整次索引动作进同一道闸门：与写入路径的刷新排队，多个重活不叠加
      const { v, g, doGraphNow } = await heavyGate(targetPath)(async () => {
        const vec = doVec
          ? await vectorEnsureFresh(targetPath, incremental ? { files, force: true } : { force: true })
          : { ok: true, skipped: true };
        // 图谱无法按文件增量（两遍处理依赖全量，见 lib/graph/build.mjs），
        // 只有显式 scope=graph 才重建，避免一次增量索引顺手做 O(全仓) 建图。
        const graphNow = incremental ? scope === "graph" : doGraph;
        return { v: vec, g: graphNow ? await buildGraph(targetPath) : null, doGraphNow: graphNow };
      });
      const out = { vector: v, graph: g ? { nodes: g.nodes, edges: g.edges } : null };
      if (incremental) {
        out.mode = "incremental";
        out.graphRebuilt = doGraphNow;
      }
      return ok(JSON.stringify(out, null, 2));
    }

  if (name === "kb_graph_query") {
      const { targetPath, node = null, kind = null, depth = 1, mode = null, maxHops = 5 } = args;
      const res = await queryGraph(targetPath, { node, kind, depth, mode, maxHops });
      if (!res.ok) return fail(res.error);
      return ok(JSON.stringify(res, null, 2));
    }
  return null;
}
