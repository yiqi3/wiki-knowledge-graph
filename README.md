# Repo Wiki 2.0

> 面向多个 AI 编码代理的代码知识基础设施：源码扫描、结构化索引、中文全文检索、任务上下文组织、知识图谱与 MCP 服务。

Repo Wiki 把仓库源码整理成可检索、可验证、可持续维护的项目知识，并通过 MCP 提供给 AI 编码代理使用。它的目标工作流是：**源码 → 结构化知识 → AI 使用 → 代码变更 → 知识更新 → 下一个 AI 使用**。

- 离线可用：扫描、索引、检索与调用图分析默认不联网、不调用模型。
- 多仓库隔离：每个项目独立 SQLite/FTS5 库，项目数据存放在各自仓库根目录的 `wiki/`，支持 Git Worktree 与多个项目并行。
- 有证据的知识：知识写入带来源与状态，保留历史版本，冲突不覆盖已验证内容。
- 可增量：按文件哈希与 Git 变更只处理变化文件，提交/合并后可由 Git 钩子自动同步。

旧 Node.js 实现保存在 `legacy-js` 分支；`main` 与 `go` 分支是 Go 版，始终指向同一提交。

---

## 目录

- [快速开始](#快速开始)
- [核心功能](#核心功能)
- [Git 钩子与自动同步](#git-钩子与自动同步)
- [部署与分发](#部署与分发)
- [配置与调试](#配置与调试)
- [客户端接入](#客户端接入)
- [目录结构](#目录结构)
- [测试与验收](#测试与验收)
- [文档](#文档)
- [许可证与 AI 使用声明](#许可证与-ai-使用声明)

## 快速开始

需要 Go 1.26 或更高版本、Git，以及支持 CGO 的 C 编译器（Linux 用 GCC，Windows 用 MinGW-w64 或 Zig 0.14.1）。运行时无需编译器。

### Linux / macOS 终端

```bash
export GOMODCACHE=/tmp/rw-probe/gomod GOCACHE=/tmp/rw-probe/gocache GOTOOLCHAIN=local GOPROXY=off CGO_ENABLED=1
go build -o bin/repo-wiki ./cmd/repo-wiki

./bin/repo-wiki init  -repo /path/to/repo -config config.yaml
./bin/repo-wiki scan  -repo /path/to/repo -config config.yaml
./bin/repo-wiki index -repo /path/to/repo -config config.yaml
./bin/repo-wiki hook install -repo /path/to/repo -config config.yaml
./bin/repo-wiki hook status  -repo /path/to/repo
./bin/repo-wiki hook install -template -config config.yaml
./bin/repo-wiki hook status  -template
./bin/repo-wiki serve -addr 127.0.0.1:21873 -config config.yaml
```

### Windows PowerShell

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

`serve` 默认以 STDIO 模式工作（供 IDE/本地客户端）；带 `-addr` 时启用 Streamable HTTP，必须配置 `auth_token`，否则拒绝启动。

常用命令：`init` 注册项目、`scan`/`index`/`sync` 增量同步、`check` 查看工作区变更、`hook` 管理 Git 钩子、`migrate` 导入旧版 `wiki/`、`wiki plan|build|check` 整库导出、`ingest` 审核入库、`serve`/`web` 启动服务。

### 克隆本仓库后重建知识库

`wiki/project.db`（运行数据库，每次 `kb_*` 查询都会被改写）和 `.git/repo-wiki-project-id`（在 `.git/` 内）不随仓库分发；知识卡片 `wiki/knowledge/`、页面 `wiki/zh/`、`wiki/graph.json`、`wiki/manifest.json` 在版本库里。新克隆的仓库按两步重建后才能用 MCP 查图谱：

```bash
./bin/repo-wiki init  -repo <仓库根> -config config.yaml   # 生成新的 .git/repo-wiki-project-id
./bin/repo-wiki index -repo <仓库根> -config config.yaml    # 由已提交的卡片/图谱与源码重建 wiki/project.db
cat <仓库根>/.git/repo-wiki-project-id                      # 以后 kb_* 调用带的 project_id
```

只想读知识卡片与页面，不需要这两步。

## 核心功能

### 检索与任务上下文

`kb_context` 组织任务上下文：优先匹配函数名、静态调用方与全文索引，中文问句在严格匹配失败后按词组覆盖率补充候选，并支持常见技术词的英文别名。返回七段结构：核心知识、相关文件、关系、历史、缺口、置信度与预算。

- 点名单个符号时声明优先于测试数据中的同名问句；调用方问句支持中英文问法。
- `scope` 支持仓库相对路径或组合条件，例如 `path:internal/mcp,ext:go,kind:file`；`kind` 支持 file、card、page、memory。
- 可选 AI 改写：`config.yaml` 设置 `retrieval.ai_rewrite: true` 并配置 `RW_AI_URL`、`RW_AI_MODELS`、`RW_AI_KEY` 后，仅在纯代码没有可信结果时把问题改写成最多 3 个检索词重试一次；默认关闭。

### 知识图谱与有向调用

静态分析抽取文件、符号节点与 defines、calls 边，支持 Go 模块路径、导入目录与别名匹配。已支持的语言：Go、JavaScript、TypeScript、Python、PHP、Java、C#、Scala、Rust、C、C++、Ruby、Bash、Haskell；YAML、JSON、XML、HTML、CSS、TOML 只生成文件节点，不抽取符号与调用边。`kb_graph` 的 `action=impact` 向上找调用方，`deps` 向下找被调方，`depth` 为 1–5；`direct: true` 只看直接调用方。默认只返回 `files` 按文件汇总一跳直接与多跳间接命中的节点数及 `summary` 命中计数，便于改代码前筛选影响面；需要逐跳核对时显式传 `full: true` 获取 `nodes`、`edges`、`hops`。未抽取到调用不能证明运行时不存在。

改已有函数/方法/类定义前先查 `kb_graph impact`，改完用 `kb_changes impact` 复核；新增文件/新符号、测试、文档配置、纯注释与字符串/空白改动豁免。`kb_graph` 的 `impact`/`deps`（含未命中）与 `kb_changes impact` 会把调用摘要写入 `.git/repo-wiki/graph-usage.jsonl`，`scripts/check-graph-usage.sh` 在提交前按 diff 行号与图谱符号区间求交核验证据，缺证据阻塞；证据文件未生成时跳过。未命名节点先按全名重查一次，仍未命中按源码继续。

触发条件、豁免与机械检查详见 `AGENTS.md` 与 `scripts/README.md`；检查已接入提交前脚本。

```bash
./bin/repo-wiki wiki -repo . -node Sync -mode impact -depth 3
./bin/repo-wiki wiki -repo . -node Sync -mode deps -depth 3 -json
```

### 知识生命周期

四种知识状态：已验证、待验证、可能过期、已失效。写入必须带证据与状态，标为 `verified` 必须提供 `source_files`；与已验证知识冲突时保留原文并记录冲突，等待确认。更新自动保存历史版本，回滚保留回滚前版本。项目知识与用户记忆严格隔离。

### 增量同步

`scan`、`index`、`sync` 与 MCP 增量索引通过 Git 列举工作区路径，用项目库保存的 Git 对象标识复用干净文件的哈希；脏文件、未跟踪文件与链接重新计算。Git 不可用、仓库根不匹配或遇到子模块时回退目录扫描。输出中的 `scan.mode`、`reused`、`hashed` 分别表示扫描方式、复用数与重新计算数。文件记录、全文索引与图谱在同一事务中提交，失败时保留上次成功的索引。

### 整库 Wiki 导出

```bash
./bin/repo-wiki wiki plan  -repo .
./bin/repo-wiki wiki build -repo .
./bin/repo-wiki wiki check -repo .
```

从 `wiki/README.md` 浏览项目概述、模块页、静态调用图与知识卡片。每组生成概述、架构设计、技术栈、编码规范四张卡；少于三个不同来源的组只出卡。导出为待验证材料，审核后才能入库：

```bash
./bin/repo-wiki ingest -repo . -wiki ./wiki          # 预览新增/更新/冲突
./bin/repo-wiki ingest -repo . -wiki ./wiki -apply   # 确认后写入
```

重复构建只写有差异的文件。人工补充请放在 `<!-- human-edited: start id="note" -->` 与 `<!-- human-edited: end -->` 之间，标记外手改会阻止覆盖，退役文件移入 `wiki/.archive`。

### 可选 AI 撰写

默认离线。需要模型草稿时在进程环境设置 `RW_AI_URL`（兼容 Chat Completions 的完整 HTTPS 地址）、`RW_AI_MODELS`（主、备模型逗号分隔）与 `RW_AI_KEY`：

```bash
./bin/repo-wiki wiki build -repo . -ai -workers 2
./bin/repo-wiki wiki build -repo . -ai -ai-source -workers 4 -ai-timeout 50
```

`-ai` 只发送符号名与调用对；`-ai-source` 额外发送包名与最多 9 个 Go 函数片段（注释与非空字符串值会省略，但标识符、数值与实现仍可能敏感）。草稿未核实，不自动写入项目库。模型证据通过进程内只读 MCP 资源交给调度器，第三方模型没有文件、数据库或公开 MCP 会话的访问接口。详见[模型调度设计](docs/architecture/REPO-WIKI-2.0/10-有向图谱与模型调度.md)。

## Git 钩子与自动同步

`hook install|uninstall|status` 管理仓库的 Git `post-commit` 与 `post-merge` 钩子：提交或合并后用 Git 自己的变更列表跑增量 `sync`。

- 钩子中写入程序与配置的**绝对路径**，换目录运行也不会找错数据目录。
- 同步失败只打印一行提示，不影响提交（退出码 0）。
- 重复安装不会叠加；卸载保留钩子里原有的其他内容。
- 支持 Worktree：钩子写在公共元数据目录，所有工作区共用。

### 新建仓库自动带钩子

加上 `-template` 管理全局模板目录：钩子写进 `~/.git-template/hooks` 并执行 `git config --global init.templateDir ~/.git-template`，之后 `git init` 或 `git clone` 新建的仓库会自动带上钩子。

```bash
./bin/repo-wiki hook install   -template -config config.yaml
./bin/repo-wiki hook status    -template
./bin/repo-wiki hook uninstall -template
```

`hook uninstall -template` 只移除模板里的受管段落，并只清除指向该模板目录的全局配置，不影响用户自己的模板内容。已有仓库仍需在仓库内单独执行 `hook install`。

另一个项目的 `~/.dsh/skills/code-review/scripts/install-hooks.sh` 装的是 `pre-commit` 检查钩子，且只作用于指定仓库，两者互不覆盖；新建仓库若也要提交前检查，仍需对该仓库单独执行 `install-hooks.sh`。

钩子执行同步时把完整输出（含 `-debug` 调试行）追加到仓库的 `.git/repo-wiki/hook.log`；同步失败时钩子仍以退出码 0 结束，只在标准错误打印一行提示。钩子里的 `sync -repo` 优先按仓库内项目标记直接打开 `wiki/project.db`，不再为同步读写全局注册表。

## 部署与分发

最终交付只需三个文件：`repo-wiki.bundle`（单文件包，内含 Linux 与 Windows 两个平台的程序）、`run.sh`（Linux）与 `run.bat`（Windows）。把三个文件放在同一目录即可分发：

- Linux 执行 `./run.sh`（宝塔入口同样调用它）；Windows 双击 `run.bat`。监听地址和端口只在两个脚本顶部定义（`PORT` 与 `LISTEN_ADDR`，当前为 `0.0.0.0:21873`），程序本身没有默认监听地址，配置文件也不接受该项；要改端口只改脚本这两行。
- 脚本不接受端口参数，会从单文件包中取出当前平台的程序到 `.repo-wiki-runtime/<系统>-<架构>/`（校验一致时复用），再从应用目录启动。
- 首次启动时若目录下没有 `config.yaml`，程序会自动生成一份权限仅当前账号可读写、带两个随机令牌的配置。终端只在这次启动打印访问地址和令牌；请保存好 `config.yaml` 或记录令牌，不要把令牌发给别人。
- 单文件包当前只包含 `linux-amd64` 与 `windows-amd64` 两个平台；其他系统或架构会收到明确的中文提示并退出。macOS 暂不支持。
- 重新打包：安装 Zig 后执行 `scripts/build-bundle.sh`，会重新交叉编译并生成 `repo-wiki.bundle`，脚本说明见 [scripts/README.md](scripts/README.md)。

### 网页管理

浏览器打开 `http://127.0.0.1:21873/admin`，用 `admin_token` 登录后可以：查看项目列表与索引文件/文档数量、新增项目（填服务器上的 Git 仓库根路径）、对项目执行增量扫描或重建索引、按关键字筛选和搜索知识文档。

### MCP 访问限制

同一端口的 `/mcp` 只允许本机与局域网来源访问：公网直连会被拒绝（403）；经反向代理转发的请求按代理转发的真实来源判断，真实来源在公网同样被拒绝。使用反向代理时请确保代理传递 `X-Forwarded-For`（多层代理取最右一项）或 `X-Real-IP`，否则程序无法判断真实来源；也可以在代理层直接拒绝公网访问 `/mcp` 作为第二道限制。请求头需带 `Authorization: Bearer <auth_token>` 或 `X-API-Token: <auth_token>`（`config.yaml` 中的 `auth_token`）。

网页管理页对所有地址开放（包括公网和反向代理），登录只靠 `admin_token`；公网使用时请启用 HTTPS 并保管好令牌。

## 配置与调试

默认值见 `internal/config/config.go`。配置文件为 YAML，未知字段会被拒绝（旧版自动生成配置里的 `http_addr` 与 `retrieval.weights` 会被忽略，以便平滑升级）。HTTP 模式首次启动时会自动生成 `config.yaml`（含 `auth_token` 与 `admin_token`），权限仅当前账号可读写；已有配置缺令牌时会自动补写缺失项。Linux 也可手动 `chmod 600 config.yaml`。Windows 检查文件所有者与 DACL，只允许当前账号、SYSTEM 和本机 Administrators。

手动创建新配置时先限制访问再填入令牌，例如在 PowerShell 中执行：

```powershell
New-Item -ItemType File -Path config.yaml -ErrorAction Stop
$account = [System.Security.Principal.WindowsIdentity]::GetCurrent().Name
icacls.exe config.yaml /inheritance:r /grant:r "${account}:(F)"
```

确认权限设置成功后编辑该文件。未配置时可直接使用 STDIO。关键参数登记见 [docs/关键参数登记.md](docs/关键参数登记.md)。

### 调试开关

CLI 默认只输出简洁结果。需要排查时，以下任意一种方式打开调试：

- 命令行参数 `-debug`；
- 环境变量 `RW_DEBUG=1`；
- 配置文件 `log_level: debug`。

打开后调试行以 `[repo-wiki debug]` 开头写到标准错误，默认不输出、不影响正常结果。MCP 服务向标准错误输出 JSON 日志，包含追踪号、工具名、传输方式、有效的项目与工作区标识、耗时和结果，不记录参数正文、路径、令牌或异常详情；`log_level` 可设为 `debug`、`info`（默认）、`warn` 或 `error`。

## 客户端接入

### 配套 Skill

将 [skills/repo-wiki](skills/repo-wiki/) 整个目录复制到客户端技能目录，保留 `SKILL.md`、`agents/` 与 `references/`。Codex 用户可放在 `$CODEX_HOME/skills/repo-wiki/`，未设置时放在 `~/.codex/skills/repo-wiki/`。仓库不会自动安装技能或修改客户端配置。

先连接 [Repo Wiki MCP](skills/repo-wiki/references/mcp.md)，再用 `$repo-wiki 查找当前项目的入口，给出调用点和证据缺口`。执行整库导出需要本机 CLI。详见[生成、交叉复核与验收](skills/repo-wiki/references/export.md)。

### 公开 MCP 工具（9 个）

`kb_context`、`kb_project`、`kb_changes`、`kb_knowledge_write`、`kb_memory`、`kb_graph`、`kb_index`、`kb_maintenance`、`kb_session_close`。工具名与参数以 `internal/mcp/inputs.go` 为准。

同一 MCP 服务内，同项目的索引、维护和写入串行执行；不同项目共享 `max_concurrency` 个执行名额（默认 4）。`kb_index` 的 `status` 返回 `task.phase` 与 `task.waiting`。索引支持客户端取消，排队和执行共用 `task_timeout_seconds`（默认 300 秒），取消时索引事务回滚。

### Git 工作区

对每个 Git Worktree 分别执行本地 `init -repo` 或 STDIO 的 `kb_project.init`，保存返回的 `project_id` 与 `workspace_id`。主工作区的两个标识相同。项目库、知识卡片、页面、项目记忆和工作区快照存放在主仓库根目录的 `wiki/`（`project.db`、`knowledge/`、`memory/`、`snapshot-<workspace_id>.db`）；关联工作区使用独立快照保存源码、全文索引和图谱，共享项目知识。工作区移除后会拒绝用旧标识访问。

## 目录结构

每个项目的数据在仓库根目录 `wiki/` 下；服务端 `data_dir`（默认 `.repo-wiki-data`）只保存全局 `registry.db`、日志和钩子配置。旧版本位于 `data_dir/projects/<project_id>/` 的数据会在首次打开项目时自动迁移到仓库 `wiki/`。删除项目只清理运行数据，保留同一目录下的整库导出产物。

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
| `internal/lifecycle` | 知识生命周期（证据写入、冲突保留、状态流转、版本回滚） |
| `internal/incremental` | 增量同步：按文件哈希只处理变化文件 |
| `internal/migrate` | 旧知识库迁移 |
| `internal/mcp` | MCP 工具、Resources、Prompts |
| `internal/web` | 网页管理页 |
| `internal/wikiexport` | 整库 Wiki 与卡片导出 |
| `internal/ingest` | 导出物审核入库 |
| `internal/usage` | 检索行为匿名统计 |
| `skills/repo-wiki` | 配套客户端 Skill |
| `docs/` | 设计、质量与验收文档 |
| `test/` | 验收、检索与语义评测 |

## 测试与验收

```bash
go vet ./...
go test ./...
go test -race ./...
```

检索评测：

```bash
go run ./test/retrieval/cmd/eval real      # 92 题 + 24 条调用链，-check 执行回归检查
go run ./test/retrieval/cmd/eval holdout   # 48 题 + 10 条调用链，未参与调优
go run ./test/retrieval/cmd/eval encoding  # 第六项目，-check 执行质量门槛
go run ./test/semantic/cmd/eval -check     # 语义基准
```

双平台实测记录见 [docs/verification/platforms.md](docs/verification/platforms.md)，检索指标与复现方法见 [docs/quality/检索质量评估.md](docs/quality/检索质量评估.md)、[docs/quality/真实项目检索.md](docs/quality/真实项目检索.md) 与[检索基线对比表](docs/quality/检索基线对比表.md)。

## 文档

完整文档索引见 [docs/README.md](docs/README.md)：

- [设计原文](docs/architecture/REPO-WIKI-2.0.md) 与[按议题拆分版](docs/architecture/REPO-WIKI-2.0/README.md)
- [检索质量](docs/quality/检索质量评估.md)、[真实项目检索](docs/quality/真实项目检索.md)、[语义评测](docs/quality/语义评测.md)
- [双平台验收](docs/verification/platforms.md)、[并发与边界复核](docs/verification/parallel-audit.md)
- [关键参数登记](docs/关键参数登记.md)

## 许可证与 AI 使用声明

本项目以 **GNU Affero General Public License v3.0（AGPL-3.0）** 开源，许可证正文见 [LICENSE](LICENSE)。

作者同时声明：不授权将本项目源码、文档及其衍生作品用于任何 AI 模型的训练或微调，也不允许 Claude（Anthropic）及其相关产品使用本项目。该声明是作者的意愿表达，**不是 AGPL-3.0 的附加许可条款**，不改变 AGPL-3.0 授予使用者的权利；详见 [AI-TRAINING.md](AI-TRAINING.md)。仓库根目录的 [robots.txt](robots.txt) 与 [ai.txt](ai.txt) 提供同样的爬虫与训练信号。
