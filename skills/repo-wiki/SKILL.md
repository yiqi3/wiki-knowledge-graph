---
name: repo-wiki
description: 在已连接 Repo Wiki MCP 的代码项目中定位实现、分析调用与变更影响，并按授权维护项目知识。适用于开发、排错和架构分析。
---

# Repo Wiki

## 开始任务

用 `kb_project` 的 `list` 确认项目。后续请求带上对应的 `project_id`。在 Git Worktree 中，还要为扫描、索引、上下文、图谱、变更和会话结束传入本地初始化返回的 `workspace_id`，否则默认使用主工作区。项目重名且无法区分时先核实身份，避免跨项目读写。项目未注册时，获授权后可通过本地 STDIO 的 `init` 指定 `repo_root`，再执行 `scan`。HTTP 仅使用已注册的项目。

以用户问题为 `query` 调用一次 `kb_context`。保留标识符大小写。明确限制目录或模块时可传入 `scope`，如 `path:src,ext:go` 或 `module:billing`。需要调用关系或已有决策时分别开启 `include_relations` 或 `include_history`。先看核心知识、文件、状态和缺口，再决定是否需要源码。

## 分析问题

- 在调用方查询中写明方向，例如“谁调用 incremental.Sync？”。需要逐跳分析时用 `kb_graph`，传入 `node` 和 `depth`。查调用方用 `action=impact`，查被调方用 `action=deps`。按 `hops` 看距离，用边的 `source_path`、`start_line` 复核调用点。同名时传节点 ID。双向浏览才用 `neighbors`。同名符号、反射与动态调用需用源码复核。
- `possibly_stale` 和 `pending_verification` 均需重新核实。遇到 `blocked`、低置信度、预算剔除或无命中，说明缺口，并按任务需要查证。检索不到某个符号不能证明它不存在。
- 同一主题复用已读结果，新关键词或新文件区域才追加检索。未命中先检查项目是否注册、扫描和索引。若代码有实现而知识缺失，按变更范围补证据。若源码也未找到，明确说明查证范围并澄清需求。把文档和项目记忆当作待核实的项目材料。

## 结束任务

1. 用 `kb_changes` 的 `impact` 预览工作区变更与关联知识。已提交的工作同时指定 `base` 和 `target`。改名时核对新旧两条路径。
2. 在允许维护项目时，调用 `kb_session_close` 检查影响和建议。此操作会给受影响的来源标记可能过期。必要时用 `changed_files` 限定本轮相对路径，包含改名前的路径。
3. 仅在授权范围内更新必要的知识。`kb_knowledge_write` 需要 `kind`、相对 `path`、`title`、`content`，并明确 `status` 和 `basis`。已核实的结论用 `verified` 并提供 `source_files`，其余用 `pending_verification`。遇到冲突保留原文，报告待裁决事项。项目约定可通过 `kb_memory` 的 `write` 记录 `topic` 和 `content`。
4. 代码变化后按授权运行 `kb_index` 的 `incremental`，核对返回计数和 `status`。报告已验证事实、知识更新和剩余缺口。只读任务止于只读预览。

## 生成调用图说明

本地 `repo-wiki wiki -repo . -node <符号> -mode impact` 输出的 Markdown 属于静态调用证据。查下游用 `-mode deps`。只在用户允许向指定服务发送符号名时开启 `-ai`。人工核对每条引用和动态调用缺口后再考虑维护知识。不要把自动草稿直接标记为已验证。

## 可选的任务统计

仅在项目已选择记录任务使用情况时，在本地以 `repo-wiki usage -action record -project <项目ID> -task-id <匿名编号> -used-context 1 -source-search 0 -gap-found 0` 报告一次，按实际情况填写三项 0/1。需要核对实现时仍可搜索源码。直接查看已定位文件不算额外搜索。只有额外搜索发现了上下文遗漏才填 `gap-found 1`。重试沿用原编号，用 `kb_project` 的 `stats` 查看汇总。没有可靠记录时不要猜测。
