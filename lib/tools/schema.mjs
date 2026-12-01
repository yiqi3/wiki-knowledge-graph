// lib/tools/schema.mjs —— 18 个 MCP 工具的声明（纯数据，无逻辑）
//
// 为什么分文件：工具声明曾全部堆在一个文件里（约 260 行，超 240 行死线）。
// 现在按业务域拆成三组纯数据模块，本文件只做汇总导出，
// 改某一域的工具声明不必在大文件里定位，也不会碰到其它域。
//   工程类（扫描/变更检测/知识库写入）—— schema-project.mjs
//   记忆类（分层读/写入/合并/冲突）  —— schema-memory.mjs
//   检索与维护（读知识/检索/索引/统计/图谱）—— schema-search.mjs
// 处理器实现见 lib/tools/{project,memory,search,admin}.mjs。
import { PROJECT_TOOLS } from "./schema-project.mjs";
import { MEMORY_TOOLS } from "./schema-memory.mjs";
import { SEARCH_TOOLS } from "./schema-search.mjs";

export const TOOLS = [...PROJECT_TOOLS, ...MEMORY_TOOLS, ...SEARCH_TOOLS];
