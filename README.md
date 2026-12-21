# Repo Wiki 2.0（Go 版）

面向多个 AI 编码代理的代码知识基础设施：源码扫描、结构化索引、中文全文检索、任务上下文组织与 MCP 服务。
设计规范见 [docs/architecture/REPO-WIKI-2.0.md](docs/architecture/REPO-WIKI-2.0.md) 与按议题拆分版 `docs/architecture/REPO-WIKI-2.0/`。
旧 Node.js 实现保存在 `legacy-js` 分支。

## 构建与运行

需要 Go 1.26 或更高版本、Git 和支持 CGO 的 C 编译器。Linux 可用 GCC，Windows 可用 MinGW-w64 或 Zig 0.14.1。运行时无需安装编译器。以下构建命令假设已按 `go.sum` 准备模块缓存。

Windows PowerShell 示例（Zig 已加入当前进程 PATH）

```powershell
$env:GOMODCACHE = Join-Path $env:TEMP 'rw-probe/gomod'
$env:GOCACHE = Join-Path $env:TEMP 'rw-probe/gocache'
$env:GOTOOLCHAIN = 'local'
$env:GOPROXY = 'off'
$env:CGO_ENABLED = '1'
$env:CC = 'zig cc'
$env:CXX = 'zig c++'
go build -o bin/repo-wiki.exe ./cmd/repo-wiki
.\bin\repo-wiki.exe init -repo D:\project
.\bin\repo-wiki.exe index -repo D:\project
```

Linux Bash 示例

```bash
export GOMODCACHE=/tmp/rw-probe/gomod GOCACHE=/tmp/rw-probe/gocache GOTOOLCHAIN=local GOPROXY=off CGO_ENABLED=1
go build -o bin/repo-wiki ./cmd/repo-wiki
./bin/repo-wiki init -repo /path/to/repo -config config.yaml
./bin/repo-wiki scan -repo /path/to/repo -config config.yaml
./bin/repo-wiki index -repo /path/to/repo -config config.yaml
./bin/repo-wiki migrate -project <project_id> -source /path/to/legacy-repo -config config.yaml
./bin/repo-wiki check -repo /path/to/repo -config config.yaml
./bin/repo-wiki hook install -repo /path/to/repo -config config.yaml
./bin/repo-wiki hook status -repo /path/to/repo
./bin/repo-wiki hook install -template -config config.yaml
./bin/repo-wiki hook status -template
./bin/repo-wiki serve -addr 127.0.0.1:21873 -config config.yaml
```

`serve` 默认以 STDIO 模式工作（供 IDE/本地客户端）；带 `-addr` 时启用 Streamable HTTP，必须配置 `auth_token`，未配置时拒绝启动。
`scan`、`index`、`sync` 和 MCP 增量索引通过 Git 列举工作区路径，用 v5 项目库保存的 Git 对象标识复用干净文件的哈希。脏文件、未跟踪文件和链接重新计算哈希。Git 不可用、仓库根目录不匹配或遇到子模块时回退目录扫描。输出中的 `scan.mode`、`reused` 和 `hashed` 分别表示扫描方式、复用数和重新计算数。同步阶段只对变更文件重建文档和解析图谱。文件记录、全文索引和图谱在同一事务中提交，数据库写入失败时保留上次成功的索引。

项目库升级到 v4 后首次同步会重新提取一次静态调用点。此后新增、移动或删除函数定义时，未变化的调用方可通过缓存重新关联。项目库 v9 会在首次同步时重新分析 Go 文件。显式包调用结合根 `go.mod` 模块路径、导入目录和别名匹配。修改模块名时重新分析 Go 调用，同一行不同包的同名调用分别缓存。Go 私有名称的调用候选限于同目录，此规则升级后首次同步会重建 Go 文件的调用边。未知接收者仍可能匹配多个同名导出方法。按包名或接收者定位声明时，支持 `包名.函数`、`类型.方法` 和 `包名.类型.方法`，不把不存在的限定名降级为同名搜索。

项目库 v10 将全文和图谱的单文件上限统一为 2 MiB。升级后第一次同步补建超过 512 KiB 且不超过 2 MiB 的文件，不需要手动清库。扫描可通过 `scan.max_file_bytes` 限制为更小的值。

`migrate` 将旧版 `wiki/` 知识库中的卡片、页面、记忆和模块索引导入当前项目，可重复执行。

`hook install|uninstall|status` 管理仓库的 Git `post-commit` 与 `post-merge` 钩子：提交或合并后用 Git 自己的变更列表跑增量 `sync`，数据目录和程序路径以绝对路径写进钩子，换工作目录也不会找错库；同步失败只打印提示、不影响提交；重复安装不会叠加，卸载会保留钩子里原有的其他内容。

加上 `-template` 则改管理全局模板目录：钩子写进 `~/.git-template/hooks` 并执行 `git config --global init.templateDir ~/.git-template`，之后 `git init` 或 `git clone` 新建的仓库会自动带上钩子，已有仓库仍需在仓库内单独安装。`hook status -template` 显示模板钩子和当前 `init.templateDir`；`hook uninstall -template` 移除模板里的受管段落并只清除指向该模板目录的全局配置，不影响用户自己的模板内容。注意另一项目的 `~/.dsh/skills/code-review/scripts/install-hooks.sh` 装的是 `pre-commit` 检查钩子，且只作用于指定仓库，两者互不覆盖；新建仓库若也要提交前检查，仍需对该仓库单独执行 `install-hooks.sh`。

钩子执行同步时把完整输出（含 `-debug` 调试行）追加到数据目录下的 `logs/hook.log`；同步失败时钩子仍以退出码 0 结束，只在标准错误打印一行提示。

## 调试

CLI 默认只输出简洁结果；需要排查时用 `-debug` 参数、环境变量 `RW_DEBUG=1` 或配置 `log_level: debug` 任意一种打开，调试行以 `[repo-wiki debug]` 开头写到标准错误，默认不输出、不影响正常结果。
## 三文件分发与网页管理

最终交付只需三个文件：`repo-wiki.bundle`（一个单文件包，内含 Linux 与 Windows 两个平台的程序）、`run.sh`（Linux）和 `run.bat`（Windows）。把三个文件放在同一目录即可分发：

- Linux 执行 `./run.sh`（宝塔入口同样调用它）；Windows 双击 `run.bat`。监听地址和端口只在两个脚本顶部定义（`PORT` 与 `LISTEN_ADDR`，当前为 `0.0.0.0:21873`），程序本身没有默认监听地址、配置文件也不接受该项；要改端口只改脚本这两行。脚本不接受端口参数，并会从单文件包中取出当前平台的程序到 `.repo-wiki-runtime/<系统>-<架构>/`（校验一致时复用），再从应用目录启动。
- 首次启动时若目录下没有 `config.yaml`，程序会自动生成一份权限仅当前账号可读写、带两个随机令牌的配置。终端只在这次启动打印访问地址和令牌；请保存好 `config.yaml` 或记录令牌，不要把令牌发给别人。
- 浏览器打开 `http://127.0.0.1:21873/admin`，用 `admin_token` 登录后可以：查看项目列表与索引文件/文档数量、新增项目（填服务器上的 Git 仓库根路径）、对项目执行增量扫描或重建索引、按关键字筛选和搜索知识文档。
- 同一端口的 `/mcp` 仍是 MCP 接口，但**只允许本机与局域网来源访问**：公网直连会被拒绝（403）；经反向代理转发的请求按代理转发的真实来源判断，真实来源在公网同样被拒绝。使用反向代理时请确保代理传递 `X-Forwarded-For`（多层代理取最右一项，即代理实际看到的来源）或 `X-Real-IP`，否则程序无法判断真实来源；也可以在代理层直接拒绝公网访问 `/mcp` 作为第二道限制。请求头需带 `Authorization: Bearer <auth_token>` 或 `X-API-Token: <auth_token>`（`config.yaml` 中的 `auth_token`）。
- 网页管理页对所有地址开放（包括公网和反向代理），登录只靠 `admin_token`；公网使用时请启用 HTTPS 并保管好令牌。
- 单文件包当前只包含 `linux-amd64` 与 `windows-amd64` 两个平台；其他系统或架构会收到明确的中文提示并退出。macOS 暂不支持。
- 重新打包：安装 Zig 后执行 `scripts/build-bundle.sh`，会重新交叉编译并生成 `repo-wiki.bundle`，脚本说明见 `scripts/README.md`。

## 配置

默认值见 `internal/config/config.go`。配置文件为 YAML，未知字段会被拒绝（旧版自动生成配置里的 `http_addr` 与 `retrieval.weights` 会被忽略，以便平滑升级）。HTTP 模式首次启动时会自动生成 `config.yaml`（含 `auth_token` 与 `admin_token`），权限仅当前账号可读写；已有配置缺令牌时会自动补写缺失项。Linux 也可手动 `chmod 600 config.yaml`。Windows 检查文件所有者与 DACL，只允许当前账号、SYSTEM 和本机 Administrators。手动创建新配置时先限制访问再填入令牌，例如在 PowerShell 中执行以下命令。

```powershell
New-Item -ItemType File -Path config.yaml -ErrorAction Stop
$account = [System.Security.Principal.WindowsIdentity]::GetCurrent().Name
icacls.exe config.yaml /inheritance:r /grant:r "${account}:(F)"
```

确认权限设置成功后编辑该文件。未配置时可直接使用 STDIO。
关键参数登记见 `docs/关键参数登记.md`。

## 目录

| 目录 | 职责 |
|---|---|
| `cmd/repo-wiki` | 命令行入口与子命令装配 |
| `internal/config` | 配置加载与校验 |
| `internal/model` | 共享数据结构 |
| `internal/security` | 路径与仓库根校验 |
| `internal/scanner` | 文件扫描、忽略规则、哈希、语言识别 |
| `internal/gitdiff` | Git 变更检测（工作区与提交间差异） |
| `internal/storage` | 项目注册表与每项目独立 SQLite/FTS5 |
| `internal/retrieval` | 中文规范化、排序、过滤、置信度 |
| `internal/context` | 任务上下文组织、预算与关系段 |
| `internal/graph` | 知识图谱静态分析（Tree-sitter 抽取、证据与置信状态） |
| `internal/lifecycle` | 知识生命周期（证据写入、冲突保留、状态流转、任务结束维护、版本回滚） |
| `internal/incremental` | 增量同步：按文件哈希只处理变化文件 |
| `internal/migrate` | 旧知识库迁移：卡片、页面、记忆与模块索引 |
| `internal/mcp` | MCP 工具（9 个，含任务结束维护）、Resources、Prompts |

同一 MCP 服务内，同项目的索引、维护和写入串行执行。不同项目共享 `max_concurrency` 个执行名额（默认 4）。`kb_index` 的 `status` 返回 `task.phase` 与 `task.waiting`。索引支持客户端取消，排队和执行共用 `task_timeout_seconds`（默认 300 秒），取消时索引事务回滚。独立进程间的写入仍由 SQLite 协调。

9 个 MCP 工具共用请求时限，排队、Git 子进程、索引和绑定请求的数据库操作会响应取消。文件系统调用等仍需等待底层返回。服务向标准错误输出 JSON 日志，包含追踪号、工具名、传输方式、有效的项目与工作区标识、耗时和结果。日志不记录参数正文、路径、令牌或异常详情。可将 `log_level` 设为 `debug`、`info`（默认）、`warn` 或 `error`。

## Git 工作区

对每个 Git Worktree 分别执行本地 `init -repo` 或 STDIO 的 `kb_project.init`，保存返回的 `project_id` 和 `workspace_id`。主工作区的两个标识相同。关联工作区共享卡片、页面和项目记忆，使用独立的 SQLite 文件保存源码、全文索引和图谱。工作区移除后会拒绝用旧标识访问。

CLI 扫描及检查用 `-repo` 指向具体工作区。MCP 的 `kb_project` 扫描和状态、`kb_index`、`kb_context`、`kb_changes`、`kb_graph`、`kb_session_close` 可带 `workspace_id`。省略时使用主工作区。知识维护仍属于项目，任一工作区关闭会话时可将共享知识标记为可能过期。

## 客户端工作流程

### 配套 Skill

将 [skills/repo-wiki](skills/repo-wiki/) 整个目录复制到客户端技能目录，保留 `SKILL.md`、`agents/` 和 `references/`。Codex 用户可放在 `$CODEX_HOME/skills/repo-wiki/`，未设置时放在 `~/.codex/skills/repo-wiki/`。仓库不会自动安装技能或修改客户端配置。

先连接 [Repo Wiki MCP](skills/repo-wiki/references/mcp.md)，再用 `$repo-wiki 查找当前项目的入口，给出调用点和证据缺口`。执行整库导出需要本机 CLI。可用 `$repo-wiki 只预览当前仓库的 Wiki 分组，不写文件，不调用模型`。详见[生成、交叉复核与验收](skills/repo-wiki/references/export.md)。

`kb_changes` 的 `impact` 只读预览按文档路径和 `source_files` 匹配，返回 `affected` 和未覆盖的 `gaps`。传入 `base`、`target` 可比较两个提交。工作区改名会检查新旧路径。使用 `kb_session_close` 后，命中来源的知识会标记为可能过期。显式指定 `changed_files` 时请同时传入改名前的路径。

## 有向调用查询

`kb_graph` 的 `action=impact` 向上找调用方，`deps` 向下找被调方。传 `node` 名称或精确 ID，`depth` 为 1–5，默认 2。返回的 `hops` 是各节点到最近起点的最短跳数。沿 `edges` 里的原始方向、文件和行号逐跳复核。同名歧义请用 ID 重查。未抽取到调用不能证明运行时不存在。

## 知识状态与历史

`kb_context` 使用项目库中的验证状态，提示可能过期的来源，排除已失效知识。设置 `include_history: true` 可按命中文档或相关文件的精确路径关联项目记忆及带有决策、复盘等标记的知识。历史摘要与核心摘录共用预算。项目记忆默认为待验证，`kb_memory` 的 `conflicts` 返回本项目未解决的记忆冲突。

项目库升级到 v6 后，知识正文、来源快照、版本和贡献日志在同一数据库事务中更新。回滚会产生新版本，旧库缺少来源快照时，原已验证记录恢复为待验证。`kb_maintenance` 回滚工具管理的卡片和页面会恢复磁盘正文，项目记忆以追加记录保留其他主题。文件通过同目录临时文件替换，磁盘与 SQLite 之间仍存在异常断电时的提交窗口。

## 语法树复用

同一进程的重复索引按项目库、工作区、语法和文件内容摘要复用 Tree-sitter 树。按最近使用顺序保留至多 128 棵树、合计 20 万个语法节点。命中后按当前路径重新提取符号和调用，CLI 的 `sync.ast_hits` 记录复用次数。进程退出后缓存清空。未变化的文件仍直接跳过解析。

MCP 服务最多缓存 128 份上下文，响应文本合计不超过 8 MiB。键包含项目、工作区、完整查询参数、源码和知识索引版本。v8 项目库使用事务内的版本计数识别其他进程的写入。源码变化仅使对应工作区失效，知识更新影响共享该知识的工作区。查询的是最近一次同步后的索引，工作区文件修改后需先同步。

## 检索与验证

`kb_context` 优先匹配原始大小写的函数名、静态调用方和全文索引。中文问句严格匹配失败后，按词组覆盖率补充候选，并使用常见技术词的英文别名。点名单个符号时声明优先于测试数据中的同名问句；配置键查使用点时会合并其驼峰字段名；调用方问句支持中英文问法。查询调用链时从命中的文件扩展一层静态调用，仍需核对同名符号。文件索引最多保存 4096 个规范化词元。

可选 AI 改写：在 `config.yaml` 设置 `retrieval.ai_rewrite: true` 并配置 `RW_AI_URL`、`RW_AI_MODELS`、`RW_AI_KEY` 环境变量后，`kb_context` 仅在纯代码没有可信结果时请求模型，把问题改写成最多 3 个检索词重试一次；模型不可用、超时或输出不合规则自动沿用原结果。默认关闭，纯代码验收指标不受影响。

问题明确指向 Go 声明或引用时，先对索引正文检索，再用 Go 语法树核对原始大小写、类型、字段、结构体标签、函数或实际引用。多名称查询合并各自的候选，同名声明参考其他指定符号所在文件的导入路径排序。每次最多核对 96 份候选、8 MiB 源码，注释和普通字符串不作为声明。普通全文检索仍可返回注释内容。

`kb_context.scope` 可以传入仓库相对路径，或用逗号组合 `path:internal/mcp,ext:go,kind:file`。各条件同时生效。`kind` 支持 file、card、page、memory。`module:billing` 匹配知识的模块标识和模块元数据登记的目录、以 `/**` 结尾的目录范围及关键文件。目录按路径段匹配。范围约束候选文档、历史文档和关系端点，正文内提到的路径和来源清单仍作为证据保留。非法条件会报错。

扫描默认忽略运行时数据目录。对于根目录含 `go.mod` 的项目，`internal/storage` 和 `pkg/storage` 下的直属普通 Go 文件会被索引，子目录和数据文件仍跳过。配置 `scan.extra_ignore_dirs: [storage]` 可完全跳过这些目录。

v7 项目库增加图谱节点名、路径和入边索引。查询按层读取相关边。首次新增文档跳过无索引的全文表删除。定位实现和配置时优先保留有定义或文件名证据的候选，因果问句也会检查已验证卡片的来源文件之间是否有静态调用。

[检索质量复测](docs/quality/检索质量评估.md) 记录 35 道题的指标、局限和复现方法。评测仅计前五位，各路径至多得分一次，并列出标注数决定的精度和召回上限。原题固定分母 Precision@5 为 22.86%，上限为 24%。另有 5 道多答案符号题与当前调用链的独立回归，不并入原题。用 `go run ./test/retrieval/cmd/eval tasks` 从标准输入汇总匿名任务 CSV，统计额外源码搜索次数和发现的遗漏。项目库 v11 支持按项目保留主动报告的任务统计。无报告时没有可用比例。用 `repo-wiki usage -action record` 在本地记录，`kb_project(action="stats")` 查看汇总。参见[两平台命令与计数口径](docs/quality/检索质量评估.md#本地按项目记录)。设计验收尚未全部完成。

当用户在 `kb_context` 中明确列出多个 Go 标识符时，已匹配的名字见 `task.related_symbols`，部分未匹配时返回 `gaps.status=partial`。查阅 `gaps.items[].symbol` 和 `symbol_not_matched` 可核对拼写、可见范围或索引进度。未命中不能证明符号不存在。

查 Go 工具注册和输入参数时，`kb_context` 可沿显式注册名定位同一包内的处理函数与入参类型。只找到部分绑定时查看 `registration_incomplete`。查询表或字段读写时可写 `表名.字段名`，静态 SQL 结果的 `why` 给出源码行。带上 `include_history=true` 可以查看已录入的相关决策及其证据状态。适用范围和示例见[实际开发问题回归](docs/quality/真实项目检索.md#实际开发问题回归)。

### 真实项目检索评测

在上述离线环境下运行 `go run ./test/retrieval/cmd/eval real`。评测器校验本机模块缓存中的 ZIP 与 `go.sum` 后，索引 UUID、OAuth2、MCP Go SDK 和本仓库的 Go 源码及同包测试。共 92 题和 24 条调用链。追加 `-check` 可执行分组回归检查。80 道正例的 Recall@5 为 98.75%，固定分母 Precision@5 为 70%（上限 70%）。其中至少有五个答案的 48 道题精度为 100%。12 道拒答和 24 条调用链均通过。验收测试还会从题库和返回路径独立复算报告。详见[题集、评分及复现](docs/quality/真实项目检索.md)。旧 35 题仍使用无参数的评测命令。

另有 `go run ./test/retrieval/cmd/eval holdout`，只运行此前未参与调优的 `golang.org/x/sys v0.49.0`。包括 48 道题和 10 条调用链。追加 `-check` 时对 40 道正例整体也要求 Precision@5 至少 85%。首测为 66.50%，修复后为 85.50%，Recall@5 为 98.75%。首测与复测的差异见[独立平台库复测](docs/quality/真实项目检索.md#独立平台库复测)。

## 测试

整库导出前，Windows amd64 本机和离线 QEMU 中的 Alpine Linux amd64 均已运行当时全部 20 个测试包。新增 wikiexport 后共 21 个测试包。Streamable HTTP 测试在临时端口用两条独立客户端会话分别通过 Bearer 和 X-API-Token 鉴权，并发写入同一项目。进程内按数据库路径排队初始化，在取得写锁后复核版本，首次切换 WAL 遇到忙锁会有限重试。

Windows 上已用 TRAE CN 客户端库及 Codex App Server 实测 STDIO 接入。Linux 来宾系统的竞态测试采用单独的 glibc 环境。Windows 本机使用测试专用链接设置通过 20 包竞态检测。详见[双平台验收记录](docs/verification/platforms.md)。

```bash
go vet ./...
go test ./...
go test -race ./...
```

## 离线调用图与可选 AI 说明

先对目标工作区运行 scan。输出是一份可复核的调用关系说明，整库导出见下一节。在同一数据目录下执行以下命令，默认只写标准输出。图中 N 编号对应文件和定义行，E 编号对应真实调用点。

```powershell
bin/repo-wiki.exe wiki -repo . -node Sync -mode impact -depth 3
bin/repo-wiki.exe wiki -repo . -node Sync -mode deps -depth 3 -json
```

需要 AI 草稿时，在进程环境里设置 RW_AI_URL（兼容 Chat Completions 的完整 HTTPS 地址）、RW_AI_MODELS（主模型、备用模型用英文逗号隔开）及服务需要的 RW_AI_KEY。确认服务有权接收符号名后，在第一条命令末尾加 `-ai`。该选项会把调用双方名称和闭包、异步或延迟标记按顺序发给该地址。符号名也可能涉及商业信息。每个模型最多等待 6 秒，不跟随重定向。超过 60 条边时只列调用点，省略 Mermaid 图并跳过 AI。调用对数据超过 16 KiB 时也跳过 AI。失败时保留本地图谱。草稿未核实，不能当作已验证证据，不自动写入项目库。普通 MCP 查询不触发模型。

第六项目的独立评测用 `go run ./test/retrieval/cmd/eval encoding`，加 `-check` 可执行质量门槛，目前未达标。

声明—证据层面的独立语义基准见[语义评测](docs/quality/语义评测.md)，运行 `go run ./test/semantic/cmd/eval -check`。主集 48 条、留出集 24 条、诊断集 12 条，分别报告准确率、误判和漏判；当前主集与留出集为 100%，但诊断集仅 50%，且判定器是本地关键词/正则启发式，不能代替人工语义抽查。

## 一次生成整库 Wiki 和知识卡片

在目标 Git 仓库根目录执行。预览不创建 Wiki，构建会同步当前工作区索引，校验重新核对源码、索引和生成物。用 `-project` 可替代 `-repo` 指定已注册的项目。

```powershell
bin/repo-wiki.exe wiki plan -repo .
bin/repo-wiki.exe wiki build -repo .
bin/repo-wiki.exe wiki check -repo .
```

从 `wiki/README.md` 浏览项目概述、模块页、静态调用图和知识卡片。每组生成概述、架构设计、技术栈和编码规范四张卡。少于三个不同来源的组只出卡，在 `insufficient_page_sources` 列出。预览仅计模块卡，构建时根据实际导入另生成跨模块依赖卡。导出为待验证材料，审核后才能通过知识写入流程入库。

审核入库使用 `bin/repo-wiki ingest -repo . -wiki ./wiki`，默认只预览每张卡片是新增、更新、未变还是与已验证知识冲突；确认后追加 `-apply` 才写入项目库并落盘。导出一律以 `pending_verification` 入库，不会自动标为 `verified`；与已验证知识冲突时保留原文并计数，可用 `kb_maintenance` 查看冲突与回滚版本。

重复构建会重新核验并渲染，只写有差异的文件。人工补充请放在 Markdown 末尾的 `<!-- human-edited: start id="note" -->` 和 `<!-- human-edited: end -->` 之间。标记外手改会阻止覆盖，退役的生成文件移入 `wiki/.archive`。敏感项目请先审查导出物再决定是否分享。

默认离线。如已获准向指定服务发送符号名，按上一节配置环境变量后运行 `bin/repo-wiki.exe wiki build -repo . -ai -workers 2`。同一 HTTPS 服务按主备顺序尝试两个模型，每组最多发送 12 个符号和 12 对调用名。并发参数为 1 到 8，受配置 max_concurrency 限制。整库单次请求超时默认为 15 秒，用 `-ai-timeout 25` 调整（1–60 秒）。每组最多一次调整，主备切换和空答补救共用这次机会。401 或 403 终止后续调度。429 暂停本次构建的所有新请求，按 Retry-After 或退避时间等候。并发上限减半，恢复时只放行一个探测请求，连续成功后逐步增加并发，连续两次探测仍限流则中断构建，保留合格进度。任务总时限包含等待时间。详见[生成与审核边界](docs/architecture/REPO-WIKI-2.0/10-有向图谱与模型调度.md)。

PowerShell 7 下可用下列方式临时设置密钥。先在当前进程设置 `RW_AI_URL` 和 `RW_AI_MODELS`，按服务实际提供的模型名选择主备。以下命令会在目标仓库生成文件。

```powershell
$env:RW_AI_KEY = Read-Host '网关密钥' -MaskInput
try {
    bin/repo-wiki.exe wiki build -repo . -ai -workers 4 -ai-timeout 20
} finally {
    Remove-Item Env:RW_AI_KEY
}
bin/repo-wiki.exe wiki check -repo .
```

`ai_dispatch` 汇总本次请求、实际并发峰值 `peak_parallel`、网关累计安排的暂停毫秒数 `cooldown_ms`、主备采纳数、失败原因和服务上报的 token 数。遇到 `ai_unavailable` 可重跑，完整的缓存命中不再请求模型。核查建议保持待验证，Go 分支和返回值仅在本地提取。详见[真实模型生成实测](docs/verification/encoding-ai.md)与[并发生成和边界复核](docs/verification/parallel-audit.md)。

## 让第三方模型撰写 Wiki 正文

先确认项目允许将 Go 源码片段发给所选服务。配置上一节的网关、模型和临时密钥后，选择以下命令。第一条只在本地预览分组，第二条会请求模型并产生用量。

```powershell
bin/repo-wiki.exe wiki plan -repo . -ai-source
bin/repo-wiki.exe wiki build -repo . -ai -ai-source -workers 4 -ai-timeout 50
```

单独使用 `-ai` 仍只发送符号和调用名称。搭配 `-ai-source` 时，各模块并行发送包名、最多 12 对静态调用名称和最多 9 个 Go 函数片段，代码正文共不超过 8500 字节。较长函数保留开头与不连续的尾部，分别放入 `code` 和 `tail`。注释和非空字符串值会被省略，但标识符、数值和实现仍可能敏感。范围内没有生产函数样本时可取测试样本。没有可用片段时沿用符号建议流程。

模块并行写完后，程序将草稿和对应证据发回同一网关逐节交叉复核，优先使用配置中的第二个模型。所有可写模块通过后再汇总，多组项目的总览也需复核。输入包括模块稿摘要、包级函数签名和跨目录静态调用。单个模块没有可用稿件时，仍可提供静态证据。`ai_overview_modules` 统计送入总览的模块稿数，`ai_articles` 统计已采用的结构化稿件数，含总览和可编写的模块。每份模块稿供页面及四张卡片复用，来源不足三份的目录仍只出卡。模型引用编号，程序回填本地位置。未开启 AI 的后续构建可继续复用有效稿件。详见[源码编写模式](docs/architecture/REPO-WIKI-2.0/10-有向图谱与模型调度.md)。

七段正文首轮默认预算 4096 tokens。空答或截断时只补一次，改用更短的写作要求，优先备用模型，预算最多 6144。可用 `-ai-output-tokens` 将上限改为 1024–8192，首轮取上限与 4096 的较小值。已合格的草稿继续复用。

`-ai-reasoning-tokens` 默认为 0，请求关闭推理。正值 1–4096 指定另加的推理预算，-1 仅发送总额度。实际分配由网关决定。明确拒绝推理参数时，程序用剩余的一次机会改用兼容请求。统计只记录服务上报的 `completion_tokens` 和 `reasoning_tokens` 等计数，不存推理原文。推理可能已包含在输出计数内。

模块缺稿、复核不通过、调度过程中取消或任务超时，已经完成的合格稿件会保存到 `wiki/.ai-progress.json`。用相同模型配置和授权参数重新构建，程序重新核对内容摘要、引用和服务标识后复用，发布成功后清理进度文件。离线构建和 `wiki check` 不读取中断稿。

`ai_reviewed`、`ai_revised`、`ai_review_reused` 和 `ai_review_unavailable` 分别记录本轮审校、修订、复用审校、缺少复核的稿数。首次完整生成七段稿通常每稿两次请求，失败调整和限流等待另计。主备可落到同一后端，交叉复核不会把知识自动标记为已验证。

项目库 v13 在 Go 构建条件基础上保存调用语境。升级后首次同步重建旧图谱，Wiki 的生产调用和示例按本机默认构建选取。总览分开列出未参与构建的文件和生产模块，章节来源靠近正文，调用图另附调用行。示例由源码签名生成，导出时不执行目标代码。

### 模型如何取得证据

本地程序读取源码、索引与草稿。调度器在进程内通过 MCP 的 `resources/read` 取得本任务的只读证据，再由 HTTPS 客户端发给指定网关。第三方模型没有文件、数据库或公开 MCP 会话的访问接口。启用 `-ai-source` 会外发代码片段、标识符、签名和复核材料，使用前须确认授权。该机制不限制另有本机文件权限的编码工具。

`ai_dispatch.mcp_resource_reads` 记录取证次数，重试可复用同一份证据。项目图谱用 `call_mode` 标注 Go 闭包体、异步和延迟调用。总览按包和调用点匹配来源，入口示例排除内部包。复核会检查分支、可变容量分配、方法接收者和部分跨节用途冲突。详见[实测与限制](docs/verification/parallel-audit.md)。
