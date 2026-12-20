# Repo Wiki 2.0 双平台验收记录

验收以 [09 号清单](../architecture/REPO-WIKI-2.0/09-迁移方案与验收.md) 为准。当前可进行本地试用，尚未完成正式交付验收。

## 运行环境与结果

| 检查 | Windows amd64 | Alpine Linux amd64 |
|---|---|---|
| 构建与静态检查 | 本机 Go、Zig、CGO 构建和 go vet | Windows 上交叉构建静态 ELF 并执行 Linux 目标 go vet |
| 运行测试 | go test -count=1 ./...，21 个测试包 | 离线 QEMU，内核 6.12.115，Git 2.49.1，在对应包目录运行 21 个测试二进制 |
| STDIO | 独立 JSON-RPC 客户端执行工具发现、项目扫描、检索、写入、会话结束与过期复查 | 真实进程初始化与工具发现 |
| HTTP | 两个 Go SDK 会话，经临时回环端口并发写入同一项目 | 相同的 HTTP 测试，另测启动脚本和无凭据拒绝 |
| 文件权限 | 配置所有者与 DACL 测试 | 0644 拒绝，0600 可启动和扫描 |

Linux 使用 Zig 目标 `x86_64-linux-musl`，链接参数为 `-linkmode external -extldflags -static`。测试与主程序均在来宾系统实际执行。未覆盖原生 Linux 编译器、其他发行版或 ARM。Windows 采用下文测试专用的链接设置通过竞态检测。Linux 竞态检测另用 `x86_64-linux-gnu.2.31` 编译带 `-race` 的测试二进制，来宾加载 glibc 和 libgcc 运行时，按包运行。本轮结果见下文。正式 Linux 可执行文件仍是静态链接版本。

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
- Linux 使用离线虚拟机，回环接口仅用于 HTTP 测试。CLI 第二次扫描复用 1 个哈希、重算 0 个。启动脚本固定监听 `0.0.0.0:21873`，在 21873 上对缺少凭据的请求返回 401；`/mcp` 仅本机与局域网可用，公网直连 403。
- 2026-12-20 本机 Linux 复测三文件分发：仓库根生成 `repo-wiki.bundle`（含 linux-amd64 静态与 windows-amd64 两个程序），在仓库外临时中文目录复制包与 `run.sh`，`run.sh` 首次启动自动生成 0600 配置并打印两个随机令牌，管理页登录、新增项目、重建索引与增量扫描（2489 个文件/文档）、重启复用解包产物均通过；带参数退出码 2，缺包与不支持平台给出中文提示。`run.bat` 因本机无 Windows/PowerShell 未实机执行，只校验了 CRLF、结构与包内 Windows 程序解压校验。macOS 未支持。

## 复测入口

按 [README](../../README.md) 设置离线环境后，执行 `go vet ./...`、`go test -count=1 ./...` 和 `go run ./test/retrieval/cmd/eval`。并发回归可单独执行以下命令。

```sh
go test -count=50 -run TestConcurrentHTTPClients ./internal/mcp
go test -count=12 -run TestConcurrentFirstOpen ./internal/storage
go test -count=1 -v -run 'TestCurrentDirectEdges|TestPrecisionFiveCurrentSources' ./test/acceptance/quality
go test -count=1 -run 'TestWorktree|TestContextCache|TestGuard|TestBrokenProject|TestToolDeadline' ./internal/mcp
```

本次仅本地提交，未触发远端 CI。本机缺少仓库指定的 Linux 提交检查脚本，另行执行了差异检查和 Go 文件有效行数检查。

## 整库导出前的复测设置

在独立 PowerShell 进程使用离线 Go 与 Zig 环境后，Windows 竞态测试专用设置如下。正式构建不使用这些参数。

```powershell
$env:CGO_LDFLAGS='D:/wiki/.tmp-linux/synch.lib'
$env:LINK='/DYNAMICBASE:NO /HIGHENTROPYVA:NO'
$env:_LINK_=$env:LINK
$env:GORACE='atexit_sleep_ms=0'
go test -race -count=1 -ldflags='-s -w' -p 5 ./...
```

Windows 普通与竞态各 20 包通过，Linux QEMU 普通 20 包通过。Linux 评测镜像还需包含 go.sum 锁定的 github.com/segmentio/encoding v0.5.4 模块压缩包。模型调度使用 httptest 的 TLS 服务模拟失败和备用模型成功，不代表真实服务互操作已通过。

本轮 real、holdout、encoding 与 Windows 报告逐字节一致（比较前去除检出时的 CR）。首轮打包曾混入旧版 real 报告，文件数 187 与实际 190 不符。使用同一版 Windows 报告重新打包后通过。原 35 题报告含时间戳，未进行跨系统逐字节比较。

隔离副本上的 wiki CLI 验证了 Sync → syncEntries → applyFilesAndDocs → UpsertDocs 和 MarkPossiblyStale → markStale → AppendLog。深度 1 和 4 分别重复输出，两次内容相同。Sync 深度 4 返回 116 条边，按上限省略 Mermaid，仍列出全部调用证据。

Linux 竞态全量首轮 19/20 包通过。internal/storage 中 TestConcurrentFirstOpen 的 8 个请求里 7 个因 SQLITE_BUSY 失败，未见 Go 数据竞争报告。e462207 将进程内同路径的初始化按序执行，保留跨进程版本复核和有限忙等待。原并发测试及新队列测试均在 Linux 竞态环境连续通过 5 次，整个 internal/storage 包也已复测通过。该处理只协调同一进程中的同一路径，不保证不同别名或不同进程间无锁争用。

开库修复后双平台普通和竞态各 20/20 包通过，两个目标的 go vet 均通过。Linux 来宾的 TestMixedIncrementalParity 曾触发 900 秒测试超时。全量重跑使用每包 3600 秒上限，保留全部 84 个源码与测试文件及混入的说明、三轮增量和对照重建，单项耗时 949.36 秒。未报告 Go 数据竞争。该时间包含 QEMU 模拟和竞态插桩，不能用来估算生产检索延迟。

正式二进制使用普通构建设置。本轮 Windows SHA-256 为 `E864783F479711DEB68D3E0F6D51F4CF1D93193C2E1C8D9C0406FDB11F616F96`，Linux 为 `F7302928DCA138FFB31CA3CB737E10CF9ED1D590B9957890E3ECAC17FAB0AA74`。构建时工作区包含尚未提交的修改，后续按提交重编译时 VCS 元数据可能不同。

## 整库导出与双语条件复核

Windows 两次执行全量普通与竞态测试，均通过 21 包。两个构建目标的 go vet 均通过。Linux QEMU 专项竞态覆盖 wikiexport、cmd、context、retrieval、scanner 和 storage，以及独立的 TestConditionsOutsideEncoding，未重跑其余包的全量竞态。更新章节引用和模块索引后，Linux 再次运行受影响的 wikiexport、cmd 普通与竞态测试以及三文件 CLI 构建与校验。Linux 的 HTTP 无凭据拒绝、STDIO 发现、配置权限和 usage 导出通过。

Windows 实际 STDIO 发现 9 个工具，在独立副本调用 kb_context 和 kb_session_close。第三方编写使用本机模拟 TLS 服务验证 503 和引用越界后的主备切换，未向外部供应商发送请求。未在日常项目库上构建。

| 隔离副本 | 输入文件 | 模块组 | 页面 | 卡片 | 首建 | 复跑 | 校验 |
|---|---:|---:|---:|---:|---:|---:|---:|
| Repo Wiki 工作区 | 336 | 62 | 37 | 249 | 21.52 s | 7.86 s | 6.85 s |
| encoding v0.5.4 | 84 | 15 | 10 | 61 | 2.72 s | 0.78 s | 0.83 s |

上述为离线单次实测，与其他测试并行，非吞吐基准。两个样例复跑均未改写文件，独立检查所有导航目标、文件引用和行号，最大生成文件分别为 161、152 行。测量发生在报告格式调整前。

交付程序采用普通构建，Windows SHA-256 为 `EFBCE3D28980E3A430E9F1BD8B1FA890AC17D4AE4B90814BAAB05FF7C36F7ED5`，Linux 为 `1FEF0D79B20CBB6AB1C940FAB1AE859CAB6412F07883549AAFBD5C27A13341FC`。

Linux QEMU 普通测试共 21/21 包通过。real、holdout、encoding 在同版源码和对应的报告格式下与 Windows 结果逐字节一致（比较时统一 LF）。报告统一紧凑格式后，Windows 全部四套重跑，逐字段比对除时间戳外一致，独立报告审计通过。Linux 另用最新源码和紧凑格式复核 real、encoding，通过逐字节比较。holdout 的跨平台对照使用压缩前格式。encoding 仅验证数据一致，其质量门槛仍失败。

## 真实网关与导出证据更新

[第六库生成记录](encoding-ai.md)包含本次实测。Windows 全量普通测试 21 包通过。Windows 与 Linux QEMU 上的 cmd、graph、wikiexport 均通过普通与竞态测试。两个目标 go vet 通过，Linux CLI 离线样例构建和校验通过。真实网关仅在 Windows 使用。本次 Windows 程序 SHA-256 为 `31C7470A57607F1B7D15B8DEA0B31CDE56618182198FB1985403BDC52C992984`，Linux 为 `DF78BEB9A19E227B0B6C46CA95C372B0DFC4E02C8771203427F278AE4DDEE1FE`。

## 并发调度与恢复复测

Windows 和 Linux amd64 的普通测试各通过 21 个包，Windows 竞态测试通过 21 包。Linux 在 QEMU 中实际运行。最后两次汇总输入调整后另测 cmd 和 wikiexport，两个平台均通过普通与竞态测试。两个目标均通过 go vet。Linux 全量竞态的慢项单列在[并发复测记录](parallel-audit.md)。

并发调度首版程序的 SHA-256 如下。

- Windows 为 `A25689963016C971C0C747183E82B03493A35F10119AA3ABA49AA4CC2BA9A041`。
- Linux 为 `0A13FB6B6C5B8E0F596587A7ECD1E5684762E48D373AEB7476ECD9970820AE77`。

## 预算与限流修订版

Windows 两次全量检查分别执行普通和竞态测试，均为 21 个包通过。Linux amd64 在 QEMU 内运行 cmd、wikiexport 两包普通及竞态二进制，均通过。两个目标均通过 go vet。本轮未在 Linux 重跑其他包。真实服务仅在 Windows 调用一次，见[修订版生成记录](parallel-audit.md)。

- Windows SHA-256 为 `84BDF0F11EEDD29823BBFDECD5AFE059C9B7A383C380C61D224409A9E56BBE6A`。
- Linux SHA-256 为 `BF7E1CA42007FA27EB9E016C4467456A65509D81933E2ABA60A0AE585E3A17A0`。

## 构建约束与交叉复核

Windows 普通和竞态测试分别通过 21 包。最后的局部复核修订后，Windows 和 QEMU 内的 Linux amd64 另测 cmd、wikiexport 两包的普通和竞态测试，两平台均通过 go vet。Linux 本轮也运行过 storage、graph、incremental 三包的普通和竞态测试。未重跑 Linux 全量套件。未找到指定的 Linux 提交脚本，使用 gofmt、行数、差异空白、身份与工作目录检查以及上述测试替代。

- Windows SHA-256 为 `DA0D27355115651C8A4DE2E8832170EAC2B1553192C5A4FC5D65669298D6E684`。
- Linux SHA-256 为 `A00742AB9ABC19428C7255DEADE3A76438575F06B752B98A0DF1725E60D6C96D`。

## v13 调用语境和 MCP 取证

Windows amd64 和 Linux amd64 的 go vet 通过。Windows 普通和竞态测试均通过 21 个包，最后一次用途核对调整后重跑 cmd 和 wikiexport 两包普通、竞态及 vet。实际 STDIO 客户端连接结果见[真实项目检索](../quality/真实项目检索.md)。HTTP 测试包含鉴权、请求大小、本地路径限制和并发客户端。

Linux amd64 在禁用外网的 QEMU 中分批运行。普通测试 21 包均通过，含 TestMixedIncrementalParity。竞态测试运行 graph、storage、incremental、cmd、wikiexport、mcp 六包，均通过。其他包本轮未在 Linux 做竞态测试。Linux 交付程序对独立三文件样例实际执行 wiki plan、离线构建、重复构建和 wiki check，首次写入 9 项，复跑未写入。真实第三方调度和独立题库命令在 Windows 执行，未复测两平台报告字节一致性。

- Windows SHA-256 为 `B8A1E8A78B3655F116B9D5EB3D67A85CB067EC6626498E0139CE07938039FAA6`。
- Linux SHA-256 为 `0DE8C8A8C16A4F4A49A8EC934BD4D9A40843AEDE0D05D6E7291CDD0AFF435E27`。

指定的 Linux 提交检查脚本在本机不可用。另行检查了 Git 根、身份、格式、变更行数与差异空白。

## 2026-12-20 语义评测与卡片入库

Linux 原生环境（Ubuntu 24.04、Go 1.27.4、GCC 13.3）离线执行 `go vet ./...` 与 `go test -count=1 ./...`，23 个测试包全部通过；`go run ./test/semantic/cmd/eval -check` 退出码 0（主集 48/48、留出集 24/24、诊断集 6/12）。需要临时仓库与数据库的测试在沙箱下默认 `/tmp` 会报 database file，本次改用工作区内临时目录后通过，属环境限制而非代码问题。未运行竞态测试，也未在 Windows 复测本轮新增内容。
