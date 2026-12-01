// lib/tools/schema-search.mjs —— 检索与维护类工具声明：读知识、检索、建索引、清理、统计、图谱
//
// 从 schema.mjs 拆出（原文件超 240 死线）。这些工具的共同点是「查询/维护知识库本身」，
// 与工程写入（schema-project）和记忆（schema-memory）分属不同业务域。
export const SEARCH_TOOLS = [
  {
    name: "kb_prepare",
    description: "按当前任务一次性准备所需知识（统一入口）。输入任务描述或目标文件，返回知识产物路径 + 为什么选中 + 缺口报告。不返回正文——用 kb_read_knowledge 按需读。gap 明确区分「找到但未提供」与「根本没找到」，不得把 gap 当成已掌握。",
    inputSchema: {
      type: "object",
      properties: {
        targetPath: { type: "string", description: "仓库根路径" },
        task: { type: "string", description: "当前任务描述（自然语言）" },
        files: { type: "array", items: { type: "string" }, description: "当前涉及的文件路径（可选，确定性最强）" },
        maxTokens: { type: "number", description: "知识供给预算，默认 2000" },
        maxItems: { type: "number", description: "最多提供几篇，默认 5" },
        maxItemTokens: { type: "number", description: "单篇上限，默认 1200，超了整篇不给（不截断）" },
        language: { type: "string", description: "zh/en，默认 zh" },
      },
      required: ["targetPath"],
    },
  },
  {
    name: "kb_read_knowledge",
    description: "读取知识库某页/某卡的完整内容（按需读取，避免整库注入上下文）。",
    inputSchema: {
      type: "object",
      properties: {
        targetPath: { type: "string" },
        relPath: { type: "string", description: "相对 wiki/repowiki 的路径" },
      },
      required: ["targetPath", "relPath"],
    },
  },
  {
    name: "kb_search",
    description: "混合检索知识库与源码，返回相关度排序的路径与得分。scope=all 检索 wiki+卡片+记忆+源码。",
    inputSchema: {
      type: "object",
      properties: {
        targetPath: { type: "string", description: "仓库根路径" },
        query: { type: "string", description: "检索语句" },
        topN: { type: "integer", description: "默认 5" },
        scope: { type: "string", enum: ["all", "wiki", "knowledge", "memory", "source"], description: "默认 all" },
        algorithm: { type: "string", enum: ["tfidf", "bm25", "hybrid"], description: "词法排序算法，默认 tfidf（BM25 加长度归一化，hybrid 为两套 RRF 融合）" },
      },
      required: ["targetPath", "query"],
    },
  },
  {
    name: "kb_index",
    description: "构建/重建向量索引与知识图谱。写入与搜索会自动增量刷新，一般无需手动调用。files 传文件列表时只重建这些文件的 chunk（增量）；verify=true 时只读校验索引与快照是否一致（孤儿 chunk / 漏索引 / 陈旧索引）。",
    inputSchema: {
      type: "object",
      properties: {
        targetPath: { type: "string", description: "仓库根路径" },
        scope: { type: "string", enum: ["all", "vector", "graph"], description: "默认 all" },
        files: { type: "array", items: { type: "string" }, description: "增量重建的文件（相对仓库根）；不传为全量。文件已不存在则删除其 chunk" },
        verify: { type: "boolean", description: "只做一致性校验，不重建（默认 false）" },
      },
      required: ["targetPath"],
    },
  },
  {
    name: "kb_cleanup",
    description: "知识清理：找出引用源码已不存在的空壳卡片/页面；dryRun=false 才归档（可恢复）。",
    inputSchema: {
      type: "object",
      properties: {
        targetPath: { type: "string", description: "仓库根路径" },
        dryRun: { type: "boolean", description: "默认 true" },
      },
      required: ["targetPath"],
    },
  },
  {
    name: "kb_rollback",
    description: "版本回滚：列出 .bak 备份；传 relPath 时从 .bak 恢复上一版。",
    inputSchema: {
      type: "object",
      properties: {
        targetPath: { type: "string", description: "仓库根路径" },
        relPath: { type: "string", description: "可选；相对 wiki/ 的路径" },
      },
      required: ["targetPath"],
    },
  },
  {
    name: "kb_stats",
    description: "统计视图：知识库规模、索引状态、源码覆盖率。",
    inputSchema: { type: "object", properties: { targetPath: { type: "string", description: "仓库根路径" } }, required: ["targetPath"] },
  },
  {
    name: "kb_init",
    description: "一键初始化知识库：不存在则提示生成流程，已存在则返回统计。",
    inputSchema: { type: "object", properties: { targetPath: { type: "string", description: "仓库根路径" } }, required: ["targetPath"] },
  },
  {
    name: "kb_graph_query",
    description: "查询知识图谱：不带 node 返回统计与最关联节点；带 node 返回邻居，depth 控制层数。",
    inputSchema: {
      type: "object",
      properties: {
        targetPath: { type: "string", description: "仓库根路径" },
        node: { type: "string", description: "节点名，省略返回统计" },
        kind: { type: "string", enum: ["class", "interface", "function", "file"], description: "节点类型，省略自动匹配" },
        depth: { type: "integer", description: "默认 1" },
      },
      required: ["targetPath"],
    },
  },
];
