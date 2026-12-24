# AGENTS.md —— 项目级规则（wiki-knowledge-graph）

> 本文件是本仓库的项目级约束，全局优先级高于项目级
> 本仓库是本地 MCP 服务器「Repo Wiki」的 Go 2.0 实现，为代码仓库建立知识库并提供检索与任务上下文。

## 0. 先读这三样

1. `README.md`：构建、命令、目录职责。
2. `docs/architecture/REPO-WIKI-2.0/README.md`：设计议题索引与实现状态表（哪些已落地、哪些未做）。
3. `docs/architecture/REPO-WIKI-2.0/09-迁移方案与验收.md`：验收清单。

旧 Node.js 实现保存在 `legacy-js` 分支；`main` 与 `go` 分支是 Go 版，始终指向同一提交。
旧的 JS 规则、`npm test`、`lib/paths.mjs` 等已不适用，不要再按旧版方式操作。

## 1. 运行与构建（必带离线环境）

本机模块缓存在 `/tmp/rw-probe/gomod`，默认缓存不可写，所有 Go 命令必须带：

```bash
export GOMODCACHE=/tmp/rw-probe/gomod GOCACHE=/tmp/rw-probe/gocache GOTOOLCHAIN=local GOPROXY=off
go build -o bin/repo-wiki ./cmd/repo-wiki
go vet ./...
go test ./...
```

- 不要联网、不要跑 `go mod tidy`：它会把尚未被代码引用的语法解析依赖删掉。
- 不要擅自重启或关闭 9112 上的旧 Node 服务；本项目测试只用 21873 或临时端口。
- `serve` 默认 STDIO；带 `-addr` 为 HTTP，必须配置 `auth_token`，否则拒绝启动。
- 配置文件权限须为 0600；`config.yaml` 被 `.gitignore` 忽略。

## 2. 知识库现状

旧版知识库已按用户要求清空，仓库内没有 `wiki/` 目录。
本仓库的检索工具（`kb_context` 等）只操作 Repo Wiki 自己的数据目录，不对本仓库做旧式 `wiki/` 检索；不要假装查过。
如需为某项目建知识：先 `kb_project` 的 `init`/`scan`，再用 `kb_index`；旧项目知识用 `repo-wiki migrate` 或 `kb_maintenance` 的 `migrate` 导入。

### 刚克隆本仓库后（AI 必读）

`wiki/project.db` 与 `.git/repo-wiki-project-id` 不进版本库（前者每轮查询都被改写，后者在 `.git/` 内），所以新克隆的仓库**不能直接连 MCP 查图谱**。按顺序做：

1. 构建并注册：`./bin/repo-wiki init -repo <仓库根> -config config.yaml`（没有 `config.yaml` 时先在服务端目录起一次 `serve`，或用 `repo-wiki serve` 默认 STDIO），它会生成新的 `.git/repo-wiki-project-id`，里面的 `project_id` 就是以后每次调用要带的 `project_id`。
2. 重建索引：`./bin/repo-wiki index -repo <仓库根> -config config.yaml`（或 MCP 里 `kb_index {"action":"incremental","project_id":"<新ID>"}`）。`wiki/knowledge/`、`wiki/graph.json`、`wiki/manifest.json` 已在版本库里，`project.db` 由它们和源码重建。
3. 之后所有 `kb_*` 调用带这个新的 `project_id`；查「项目在哪」直接 `cat <仓库根>/.git/repo-wiki-project-id`，不要每次先 `kb_project list`。

只读知识卡片/页面（不查图谱）不需要以上步骤，直接看 `wiki/README.md` 与 `wiki/knowledge/` 即可。

## 3. 对外工具口径（MCP）

公开工具 9 个：`kb_context`、`kb_project`、`kb_changes`、`kb_knowledge_write`、`kb_memory`、`kb_graph`、`kb_index`、`kb_maintenance`、`kb_session_close`。
另有只读 Resources 与 3 个 Prompts。工具名与参数以 `internal/mcp/inputs.go` 为准，改工具必须同步测试与文档。

改代码流程必须用上图谱：修改已存在的函数/方法/类定义（含改函数体）前先 `kb_graph impact`（只看直接调用方加 `direct: true`，先看输出 `files` 的 direct/indirect 汇总），再决定改哪些文件；改完用 `kb_changes impact` 复核受影响知识。只改注释、字符串、文档、配置、样式或测试文件，以及新增文件/新增函数（尚无调用方）、纯格式化时豁免。节点名查不到或有歧义先换全名再查一次，仍未命中就写「图谱未命中，按源码处理」继续，不阻塞、不重复查。

证据与机械检查：`kb_graph` 的 `impact`/`deps`（含未命中）与 `kb_changes impact` 会把调用摘要写入 `.git/repo-wiki/graph-usage.jsonl`。提交前 `scripts/check-graph-usage.sh` 用本轮 git diff 与 `wiki/project.db` 的已存在符号行区间求交，命中「改了已有符号」却缺 `kb_graph impact`（按符号名）或改符号文件缺 `kb_changes impact` 证据时阻塞；证据文件尚未生成时跳过。检查已接入 `pre-commit-check.sh`。

## 4. 知识写入与生命周期规则

- 写入知识必须带证据与状态；标为 `verified` 必须提供 `source_files`。
- AI 不得用推测覆盖已验证知识：与已验证知识冲突时保留原文并记录冲突，等待确认。
- 四种状态：已验证 / 待验证 / 可能过期 / 已失效；状态流转要留贡献日志，不删除文档。
- 更新自动保存历史版本，可回滚；回滚保留回滚前版本。
- 项目知识与用户记忆严格隔离，默认拒绝全局记忆读写。
- 任务结束用 `kb_session_close` 查看受影响知识与更新建议，再决定写入。

## 5. 路径与安全

- 所有用户输入路径走 `internal/security`：`ResolveInside`（读）、`ResolveForWrite`（写）、`EnsureInside`；禁止自行拼接后直接使用。
- 错误信息对外收敛，不泄露服务器绝对路径与内部堆栈。
- HTTP 模式禁止客户端指定服务器文件系统路径。

## 6. 代码规范

- 文件：200 行目标 / 240 行死线（按非注释非空行计；测试文件同样算），超过必须按职责拆。
- 函数：50 行目标线。
- 注释一律中文，只写「为什么/约束」，单段连续注释不超过 5 行；文件头注释不超过 3 行。
- 新增功能必须补单测，放在对应包内 `*_test.go`。
- 共享逻辑出现 2 处以上才抽取；一次性逻辑不做抽象。
- 不新增不必要依赖；改依赖前确认离线缓存可用。

## 7. 已知限制（改之前先看）

- 图谱静态分析只抽取文件/符号节点与 defines、calls 边；动态调用、反射、跨语言不生成边，不编造 confirmed 关系。
- 增量图谱只重解析变化文件；未变文件指向被改符号的调用边由调用点缓存（`graph_calls`）重连，不重读也不重解析未变文件（`internal/incremental/consistency_test.go`）。缓存覆盖不到的场景仍以静态分析为准，不编造关系。
- AST 缓存与多项目并发任务闸门已实现（`internal/graph/ast_cache.go`、`internal/mcp/scheduler.go`），仍有未完成项见设计索引页。
- 双平台验收记录见 `docs/verification/platforms.md`；Windows 为历史实测，Linux 原生普通测试已在 2026-12-20 复跑 23 包。
- 语义评测（`test/semantic`）与卡片入库（`repo-wiki ingest`）已建立；语义判定器仍为本地启发式，自动审校与语义准确率仍需人工抽查。

## 8. Git

- 提交身份固定 `yiqit <776799053@qq.com>`；仓库级配置若有覆盖需改回。
- 每个阶段独立提交，禁止攒一堆改动一次性提交。
- 提交前确认仓库根就是本目录（`git rev-parse --show-toplevel`）。
- 提交后推送到全部远端（`origin` 与 `github`）；`go` 分支作为 `main` 的别名同步推送。
- 提交前跑 `bash ~/.dsh/skills/code-review/scripts/pre-commit-check.sh /root/wiki-knowledge-graph`。

## 9. 检查清单

- [ ] 读了 README 与设计议题状态表，知道哪些已做/未做
- [ ] Go 命令带离线环境；没有跑 `go mod tidy`
- [ ] `go vet ./...` 与 `go test ./...` 通过
- [ ] 无文件超 240 行、注释为中文、新增功能有单测
- [ ] 路径操作走了 `internal/security`，错误信息未泄露绝对路径
- [ ] 知识写入带证据，未覆盖已验证知识，状态与日志留痕
- [ ] 提交用 yiqit 身份，已推送 `origin` 与 `github`（含 `go` 别名）
- [ ] 文档状态表与 README 已同步更新
