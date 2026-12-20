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

Linux 使用 Zig 目标 `x86_64-linux-musl`，链接参数为 `-linkmode external -extldflags -static`。测试与主程序均在来宾系统实际执行。未覆盖原生 Linux 编译器、其他发行版或 ARM。Windows 本机 Zig 工具链未能运行竞态检测，Linux CI 中的 `go test -race ./...` 尚未执行。

## 逐项证据与边界

| 分组 | 已验证 | 仍需验证或完善 |
|---|---|---|
| A 架构 | 单个 Go 可执行文件、SQLite、无外部模型或 Embedding 依赖，离线运行 STDIO 和 HTTP | 不同发行版与 CPU 架构 |
| B 检索 | [35 题固定测试集](../quality/检索质量评估.md)、中文词组、符号、结构、关系、混合排序、过滤与预算。13 道自然语言题召回率 100% | 固定分母 Precision@5 为 22.86%，未达 85%。原标注最多 24%。直接边命中 9/11，关系上下文 5/5。缺完整范围过滤、AST 与上下文缓存 |
| C 多项目 | `test/acceptance/identity`、`test/acceptance/isolation` 和 `test/isolation` 覆盖稳定身份、独立库、会话绑定、并发和跨项目隔离。全局记忆默认拒绝 | Worktree 复用项目身份，尚未验证多个工作树同时维护各自的独立源码快照 |
| D AI 协作 | `internal/lifecycle`、`internal/incremental` 和 `internal/mcp` 覆盖变更、改名、来源、冲突、建议、版本和日志。已验证前一会话写入、另一会话读取项目记忆 | 历史使用项目记录和决策标记，不能自动识别全部设计结论。来源清单由写入方提供，仍需核实证据内容 |
| E 兼容性 | [独立 Skill](../../skills/repo-wiki/SKILL.md) 格式验证通过。9 个工具、资源和 3 个提示词可发现。独立 JSON-RPC 客户端与 Go SDK 会话均已实测 | 未在多款 IDE 或桌面客户端上做互操作验收 |
| F 维护性 | `test/acceptance/rebuild`、`internal/migrate`、`internal/config`、`internal/storage` 等覆盖重建、迁移、配置、历史回滚和并发初始化。Windows 双会话并发写入连续 50 次通过，8 连接首次打开重复 12 次通过 | 项目队列限单服务进程，独立进程靠 SQLite 写锁协调。取消依赖操作响应，无法强制中断所有文件或解析调用。贡献日志未覆盖全部运行故障。文件替换与数据库提交间存在异常退出窗口 |

## 复测入口

按 [README](../../README.md) 设置离线环境后，执行 `go vet ./...`、`go test -count=1 ./...` 和 `go run ./test/retrieval/cmd/eval`。并发回归可单独执行以下命令。

```sh
go test -count=50 -run TestConcurrentHTTPClients ./internal/mcp
go test -count=12 -run TestConcurrentFirstOpen ./internal/storage
```

本次仅本地提交，未触发远端 CI。本机缺少仓库指定的 Linux 提交检查脚本，另行执行了差异检查和 Go 文件有效行数检查。
