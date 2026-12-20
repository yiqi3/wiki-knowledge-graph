# 功能C（多仓库隔离 10 项测试）独立验收记录

- 验收任务：task-6；验收者：isolation-verify（独立于实现者 task-3）
- 验收对象：实现者在 `test/isolation` 新增的多仓库隔离测试与相关行为
- 仓库：/root/wiki-knowledge-graph，基线提交 `268c4f8` + 未提交改动
- 独立验收测试位置：`test/acceptance/isolation/`（不引用 `test/isolation` 的代码）
- 离线环境：`GOMODCACHE=/tmp/rw-probe/gomod GOCACHE=/tmp/rw-probe/gocache GOTOOLCHAIN=local GOPROXY=off`

> 最终状态：独立验收测试 17 项中 15 PASS、2 FAIL；实现者 `test/isolation` 19 项中 17 PASS、2 FAIL；
> 两处 FAIL 指向同一组真实生产缺口（Worktree 注册、项目移动身份保持），已另立 task-7/task-8 修复，不是测试问题。
> 对实现者测试的复核结论：真正验证了隔离，无空转；存在 3 处非阻塞弱断言/可加强点，见第 5 节。

## 1. 独立验收测试清单与结果（test/acceptance/isolation）

| 文件 | 用例 | 验证点 | 结果 |
|---|---|---|---|
| cross_project_test.go | TestProjectIDsAndDatabasesIsolated | 唯一 project_id、独立数据库文件、工作区/会话只在本项目库可见、知识互不可见 | PASS |
| cross_project_test.go | TestSameFileFunctionAndModuleIsolated | 同名文件、同名函数、同名模块目录；修改 A 不污染 B 的图谱与文档 | PASS |
| concurrency_test.go | TestConcurrentIndexRefreshIsolated | 两项目并发增量刷新，图谱与文件记录不串 | PASS |
| concurrency_test.go | TestConcurrentKnowledgeWriteIsolated | 两项目并发写同名知识键，内容/元数据/版本/日志互不污染 | PASS |
| concurrency_test.go | TestConcurrentGitChangesIsolated | 两项目并发 Git 工作区变更检测，变更清单不串；子目录被拒 | PASS |
| lifecycle_test.go | TestMultipleWorktreesShareProjectIsolatedWorkspace | 真实 Worktree 共享 project_id，各自记录 workspace/session 且不覆盖，知识互通 | FAIL（见 3.1） |
| lifecycle_test.go | TestProjectRenameOrMoveKeepsIdentity | 移动/改名后保持 project_id、旧 id 可解析、列表不增项且路径更新、旧知识可检索 | FAIL（见 3.2） |
| lifecycle_test.go | TestRemoteURLChangeKeepsIdentityAndKnowledge | 远程地址变化不改变身份、知识保留 | PASS |
| lifecycle_test.go | TestDeleteThenReinitializeIsClean | 删除清数据目录、旧标识不可用、重新初始化无旧知识 | PASS |
| mcp_isolation_test.go | TestMCPContextAndGraphNoCrossProjectLeak | 真实 MCP 入口：上下文检索与图谱节点跨项目不串 | PASS |
| mcp_isolation_test.go | TestMCPKnowledgeAndMemoryIsolated | 真实 MCP 入口：知识文件/索引/记忆隔离，全局记忆拒绝，落盘目录隔离 | PASS |
| mcp_isolation_test.go | TestMCPChangesAndDeleteIsolation | 真实 MCP 入口：Git 变更隔离；删除 A 不影响 B | PASS |
| path_binding_test.go | TestAmbiguousProjectSelectionRejected | 多项目时省略 project_id 必须报错而非任选一个 | PASS |
| path_binding_test.go | TestSubdirAndSymlinkBinding | 仓库子目录拒绝注册；符号链接别名归并到同一 project_id | PASS |
| adversarial_test.go | TestUnknownProjectIDRejected | 未注册/非法 project_id 在 6 个工具上均拒绝 | PASS |
| adversarial_test.go | TestKnowledgeWriteCannotEscapeProjectDir | 跨项目 `../` 知识写入被拒或落回本项目，不改对方文件 | PASS |
| adversarial_test.go | TestDeleteProjectRejectsSymlinkDataDir | 项目目录被换成符号链接时删除必须拒绝且不删外部文件 | PASS |

## 2. 对实现者 test/isolation 的逐项复核（源码证据）

实现者文件：`test/isolation/` 10 个 `*_test.go`、19 个 `Test*`（lead 口径 18 个，实际数 19，多出 `TestRemoteAddressDoesNotAffectQuery`）。
夹具全部用 `t.TempDir()`（`helpers_test.go:24` newFixture、`helpers_test.go:55` newRepoDir），无固定共享路径/端口（grep 确认）。
只有 `helpers_test.go:105` requireGit 一处 `t.Skip`，且仅用于真实 Git 用例；非 Git 项不跳过。
并发用例使用统一发令的 `runConcurrently`（`helpers_test.go:158`），不是串行冒充并发。

| # | 设计 7.5 项 | 实现者用例与行号证据 | 是否真正验证隔离/空转判定 | 结论 |
|---|---|---|---|---|
| 1 | 两个仓库同名文件 | `TestSameFileNameIsolated`（same_names_test.go:33）：两项目 `src/shared.go` 正文分别断言含己方标记且不含对方；检索对方标记为空；`ListFiles` 各 1 条 | 正向+负向断言齐全，非空转 | 通过 |
| 2 | 两个仓库同名函数 | `TestSameFunctionNameIsolated`（same_names_test.go:70）：两边 `SharedFunc` 节点与调用边存在；改 A 后 A 图谱更新且 B 仍为 `SharedFunc`、无 `AlphaOnlyFunc` | 真正检查图谱互不污染 | 通过 |
| 3 | 两个仓库同名模块 | `TestSameModuleNameIsolated`（same_module_test.go:28）：两项目迁移同名 `core` 模块与同名卡片，各自 `GetModuleMeta/ListModuleMetas` 标题为各自值；检索对方标记为空；逐条检查卡片/页面正文归属 | 覆盖模块元数据 + 知识文档 | 通过 |
| 4 | 同时索引刷新 | `TestConcurrentIndexRefreshIsolated`（concurrency_test.go:13）：预热后同时改两项目 `shared.go` 并并发同步；断言各自图谱只含己方符号、文档未丢 | 并发 + 双向负向断言 | 通过 |
| 5 | 同时知识写入 | `TestConcurrentKnowledgeWriteIsolated`（concurrency_test.go:52）：并发写同名键 `card:same`，断言各自 `doc_meta.Name`、`Version=1`、日志各 1 条 | 元数据隔离成立；正文断言偏弱（见 5.1） | 通过（弱） |
| 6 | 同时 Git 变更检测 | `TestConcurrentGitChangesIsolated`（concurrency_test.go:96）：两真实 Git 仓库并发 `gitdiff.WorkingChanges`，各自清单含己方文件且不含对方 | 并发 + 双向断言 | 通过 |
| 7 | 同一仓库多 Worktree | `TestMultipleWorktreesShareProject`（lifecycle_test.go:13）：真实 `git worktree add`；断言共享 project_id；直查库核对 `workspaces` 路径与 `sessions` 归属 | 真实 Worktree，非模拟 | FAIL（3.1） |
| 8 | 项目改名或移动 | `TestProjectMoveKeepsIdentityAndKnowledge`（lifecycle_test.go:52）：os.Rename 后重新注册，断言同 project_id、旧 id 可解析、列表 1 项、旧知识可检索 | 期望正确；暴露实现缺陷 | FAIL（3.2） |
| 9 | 仓库远程地址改变 | `TestRemoteURLChangeKeepsIdentity`（lifecycle_test.go:90）：set-url + 新增 remote 后同 project_id、知识保留 | 真实改 remote | 通过 |
| 10 | 项目删除后重新初始化 | `TestDeleteThenReinitializeIsClean`（lifecycle_test.go:112）：删目录、旧 id 不可解析/不可开库、新 id 不同、无旧知识、可检索当前源码 | 完整闭环 | 通过 |
| 附 | 唯一 project_id / 独立数据库 | `TestProjectIDsUniqueAndDatabasesIndependent`（identity_db_test.go:14）：UUID 合法性、两库路径不同、直查两库 docs 互不串 | 通过 | 通过 |
| 附 | workspace_id / session_id | `TestWorkspaceAndSessionRecords`（workspace_test.go:9）：同名 workspace/session 在两项目各自独立，未知工作区/空标识被拒，直查表核对 | 通过 | 通过 |
| 附 | 跨项目不串库（检索/图谱/知识/记忆） | `TestMCPContextAndGraphIsolated`（mcp_isolation_test.go:13）、`TestMCPKnowledgeAndMemoryIsolated`（:66）、`TestMCPChangesAndDeleteIsolated`（:127）走真实 MCP 工具 | 四类均有负向断言 | 通过 |
| 附 | 用户记忆隔离 | mcp_isolation_test.go:107-123：项目记忆互不可见 + `scope=global` 读写均拒绝 | 通过 | 通过 |
| 附 | 非仓库/子目录拒绝、未知项目拒绝 | `TestRegisterRejectsNonRepoAndSubdir`（identity_db_test.go:94）、`TestUnknownOrInvalidProjectIDRejected`（:79） | 通过 | 通过 |

## 3. 运行命令与结果

```bash
export GOMODCACHE=/tmp/rw-probe/gomod GOCACHE=/tmp/rw-probe/gocache GOTOOLCHAIN=local GOPROXY=off
cd /root/wiki-knowledge-graph
go vet ./...                                  # 退出码 0
go test ./test/acceptance/isolation -count=1 -v
# 17 项：15 PASS，2 FAIL（Worktree、项目移动身份）
go test ./test/isolation -count=1 -v
# 19 项：17 PASS，2 FAIL（TestMultipleWorktreesShareProject、TestProjectMoveKeepsIdentityAndKnowledge）
go test -race ./test/isolation -count=1
# 同样 2 项 FAIL，无数据竞争告警
go test ./... -count=1
# internal 各包、test/acceptance/rebuild、test/acceptance/quality 全部 ok；
# 失败仅来自三处同一缺口：test/isolation 2 项、test/acceptance/isolation 2 项、test/acceptance/identity 6 项
```

### 3.1 Worktree 注册被拒（真实生产缺陷，非测试问题）

- 证据：实现者 `lifecycle_test.go:21` 与验收 `lifecycle_test.go:26` 均报「不是 Git 仓库根目录: wt」。
- 原因：`security.IsRepoRoot` 只认 `.git` 目录；Git Worktree 的 `.git` 是文件（`gitdir: <path>`）。
- 影响：设计 05 7.2/7.5 第 7 项与验收清单 C「Worktree 隔离」未满足。已由 task-7 修复。

### 3.2 项目移动/改名后身份变化（真实生产缺陷，非测试问题）

- 证据：实现者 `lifecycle_test.go:73` 与验收 `lifecycle_test.go:90` 均报新旧 project_id 不同。
- 原因：`RegisterProject` 只按 `repo_root` 唯一键查重，路径变化即生成新身份，旧知识不可达。
- 影响：设计 05 7.1/7.5 第 8 项未满足。已由 task-7 修复。

### 3.3 实现者测试质量结论

- 无空转：每个隔离用例都同时做正向（己方数据存在）与负向（对方数据不出现）断言；没有只测函数不测隔离的用例。
- 无漏项：10 项全部覆盖，另补 workspace/session、未知项目、非仓库/子目录、MCP 四类工具隔离。
- 无固定路径/端口：全部 `t.TempDir()`；唯一 `t.Skip` 仅限 git 缺失。
- 如实报告：两个失败项与 lead 口径一致，未用 Skip 或改断言掩盖。
- 附带发现：实现者自称 18 用例，实际 19 个 `Test*`（多 `TestRemoteAddressDoesNotAffectQuery`）。

## 4. 结论

- 独立验收侧：**通过（隔离行为正确性）**；17 项中 15 项通过，2 项因生产缺口失败且已转 task-7 修复，
  修复完成后需重跑本目录 17 项与 `test/isolation` 19 项确认转绿。
- 实现者 `test/isolation` 复核：**通过（覆盖完整、真实断言、无空转）**；3 处弱断言见第 5 节，不阻塞。

## 5. 非阻塞问题与建议

1. 弱断言（`test/isolation/concurrency_test.go:78-82`）：`TestConcurrentKnowledgeWriteIsolated` 只断言正文非空，未断言 A 正文含 `alphaonly` 且不含 `betaonly`；
   其中 `if tc.bad == "乙约定" && body == ""` 只对 A 生效，B 分支永远不触发。建议改为双向包含/排除断言（验收侧已覆盖）。
2. 弱断言（`test/isolation/lifecycle_test.go:162-164`）：`TestRemoteAddressDoesNotAffectQuery` 用 `strings.Contains(p.RepoRoot, "repo")` 检查路径，意义有限；
   且该用例未在改 remote 后再 `RegisterProject` 校验身份（`TestRemoteURLChangeKeepsIdentity` 已覆盖身份）。
3. 记忆文件落盘位置未直查：`test/isolation` 只通过 `kb_memory` 读写 API 验证记忆隔离，未检查 `projects/<id>/memory/PROJECT.md` 物理文件是否独立（验收侧 MCP 用例已查知识文件，记忆文件未查）。
4. 修复回归依赖：`test/isolation` 与 `test/acceptance/isolation` 中 Worktree/移动两项当前仍红，属 task-7 未完成，不是本验收阻塞项。
5. 属主检查：工作区 /root/wiki-knowledge-graph 不在 /www/wwwroot 站点目录内，本次不适用。

## 6. 复现方式

```bash
export GOMODCACHE=/tmp/rw-probe/gomod GOCACHE=/tmp/rw-probe/gocache GOTOOLCHAIN=local GOPROXY=off
cd /root/wiki-knowledge-graph
go test ./test/acceptance/isolation -count=1 -v
go test ./test/isolation -count=1 -v
```
