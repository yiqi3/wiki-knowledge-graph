// lib/tools/schema-memory.mjs —— 长期记忆工具声明：分层读、写入、合并、冲突报告
//
// 从 schema.mjs 拆出（原文件超 240 死线）。注意 kb_memory_write 的约束不可压缩：
// find 必须整行唯一命中、edits 与 topic/conclusion 互斥——这些是安全语义，
// 不是说明性文字，改动会让调用方写出破坏性操作。
export const MEMORY_TOOLS = [
  {
    name: "kb_memory_read",
    description: "分层读取记忆：不带 query 返回目录；带 query 返回命中节；query+topic 或 full 返回正文。",
    inputSchema: {
      type: "object",
      properties: {
        targetPath: { type: "string", description: "仓库根路径" },
        scope: { type: "string", enum: ["project", "global", "all"], description: "默认 all" },
        query: { type: "string", description: "关键词" },
        topic: { type: "string", description: "精确主题名，返回正文；需配合 query" },
        full: { type: "boolean", description: "默认 false" },
        domain: { type: "string", description: "只读该域分片" },
      },
      required: ["targetPath"],
    },
  },
  {
    name: "kb_memory_write",
    description: "写入长期记忆。① 精确修改：传 edits 只动命中整行，find 须整行唯一命中，0 行或 ≥2 行整批拒绝并返回候选行。② 简单写入：传 topic+conclusion；同主题冲突且依据无法证明旧结论仍成立时拒写并返回 NEEDS_REVIEW。",
    inputSchema: {
      type: "object",
      properties: {
        targetPath: { type: "string", description: "仓库根路径" },
        topic: { type: "string", description: "主题标题（简单写入必填）" },
        conclusion: { type: "string", description: "一句话结论（简单写入必填）" },
        basis: { type: "string", description: "依据（可选）" },
        scope: { type: "string", enum: ["project", "global"], description: "project 默认；global 用户级" },
        project: { type: "string", description: "global 时项目归属，默认仓库目录名" },
        sources: {
          type: "array", items: { type: "string" },
          description: "依据文件（相对仓库根）；可带 #sha256=<hex> 校验内容",
        },
        edits: {
          type: "array",
          description: "精确修改（传了忽略 topic/conclusion）；任一 op 不满足整行唯一命中则整批不落盘",
          items: {
            type: "object",
            properties: {
              op: { type: "string", enum: ["replace", "delete", "insertBefore", "insertAfter", "append"], description: "replace=替换；delete=删行；insertBefore/insertAfter=前/后插入；append=追加末尾" },
              find: { type: "string", description: "整行原文，须与文件完全一致（append 不需要）" },
              text: { type: "string", description: "写入内容，可含多行（delete 不需要）" },
            },
            required: ["op"],
          },
        },
      },
      required: ["targetPath"],
    },
  },
  {
    name: "kb_memory_merge",
    description: "把同主题多条记忆收成一条。判断『留哪句』必须先由你读代码完成——本工具只执行裁决，不做猜测。",
    inputSchema: {
      type: "object",
      properties: {
        targetPath: { type: "string", description: "仓库根路径" },
        topic: { type: "string", description: "合并后的主题（含同义异写）" },
        conclusion: { type: "string", description: "唯一结论（须读代码确认）" },
        basis: { type: "string", description: "依据（可选）" },
        sources: { type: "array", items: { type: "string" }, description: "合并后的依据文件" },
        drop: { type: "array", items: { type: "string" }, description: "额外删掉的主题标题；拼错会拒绝" },
        scope: { type: "string", enum: ["project", "global"], description: "默认 project" },
        domain: { type: "string", description: "可选：写入该域分片" },
      },
      required: ["targetPath", "topic", "conclusion"],
    },
  },
  {
    name: "kb_memory_conflicts",
    description: "列出『疑似同类』记忆供裁决（只报告，不改文件）：same-topic 或 similar-conclusion。",
    inputSchema: {
      type: "object",
      properties: {
        targetPath: { type: "string", description: "仓库根路径" },
        scope: { type: "string", enum: ["project", "global", "all"], description: "默认 all" },
        threshold: { type: "number", description: "字面相似度阈值，默认 0.15（只作提示）" },
      },
      required: ["targetPath"],
    },
  },
];
