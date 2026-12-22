# 功能A（全量重建与真实清理候选）独立验收记录

- 验收任务：task-4；验收者：rebuild-verify（独立于实现者 task-1）
- 验收对象：`kb_index` 的 `full`/`rebuild` 全量重建、`kb_maintenance` 的 `cleanup` 真实候选
- 仓库：/root/wiki-knowledge-graph，基线提交 `268c4f8` + 实现者未提交改动
- 验收测试位置：`test/acceptance/rebuild/`（黑盒：仅通过 MCP 工具调用与 SQLite 只读核对，不引用 internal 实现逻辑）
- 离线环境：`GOMODCACHE=/tmp/rw-probe/gomod GOCACHE=/tmp/rw-probe/gocache GOTOOLCHAIN=local GOPROXY=off`

## 1. 验收结论

**通过（功能A 全部 4 项验收点通过）**；存在已知限制与若干非阻塞观察项，见第 4 节。

| 验收点 | 结论 | 证据 |
|---|---|---|
| (1) full/rebuild 真正全量重建 | 通过 | `TestFullRebuildModeAndState`、`TestFullRebuildDiscardsStaleDerivedRows`、`TestFullRebuildReanalyzesUnchangedFiles` |
| (2) cleanup 真实候选且 dry_run 不删除 | 通过 | `TestCleanupFindsMissingSourceDocs`、`TestCleanupAfterRebuildAndPathEscape` |
| (3) 重建后检索不重复、不遗漏、无旧内容 | 通过 | `TestRebuildRetrievalFreshUniqueComplete`、`TestRebuildEmptyRepoClearsOnlyDerivedData` |
| (4) 既有测试不回归 | 通过 | `go vet ./...`、`go test ./...`（除另行开发中的 `test/acceptance/isolation`） |
| 工具名与入参 schema 不变 | 通过 | `TestToolSchemaStable`（对照 `testdata/tool_schema.golden.json`）；`inputs.go`/`tools.go` 相对 HEAD 无改动 |

## 2. 验收测试清单（test/acceptance/rebuild）

- `helpers_test.go`：内存 MCP 客户端、临时 Git 仓库、`kb_project` 工具调用封装。
- `snapshot_test.go`：项目库直查、用户知识全表快照、源码派生数据快照、FTS 与图谱一致性断言。
- `rebuild_test.go`：
  - `TestFullRebuildModeAndState`：预置卡片（更新两次形成 v1/v2）、页面、记忆、mark_stale；返回 `mode=full`、`action` 回显；清空计数等于重建前行数；重建后用户知识、`doc_meta`、`doc_versions`、`knowledge_log`、`knowledge_conflicts` 快照逐字节不变；已删文件全文不可检索；files 与图谱文件节点只剩当前源码；符号唯一；重复 `rebuild` 派生数据快照完全一致。
  - `TestFullRebuildDiscardsStaleDerivedRows`：直接向库注入幽灵 `files`、幽灵 `file` 文档、无主 FTS 行、幽灵图谱节点与旧边；full 后全部清除、计数准确，用户知识与其 FTS 行不受影响。
  - `TestFullRebuildReanalyzesUnchangedFiles`：增量阶段未变文件 a.go 的调用边由调用点缓存重连；full 后重新解析 a.go，对新增 c.go helper 建出唯一调用边。
- `cleanup_test.go`：
  - `TestCleanupFindsMissingSourceDocs`：检出从未存在来源、删除后失效来源、多来源中部分失效（只列失效项且保序）；有效来源、无来源知识、`file` 文档不入候选；`dry_run=true`；docs/files 行数、用户知识快照、物理知识文件均不变；重复调用结果稳定。
  - `TestCleanupAfterRebuildAndPathEscape`：含 `../outside.go` 的来源判为失效；删除 main.go 并 full 重建后卡片保留且成为候选。
- `retrieval_test.go`：
  - `TestRebuildRetrievalFreshUniqueComplete`：删除/修改/新增源码后 full；每份源码与保留卡片在 docs 与 docs_fts 恰好一条；FTS 与 docs 一一对应；旧标识 `vanishedToken` 在 kb_context 返回 `not_found`；新内容 `freshMarker`、新文件 `newFileToken` 可检索；同一路径不重复出现；重复 rebuild 后同一查询结果完全一致。
  - `TestRebuildEmptyRepoClearsOnlyDerivedData`：仓库清空后 full，files/docs(源码)/graph 清零、用户卡片与检索保留。
- `schema_test.go`：9 个公开工具的名称、描述与 inputSchema 与基线 `testdata/tool_schema.golden.json` 完全一致。

## 3. 实际运行命令与结果

```bash
export GOMODCACHE=/tmp/rw-probe/gomod GOCACHE=/tmp/rw-probe/gocache GOTOOLCHAIN=local GOPROXY=off
cd /root/wiki-knowledge-graph
go build ./...            # build_ok
go vet ./...              # vet_ok（退出码 0）
go test ./test/acceptance/rebuild -count=1 -v
# 8 个用例全部 PASS，ok repo-wiki/test/acceptance/rebuild 1.812s
go test -race ./test/acceptance/rebuild -count=1
# ok repo-wiki/test/acceptance/rebuild 7.210s
go test ./... -count=1
# internal 各包与 test/acceptance/rebuild、test/acceptance/quality 全部 ok
# 唯一失败：test/acceptance/isolation（见第 4 节，属其他验收范围，不在功能A改动内）
```

重建后既有实现包单测（实现者补充）也全部通过：`internal/incremental`（含 `rebuild_test.go`）、`internal/lifecycle`（含 `cleanup_test.go`）、`internal/storage`（含 `source_data_test.go`）、`internal/mcp`（含 `rebuild_cleanup_test.go`）。

## 4. 已知限制与问题清单

### 已由实现者声明的限制（验收确认存在，不判失败）
1. `kb_maintenance cleanup` 的 `dry_run` 恒为 true，无实际删除动作；与任务要求「dry_run=true 时不删除」一致。
2. `ClearSourceData` 与 `Sync` 非跨表原子：若清空后同步失败，源码派生数据暂时为空，需重新执行 `full`/`rebuild` 恢复。验收测试中未复现失败路径。

### 非阻塞观察
3. `maintenanceConsistency` 的 `missing_sources` 仍恒为空数组（历史遗留逻辑，仅做 `filepath.Abs` 校验）；不影响本任务，但字段语义名不副实，建议后续统一到 cleanup 的检测逻辑。
4. 全量 `go test ./...` 中 `test/acceptance/isolation` 当前有 4 项失败（Worktree 注册、项目移动身份、MCP 跨项目串写等），属于任务 task-3/task-6 的隔离验收范围，与功能A 改动无交集；功能A 的验收与回归不受其影响。
5. 属主检查：工作区 /root/wiki-knowledge-graph 不在 /www/wwwroot 站点目录内，按 file-organization 规则本次不适用。
6. 行数：新增/改动验收测试文件非注释非空行最大 194，实现文件最大 204，均未超 240 死线。

## 5. 复现方式

```bash
export GOMODCACHE=/tmp/rw-probe/gomod GOCACHE=/tmp/rw-probe/gocache GOTOOLCHAIN=local GOPROXY=off
cd /root/wiki-knowledge-graph
go test ./test/acceptance/rebuild -count=1 -v
```
（仅当工具 schema 预期变化时才需要 `UPDATE_GOLDEN=1 go test ./test/acceptance/rebuild -run TestToolSchemaStable -count=1` 重生成基线；当前任务不应重生成。）
