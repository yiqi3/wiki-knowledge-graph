// lib/tools/search.mjs —— 检索与图谱工具：读知识页、混合检索、重建索引、图谱查询
import { ctx } from "./context.mjs";
import { search as vectorSearch, ensureFresh as vectorEnsureFresh } from "../../vector.js";
import { safeReadUnder } from "../safe-path.mjs";
import { handlePrepare } from "./prepare.mjs";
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
      const { targetPath, query, topN = 5, scope = "all" } = args;
      // scope → 向量 kind：wiki/knowledge 在索引里同属 kind=wiki（知识卡片位于 wiki/knowledge/**），memory/source 各自对应
      const kind = scope === "all" ? null
        : scope === "memory" ? "memory"
        : scope === "source" ? "source"
        : "wiki";
      const res = await vectorSearch(targetPath, query, { topN, kind });
      // 检索失败可能是结构化错误（索引不存在 / 权限 / 结构不匹配），
      // 要让用户看到具体 code 与修复指引，而不是 "[object Object]"。
      if (!res.ok) {
        const err = typeof res.error === "string" ? { code: "search_failed", message: res.error } : res.error;
        return fail(`检索失败[${err.code}]: ${err.message}`);
      }
      return ok(JSON.stringify(res, null, 2));
    }

  if (name === "kb_index") {
      const { targetPath, scope = "all" } = args;
      // 按 scope 精确控制，各自只执行一次（chunks.path 唯一约束保证幂等）
      const doVec = scope === "all" || scope === "vector";
      const doGraph = scope === "all" || scope === "graph";
      const v = doVec ? await vectorEnsureFresh(targetPath, { force: true }) : { ok: true, skipped: true };
      const g = doGraph ? await buildGraph(targetPath) : null;
      const out = { vector: v, graph: g ? { nodes: g.nodes, edges: g.edges } : null };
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
