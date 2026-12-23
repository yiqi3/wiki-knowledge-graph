# MCP 调用

## 连接与项目选择

已连接时以客户端可见的工具定义为准，工具名可能带服务前缀（如 `mcp__wiki__kb_context`）。新接入有两种方式：

- STDIO：命令设为本机 `repo-wiki` 可执行文件的绝对路径，参数为 `["serve"]`；指定配置时用 `["serve","-config","配置文件绝对路径"]`。使用与建库时相同的数据目录。
- HTTP：使用管理员提供的地址（如 `http://127.0.0.1:21873/mcp`）和认证配置，请求头带 `Authorization: Bearer <auth_token>`（或 `X-API-Token: <auth_token>`），令牌来自服务端 `config.yaml`。缺少或错误返回 HTTP 401；`/mcp` 只接受本机与局域网来源，公网直连返回 403。客户端不能传服务器文件系统路径。

知识库是项目级的：每个项目的数据在对应仓库根目录的 `wiki/` 下（`project.db`、`knowledge/`、`memory/`、`snapshot-<workspace_id>.db`），不要直接读取项目目录或数据库，通过 MCP 查询；服务端 `data_dir` 只保留全局注册表与日志，旧版本 `data_dir/projects/<project_id>/` 的数据在首次打开项目时迁移。HTTP 模式下 `kb_project init` 与 `kb_maintenance migrate` 会被拒绝（错误"HTTP 模式下不允许客户端指定服务器文件系统路径"），新项目必须先用本地 CLI `repo-wiki init -repo <仓库根>` 或本地 STDIO 注册，再到 MCP 里按 `project_id` 使用。

下文每个 JSON 对应一次 `tools/call` 的参数，客户端直接调用工具时只传 `arguments` 内的字段。按需取用，勿整页顺序执行。将 `PROJECT` 和 `WORKSPACE` 换成实际 ID，例中的路径、问题与符号按目标项目改写。每步检查协议错误和 `isError`，失败时停止依赖该结果的操作。

```json
{"name":"kb_project","arguments":{"action":"list"}}
```

本地列表含 `repo_root`，HTTP 列表仅含名称和项目 ID。列表不枚举工作树。确认主工作区时可省略下面的 `workspace_id`，从 `status` 取得默认 ID（主工作区的 `workspace_id` 等于 `project_id`）。不能据此推断其他工作树的 ID。

```json
{"name":"kb_project","arguments":{"action":"status","project_id":"PROJECT","workspace_id":"WORKSPACE"}}
```

仅当已授权建库时，使用本地 STDIO 或 CLI 初始化 Git 仓库根目录（HTTP 见上文会被拒绝）。保存响应的两个 ID，然后扫描。扫描已同步索引，检查 `files` 和 `docs`，无需再全量重建。

```json
{"name":"kb_project","arguments":{"action":"init","repo_root":"REPO_ROOT"}}
```

```json
{"name":"kb_project","arguments":{"action":"scan","project_id":"PROJECT","workspace_id":"WORKSPACE"}}
```

## 查实现与调用

```json
{"name":"kb_context","arguments":{"project_id":"PROJECT","workspace_id":"WORKSPACE","query":"谁调用 ApplyDiscount？","include_relations":true,"max_items":5}}
```

只有用户明确限定范围时才加 `scope`，例如 `path:billing,ext:go,kind:file`。组合条件同时成立。`kind:card` 用于查入库卡片。`module:billing` 适用于已登记的模块。核对 `task.related_symbols` 和 `gaps.items`。需要更多候选时按缺口调整 `max_items` 或 `token_budget`，保留原始评估口径。

```json
{"name":"kb_graph","arguments":{"action":"impact","project_id":"PROJECT","workspace_id":"WORKSPACE","node":"ApplyDiscount","depth":2}}
```

改符号前先用 `action=impact` 看影响面：只想看直接调用方时加 `"direct": true`（等价 depth 1）。默认输出 `files` 按文件汇总直接（一跳）与间接（多跳）命中数及 `summary` 计数，供快速筛选；逐跳核对时显式加 `"full": true` 获取 `nodes`、`edges` 与 `hops`。`direct` 与 `full` 只对 `impact`/`deps` 生效。

```json
{"name":"kb_graph","arguments":{"action":"deps","project_id":"PROJECT","workspace_id":"WORKSPACE","node":"Checkout","depth":2}}
```

`depth` 范围为 1–5。调用边始终从调用方指向被调方。`kb_graph` 的 action 有 `impact`、`deps`、`neighbors`、`nodes`、`chain`；`nodes`/`neighbors`/`chain` 必须传 `node`（不传会报"节点查询需要 node"），省略 action 返回图谱统计。`neighbors` 用于双向浏览，`chain` 也是双向查询。不能将两跳合并为一条直接调用边。

## 变更与写入

工作区预览使用下列请求，action 可取 `detect`（仅列变更，缺省）或 `impact`（附受影响知识）。比较已提交变更时同时传入 `base` 与 `target`。混合情形分开预览，合并本任务涉及的新旧相对路径，排除无关改动。

```json
{"name":"kb_changes","arguments":{"action":"impact","project_id":"PROJECT","workspace_id":"WORKSPACE"}}
```

### 已授权维护时

1. 读 `affected` 和 `gaps`。内置静态分析已覆盖的结构性内容不要重复写；只有内置分析覆盖不到或无法修正的部分才由 AI 介入：`gaps` 是没有任何知识来源覆盖的变更文件，`affected` 卡片若内容不完整也视为缺口；处理缺口时先查已有卡片（`kb_context` 的 `scope` 用 `kind:card`，或 `affected` 中的 `doc_path`）。有对应主题就沿用原路径用第 3 步的 `kb_knowledge_write` 更新，覆盖过期内容并保留历史版本；确实没有才新建，格式沿用现有卡片。带 `source_files` 和 `basis`，默认 `pending_verification`，不能只报告缺口。核实有变更后且允许标记过期时，再调用下例。`changed_files` 省略或传空数组会回退到工作区差异，不能用空数组表示没有变更。检查 `affected_docs`、`stale_marked` 和 `suggested_actions`。此操作可能影响同项目其他工作树共享的知识。

```json
{"name":"kb_session_close","arguments":{"project_id":"PROJECT","workspace_id":"WORKSPACE","changed_files":["billing/checkout.go"],"query":"核对折扣计算入口"}}
```

2. 需要更新索引时执行增量同步。查询进度改用 `action=status`，检查 `task.phase` 和 `task.waiting`。`full` 与 `rebuild` 都会清理并重建源码索引，仅在明确需要时运行。

```json
{"name":"kb_index","arguments":{"action":"incremental","project_id":"PROJECT","workspace_id":"WORKSPACE"}}
```

3. 核实授权范围与旧记录。知识、项目记忆和维护工具只传项目 ID，不传工作区 ID。使用稳定的知识相对路径，服务自动加上 `card/` 或 `page/` 前缀；更新已有卡片时用原来的 `path`，不要另起新路径。`source_files` 使用源码相对路径，行号和核对方式写进 `basis`。以下仅为待验证示例，实际写入前替换所有示例事实。

```json
{"name":"kb_knowledge_write","arguments":{"project_id":"PROJECT","kind":"card","path":"billing/checkout.md","title":"结算与折扣","content":"Checkout 调用 ApplyDiscount。实际适用条件仍需核实。","module":"billing","symbols":["Checkout","ApplyDiscount"],"status":"pending_verification","basis":"静态调用图中的调用点，尚未核实分支条件。","source_files":["billing/checkout.go"]}}
```

只有直接证据充分且提供 `source_files` 时才用 `verified`。检查 `written`、`status` 和 `version`。若 `written=false` 或 `conflict_recorded=true`，保留原文，列出争议与证据，不改路径绕过冲突。可查询待裁决清单。

```json
{"name":"kb_maintenance","arguments":{"action":"conflicts","project_id":"PROJECT"}}
```

4. 仅将项目级长期约定写入项目记忆。读取示例如下，获授权写入时用 `action=write` 并带 `topic` 和 `content`。不读写全局记忆，不记录凭据。版本回滚和冲突裁决需明确指定目标。

```json
{"name":"kb_memory","arguments":{"action":"read","scope":"project","project_id":"PROJECT"}}
```

`kb_memory` 的 action 有 `read`、`write`、`conflicts`；`scope` 只能为 `project`，传 `global` 会被拒绝（用户级全局记忆默认隔离）。

### 维护工具 action 清单

`kb_maintenance` 的 action 有：`consistency`（文件/文档计数与空正文、重复 key）、`conflicts`、`resolve_conflict`（需 `conflict_id` 与 `resolution`）、`mark_stale`（需 `doc_key` 与 `reason`）、`deprecate`（需 `doc_key` 与 `reason`）、`cleanup`（只返回清单，不删除）、`rollback`（需 `doc_key` 与正数 `version`）、`versions`（需 `doc_key`）、`migrate`（仅本地 STDIO，HTTP 会被拒绝，需要 `source_root`）。

### 已知运行问题

服务进程的临时目录必须可写（`TMPDIR` 指向可写目录）。否则 SQLite 对 `docs` 排序需要磁盘临时文件时会失败，表现为 `kb_maintenance` 的 `consistency`/`cleanup` 返回 `unable to open database file (14)`，而其他工具正常。遇到该错误先检查服务端 `TMPDIR` 并在可写临时目录下重启服务，不要当成知识库数据损坏。

## 可选使用统计

仅当项目启用任务统计时，按事实在本地记录一次。匿名任务号在重试时保持不变。直接查看已定位文件不算额外搜索。只有额外搜索发现遗漏才填 `-gap-found 1`。没有可靠记录时不填报。用 `kb_project` 的 `stats` 查看汇总。

```text
repo-wiki usage -action record -project PROJECT -task-id TASK_ID -used-context 1 -source-search 0 -gap-found 0
```
