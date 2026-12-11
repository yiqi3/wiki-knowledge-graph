// lib/tools/schema.mjs —— MCP 工具声明汇总（纯数据，无逻辑）
// 按业务域分三组：工程 schema-project / 记忆 schema-memory / 检索与维护 schema-search
// 处理器实现见 lib/tools/{project,memory,search,admin}.mjs
import { PROJECT_TOOLS } from "./schema-project.mjs";
import { MEMORY_TOOLS } from "./schema-memory.mjs";
import { SEARCH_TOOLS } from "./schema-search.mjs";

export const TOOLS = [...PROJECT_TOOLS, ...MEMORY_TOOLS, ...SEARCH_TOOLS];
