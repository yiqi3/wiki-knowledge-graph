// graph.js —— 知识图谱门面：对外只暴露「建图 / 查图 / 库位置」三个入口
//
// 实现按职责拆在 lib/graph/ 下（本文件不含业务逻辑，只做再导出）：
//   lib/graph/db.mjs         库路径 + schema（建图与查询共用，schema 单一来源）
//   lib/graph/collect.mjs    收集可建图的源码文件（扩展名白名单 / 忽略目录 / 体积上限）
//   lib/graph/extract/*      按语言抽取实体与关系（php / js / go / java / py，index.mjs 分派）
//   lib/graph/resolve.mjs    依赖说明符解析（相对路径；Go 的模块路径 + go.mod）
//   lib/graph/build.mjs      建图（两遍处理 + 无变更不重建）
//   lib/graph/query.mjs      查询（统计 / 节点邻居展开）
//
// 节点: file / class / interface / function；边: import / extends / implements / uses
// 存储：<repo>/wiki/index/graph/v4/graph.db（派生索引，已 gitignore，可由 kb_index 重建）
export { GRAPH_DIR, GRAPH_DB, graphDbPath } from "./lib/graph/db.mjs";
export { buildGraph } from "./lib/graph/build.mjs";
export { queryGraph } from "./lib/graph/query.mjs";
