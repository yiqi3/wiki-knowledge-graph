// lib/tools/memory.mjs —— 长期记忆工具：分层读、按依据判定写入、冲突报告、合并
import { ctx } from "./context.mjs";
import {
  readMemory, planProjectWrite, planGlobalWrite, planMerge, memoryFiles, normalizeTopic,
  makeSourceValidator, inferDomain, domainFilePath, GLOBAL_MEMORY_DIR,
} from "../memory.mjs";
import { findMemoryConflicts } from "../memory-conflicts.mjs";
import { editMemoryFile, atomicWrite, MemoryEditError } from "../../memory-edit.js";

export async function handle(name, args) {
  const { fs, path, ok, fail, autoRefresh, refreshAfterWrite, toRel, getMemoryDir, ensureDir, writeProtected, validateWikiDoc, validateCard } = ctx;


  if (name === "kb_memory_read") {
      const { targetPath, scope = "all", query, topic, full = false, domain } = args;
      const res = await readMemory(targetPath, { scope, query, topic, full, domain });
      return res.ok ? ok(JSON.stringify(res.out, null, 2)) : fail(res.error);
    }

  if (name === "kb_memory_write") {
      const { targetPath, topic, conclusion, basis = "", scope = "project", project, edits, sources = [], domain } = args;
      const memDir = getMemoryDir(targetPath);
      const isGlobal = scope === "global";
      const filePath = isGlobal
        ? path.join(GLOBAL_MEMORY_DIR, "GLOBAL.md")
        : path.join(memDir, "PROJECT.md");
      await ensureDir(path.dirname(filePath));

      // ① 精确修改通道（推荐）：只改命中的行，其余内容逐字节不动；find 必须唯一命中，否则整批拒绝
      if (edits !== undefined) {
        if (!Array.isArray(edits) || edits.length === 0) {
          return fail("edits 必须是非空数组；不用精确修改时请改传 topic + conclusion");
        }
        try {
          const r = await editMemoryFile(filePath, edits);
          await refreshAfterWrite(targetPath, { files: [toRel(targetPath, filePath)] });
          return ok(`✅ 记忆已精确修改 ${filePath}（${isGlobal ? "用户级" : "项目级"}）${r.noop ? "，无实际变更（未写盘）" : r.backup ? "，旧版已备份为 .bak" : ""}\n${r.summary}`);
        } catch (e) {
          if (e instanceof MemoryEditError) {
            const d = e.details || {};
            let hint = "";
            if (e.code === "NOT_FOUND" && Array.isArray(d.candidates) && d.candidates.length) {
              hint = `\n候选（按相似度，请照着改 find 为完整整行）：\n${d.candidates.map((c) => `  第 ${c.line} 行：${c.text}`).join("\n")}`;
            }
            if (e.code === "AMBIGUOUS" && Array.isArray(d.lines)) {
              hint = `\n命中行号：${d.lines.join("、")}——请把 find 补长到全文唯一`;
            }
            return fail(`精确修改未生效（${e.code}）：${e.message}${hint}\n（文件未被改动，修正 edits 后重试）`);
          }
          throw e;
        }
      }

      // ② 简单写入通道：topic + conclusion（同主题覆盖更新，结论差异大时旧结论划线废弃）
      if (!topic || !conclusion) {
        return fail("缺少 topic/conclusion；做精确修改请改传 edits");
      }

      let content = "";
      try { content = await fs.readFile(filePath, "utf8"); } catch (e) { }

      const today = new Date().toISOString().slice(0, 10);
      const norm = normalizeTopic(topic);

      // 过期判定走 lib/memory.mjs 的纯函数（带单测），这里只负责读写盘与回包
      const validity = makeSourceValidator(targetPath);
      const plan = isGlobal
        ? planGlobalWrite(content, { targetPath, topic, conclusion, basis, sources, today, project, validity })
        : planProjectWrite(content, { topic, conclusion, basis, sources, today, validity });
      if (!plan.ok) {
        // 无法客观判定旧结论是否过期：不写盘，把旧条目与新意图交回调用方裁决
        return fail(JSON.stringify({ code: plan.error, ...plan.review }, null, 2));
      }
      const updated = plan.text;
      // 落盘一律走原子写（.bak 备份 + 临时文件 rename）：避免写一半把记忆文件截断
      const { backup } = await atomicWrite(filePath, updated);
      // 本项目写入的文件清单：记忆本体 + 可能同时更新的域分片，一次性交给增量刷新
      const written = [toRel(targetPath, filePath)];
      // 域分片：项目记忆同时落到 domains/<domain>.md，
      // 命中 domain 的会话只需读该小文件，不必全量加载越来越长的 PROJECT.md
      if (!isGlobal) {
        const dom = domain || inferDomain(topic);
        const domFile = domainFilePath(targetPath, dom);
        // 必须先建目录再读/写：atomicWrite 的 tmp 文件落在同目录，
        // 目录不存在时 writeFile(tmp) 会以 ENOENT/ENOTDIR 失败
        await ensureDir(path.dirname(domFile));
        let oldDom = "";
        try { oldDom = await fs.readFile(domFile, "utf8"); } catch (e) { oldDom = ""; }
        const domPlan = planProjectWrite(oldDom, { topic, conclusion, basis, sources, today, validity });
        if (domPlan.ok && domPlan.text !== oldDom) {
          await atomicWrite(domFile, domPlan.text);
          written.push(toRel(targetPath, domFile));
        }
      }
      await refreshAfterWrite(targetPath, { files: written });
      return ok(`✅ 记忆已写入 ${filePath}（${isGlobal ? "用户级" : "项目级"}，主题: ${topic}，更新: ${today}）${backup ? "，旧版已备份为 .bak" : ""}${plan.note ? "\n" + plan.note : ""}`);
    }

  if (name === "kb_memory_conflicts") {
      const { targetPath, scope = "all", threshold = 0.15 } = args;
      const out = {};
      for (const [scene, file] of Object.entries(memoryFiles(targetPath, scope))) {
        let text = null;
        try { text = await fs.readFile(file, "utf8"); } catch (e) { text = null; }
        if (text === null) { out[scene] = null; continue; }
        const groups = findMemoryConflicts(text, { threshold });
        out[scene] = { total: groups.length, groups };
      }
      return ok(JSON.stringify(out, null, 2));
    }

  if (name === "kb_memory_merge") {
      const { targetPath, topic, conclusion, basis = "", sources = [], drop = [], scope = "project", domain } = args;
      const isGlobal = scope === "global";
      const filePath = isGlobal
        ? path.join(GLOBAL_MEMORY_DIR, "GLOBAL.md")
        : path.join(getMemoryDir(targetPath), "PROJECT.md");
      let content = "";
      try { content = await fs.readFile(filePath, "utf8"); } catch (e) { content = ""; }
      const today = new Date().toISOString().slice(0, 10);
      const plan = planMerge(content, { topic, conclusion, basis, sources, today, drop, validity: makeSourceValidator(targetPath) });
      if (!plan.ok) return fail(JSON.stringify({ code: plan.error, ...plan.review }, null, 2));
      if (plan.text === content) return ok("无需变更：合并结果与现状一致");
      await atomicWrite(filePath, plan.text);
      const written = [toRel(targetPath, filePath)];
      if (!isGlobal) {
        const dom = domain || inferDomain(topic);
        const domFile = domainFilePath(targetPath, dom);
        await ensureDir(path.dirname(domFile));
        let oldDom = "";
        try { oldDom = await fs.readFile(domFile, "utf8"); } catch (e) { oldDom = ""; }
        const domPlan = planMerge(oldDom, { topic, conclusion, basis, sources, today, drop, validity: makeSourceValidator(targetPath) });
        if (domPlan.ok && domPlan.text !== oldDom) {
          await atomicWrite(domFile, domPlan.text);
          written.push(toRel(targetPath, domFile));
        }
      }
      await refreshAfterWrite(targetPath, { files: written });
      return ok(`✅ 已合并记忆 ${filePath}\n${plan.note}`);
    }
  return null;
}
