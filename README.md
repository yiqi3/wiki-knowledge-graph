# Repo Wiki 2.0（Go 版）

面向多个 AI 编码代理的代码知识基础设施：源码扫描、结构化索引、中文全文检索、任务上下文组织与 MCP 服务。
设计规范见 [docs/architecture/REPO-WIKI-2.0.md](docs/architecture/REPO-WIKI-2.0.md) 与按议题拆分版 `docs/architecture/REPO-WIKI-2.0/`。
旧 Node.js 实现保存在 `legacy-js` 分支。

## 构建与运行

```bash
go build -o bin/repo-wiki ./cmd/repo-wiki
./bin/repo-wiki init -repo /path/to/repo -config config.yaml
./bin/repo-wiki scan -repo /path/to/repo -config config.yaml
./bin/repo-wiki index -repo /path/to/repo -config config.yaml
./bin/repo-wiki migrate -project <project_id> -source /path/to/legacy-repo -config config.yaml
./bin/repo-wiki check -repo /path/to/repo -config config.yaml
./bin/repo-wiki serve -addr 127.0.0.1:21873 -config config.yaml
```

`serve` 默认以 STDIO 模式工作（供 IDE/本地客户端）；带 `-addr` 时启用 Streamable HTTP，必须配置 `auth_token`，未配置时拒绝启动。
`index` 与 `scan` 走增量同步：未变化文件不重读、不重建文档、不重解析图谱；`migrate` 把旧版 `wiki/` 知识库（卡片、页面、记忆、模块索引）导入当前项目，可重复执行。
`run.sh` 是宝塔面板启动入口，端口由命令行参数传入，默认 `0.0.0.0:21873`（不占用旧版 9112）。

## 配置

默认值见 `internal/config/config.go`；配置文件为 YAML，权限须为 0600，未知字段会被拒绝。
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

## 测试

```bash
go vet ./...
go test ./...
go test -race ./...
```