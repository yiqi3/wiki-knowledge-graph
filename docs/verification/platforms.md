# Repo Wiki 2.0 双平台验收记录

验收以 [09 号清单](../architecture/REPO-WIKI-2.0/09-迁移方案与验收.md) 为准。当前可进行本地试用，尚未完成正式交付验收。

## 运行环境与结果

| 检查 | Windows amd64 | Alpine Linux amd64 |
|---|---|---|
| 构建与静态检查 | 本机 Go、Zig、CGO 构建和 go vet | Windows 上交叉构建静态 ELF 并执行 Linux 目标 go vet |
| 运行测试 | go test -count=1 ./...，18 个测试包 | 离线 QEMU，内核 6.12.115，Git 2.49.1，在对应包目录运行 18 个测试二进制 |
| STDIO | 独立 JSON-RPC 客户端执行工具发现、项目扫描、检索、写入、会话结束与过期复查 | 真实进程初始化与工具发现 |
| HTTP | 两个 Go SDK 会话，经临时回环端口并发写入同一项目 | 相同的 HTTP 测试，另测启动脚本和无凭据拒绝 |
| 文件权限 | 配置所有者与 DACL 测试 | 0644 拒绝，0600 可启动和扫描 |

Linux 使用 Zig 目标 `x86_64-linux-musl`，链接参数为 `-linkmode external -extldflags -static`。测试与主程序均在来宾系统实际执行。未覆盖原生 Linux 编译器、其他发行版或 ARM。Windows 本机的 Zig 工具链无法正常启动竞态检测。Linux 竞态检测另用 `x86_64-linux-gnu.2.31` 编译带 `-race` 的测试二进制，来宾加载 glibc 和 libgcc 运行时，按包运行。所有 18 个包通过。正式 Linux 可执行文件仍是静态链接版本。

## 逐项证据与边界

| 分组 | 已验证 | 仍需验证或完善 |
|---|---|---|
| A 架构 | 单个 Go 可执行文件、SQLite、无外部模型或 Embedding 依赖，离线运行 STDIO 和 HTTP | 不同发行版与 CPU 架构 |
| B 检索 | [35 题固定测试集](../quality/检索质量评估.md)、中文词组、符号、结构、关系、混合排序、过滤与预算。13 道自然语言题召回率 100% | 固定分母 Precision@5 为 22.86%，未达 85%。原标注最多 24%。直接边命中 9/11，关系上下文 5/5。两条旧关系已改为间接调用。新增的 5 道多答案符号题命中 25/25，仅用于专项回归。真实任务的额外搜索统计待积累样本 |
| C 多项目 | `test/acceptance/identity`、`test/acceptance/isolation` 和 `test/isolation` 覆盖稳定身份、独立库、会话绑定、并发和跨项目隔离。全局记忆默认拒绝。真实 Git Worktree 共用项目身份，主工作区与关联工作区的源码、图谱和检索结果分别验证 | 工作区移除后拒绝旧标识，未自动回收快照文件 |
| D AI 协作 | `internal/lifecycle`、`internal/incremental` 和 `internal/mcp` 覆盖变更、改名、来源、冲突、建议、版本和日志。已验证前一会话写入、另一会话读取项目记忆 | 历史使用项目记录和决策标记，不能自动识别全部设计结论。来源清单由写入方提供，仍需核实证据内容 |
| E 兼容性 | [独立 Skill](../../skills/repo-wiki/SKILL.md) 格式验证通过。9 个工具、资源和 3 个提示词可发现。独立 JSON-RPC、Go SDK、TRAE CN 客户端库及 Codex App Server 均已实测 | 已验证协议调用，未操作桌面界面，未触发模型请求 |
| F 维护性 | `test/acceptance/rebuild`、`internal/migrate`、`internal/config`、`internal/storage` 等覆盖重建、迁移、配置、历史回滚和并发初始化。Windows 双会话并发写入连续 50 次通过，8 连接首次打开重复 12 次通过 | 项目队列限单服务进程，独立进程靠 SQLite 写锁协调。取消依赖操作响应，无法强制中断所有文件或解析调用。单次工具请求日志和知识贡献记录分别存放，进程崩溃或操作系统故障仍可能中断服务。文件替换与数据库提交间存在异常退出窗口 |

## 本轮验收场景

- `internal/mcp/workspace_test.go` 在带空格的中文目录创建 Git Worktree，重复初始化、分别扫描、查询符号、图谱、变更和知识状态，最后移除工作区。
- `internal/graph/ast_cache_test.go` 和 `internal/mcp/context_cache_test.go` 覆盖语法树复用、容量限制、缓存隔离、跨连接知识写入、状态变化与源码同步。检索范围支持路径、扩展名、知识种类和模块。全文排序依赖整个语料，源码变更会使该工作区的上下文缓存整体失效。
- `internal/mcp/invoke_test.go` 和 `scheduler_test.go` 覆盖工具异常、超时、取消、队列释放、日志脱敏和单个项目数据库打不开时其他项目继续扫描。限时采用协作取消，未承诺强制中断系统调用。
- Windows 隔离临时目录中，TRAE CN 自带的 `@byted/modelcontextprotocol-client` 通过 STDIO 发现 9 个工具、2 个资源、3 个提示词，在中文目录初始化并扫描项目。Codex App Server 在临时配置下列出工具和项目。两个客户端均通过 `kb_context` 按 `ext:go` 检索 `CalculateCharge` 并命中 `billing.go`。
- Windows 上另用仓库副本核对两个 `incremental.Sync` 调用方。写入带来源的已验证卡片后，用两次临时 Git 提交验证影响分析，再由 `kb_session_close` 标为可能过期。未改动用户知识库。
- Linux 使用离线虚拟机，回环接口仅用于 HTTP 测试。CLI 第二次扫描复用 1 个哈希、重算 0 个。启动脚本拒绝端口 65536，在 21873 上对缺少凭据的请求返回 401。

## 复测入口

按 [README](../../README.md) 设置离线环境后，执行 `go vet ./...`、`go test -count=1 ./...` 和 `go run ./test/retrieval/cmd/eval`。并发回归可单独执行以下命令。

```sh
go test -count=50 -run TestConcurrentHTTPClients ./internal/mcp
go test -count=12 -run TestConcurrentFirstOpen ./internal/storage
go test -count=1 -v -run 'TestCurrentDirectEdges|TestPrecisionFiveCurrentSources' ./test/acceptance/quality
go test -count=1 -run 'TestWorktree|TestContextCache|TestGuard|TestBrokenProject|TestToolDeadline' ./internal/mcp
```

本次仅本地提交，未触发远端 CI。本机缺少仓库指定的 Linux 提交检查脚本，另行执行了差异检查和 Go 文件有效行数检查。
