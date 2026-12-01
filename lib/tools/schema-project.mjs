// lib/tools/schema-project.mjs —— 工程类工具声明：扫描、变更检测、知识库写入
//
// 从 schema.mjs 拆出（原文件 253 行超 240 死线）。按业务域分组，
// 每个分组只含纯数据声明，schema.mjs 负责汇总导出，不在这里做逻辑。
export const PROJECT_TOOLS = [
  {
    name: "kb_scan_project",
    description: "扫描源码结构树（过滤 node_modules/dist），返回文件相对路径列表。",
    inputSchema: {
      type: "object",
      properties: {
        targetPath: { type: "string", description: "仓库根路径" },
        include: { type: "array", items: { type: "string" }, description: "包含 glob（默认 **/*）" },
        exclude: { type: "array", items: { type: "string" }, description: "额外排除的 glob" },
      },
      required: ["targetPath"],
    },
  },
  {
    name: "kb_check_changes",
    description: "检测自上次建库以来的变更（快照比对），返回 changed/added/removed 与 affected；analyze=true 时额外做知识影响分析（referencing/possibly_stale/orphaned/uncovered），detectMoves 默认开（hash 配对识别文件移动）。",
    inputSchema: {
      type: "object",
      properties: {
        targetPath: { type: "string", description: "仓库根路径" },
        scope: { type: "array", items: { type: "string" }, description: "限定检测范围 glob，默认全仓库" },
        analyze: { type: "boolean", description: "是否做知识影响分析，默认 false（要读产物 mtime 与正文，有成本）" },
        detectMoves: { type: "boolean", description: "是否用内容 hash 配对识别文件移动，默认 true（零额外成本）" },
      },
      required: ["targetPath"],
    },
  },
  {
    name: "kb_write_wiki",
    description: "写入 Repo Wiki 页面。校验 cite 溯源、mermaid、字数、章节，不达标返回错误列表。",
    inputSchema: {
      type: "object",
      properties: {
        targetPath: { type: "string", description: "仓库根路径" },
        pagePath: { type: "string", description: "相对路径，如 架构设计/路由.md" },
        content: { type: "string", description: "含 cite 与 file:// 引用" },
        language: { type: "string", description: "zh/en，默认 zh" },
        strict: { type: "boolean", description: "是否强制质量校验（默认 true）" },
      },
      required: ["targetPath", "pagePath", "content"],
    },
  },
  {
    name: "kb_write_card",
    description: "写入知识卡片。front matter 须含 kind/name/category/scope/source_files，并校验密度。",
    inputSchema: {
      type: "object",
      properties: {
        targetPath: { type: "string" },
        cardPath: { type: "string", description: "相对路径，如 业务术语表.md" },
        content: { type: "string", description: "含 front matter 的 markdown" },
        language: { type: "string", description: "zh/en，默认 zh" },
      },
      required: ["targetPath", "cardPath", "content"],
    },
  },
  {
    name: "kb_write_module_yaml",
    description: "写入 _module.yaml（模块元数据：module_path/title/scope/depends_on/related_to）。",
    inputSchema: {
      type: "object",
      properties: {
        targetPath: { type: "string" },
        modulePath: { type: "string", description: "相对 knowledge/{lang} 的模块目录" },
        data: { type: "object", description: "结构见工具描述" },
        language: { type: "string", description: "zh/en，默认 zh" },
      },
      required: ["targetPath", "modulePath", "data"],
    },
  },
  {
    name: "kb_write_index_yaml",
    description: "写入 _index.yaml（模块树索引）；modules 含 dir_name/title/scope/children/depends_on/related_to。",
    inputSchema: {
      type: "object",
      properties: {
        targetPath: { type: "string" },
        modules: { type: "object", description: "模块树对象，根模块 key 为 ''" },
        branch: { type: "string", description: "git 分支名或标识" },
        language: { type: "string", description: "zh/en，默认 zh" },
      },
      required: ["targetPath", "modules"],
    },
  },
];
