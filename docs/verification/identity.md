# Worktree 与项目移动身份修复 独立验收记录

- 验收任务：task-8；验收者：identity-verify-2（接替中断的 identity-verify；独立于实现者 task-7 / identity-impl-2）
- 验收对象：task-7 对 Worktree 注册与项目移动身份保持的修复
- 仓库：/root/wiki-knowledge-graph，基线提交 `268c4f8` + 未提交改动
- 独立验收测试位置：`test/acceptance/identity/`（不引用 `test/isolation`、`test/acceptance/isolation` 的代码）
- 离线环境：`GOMODCACHE=/tmp/rw-probe/gomod GOCACHE=/tmp/rw-probe/gocache GOTOOLCHAIN=local GOPROXY=off`

> 最终状态：**通过**。修复后重跑 16 项全部 PASS；`test/acceptance/isolation` 17 项全部 PASS；`go vet ./...` 与 `go test ./... -count=1` 全部通过；`-race` 抽查通过。详见第 4 节。

## 1. 验收范围与依据

- `docs/architecture/REPO-WIKI-2.0/05-多仓库隔离.md` 7.1 项目标识、7.2 工作区标识、7.4 路径安全、7.5 第 7～10 项。
- task-7 要求：Worktree 共享主工作区 project_id；移动/改名保持身份且旧 id 可解析、列表不增项、旧知识可达；远程地址变化不改变身份；删除后重新初始化得到新 id 且旧知识不可检索；兼容无稳定标识的旧项目；路径与仓库根边界安全不回退。

## 2. 独立验收测试清单（test/acceptance/identity）

| 文件 | 用例 | 验证点 | 基线结果 |
|---|---|---|---|
| worktree_test.go | TestRealWorktreesShareProjectIdentity | 真实 `git worktree add` 两个 Worktree：共享同一 project_id、可见同一份知识、列表仅 1 项、主工作区路径不被覆盖 | FAIL（当前拒收 .git 文件） |
| worktree_test.go | TestWorktreeRegisteredBeforeMainKeepsMainRoot | 先注册 Worktree 再注册主仓库：仍共享身份，项目根归位主工作区，先写入的知识可见 | FAIL |
| worktree_test.go | TestWorktreeSubdirectoriesRejected | 主仓库与 Worktree 的子目录不得注册 | PASS |
| move_test.go | TestRenameAndMoveKeepsIdentityAndKnowledge | 真实仓库改名与跨目录移动：project_id 不变、旧 id 可解析、列表不增项、旧知识仍可检索、新路径重新同步后源码与知识都在 | FAIL（当前生成新 id） |
| move_test.go | TestFakeRepoRenameKeepsIdentity | `.git` 目录夹具改名后同样保持身份 | FAIL |
| move_test.go | TestLegacyRegisteredProjectWithoutMarkerKeepsIdentity | 预置只有 repo_root 的旧注册记录：首次按路径复用原 id 并补写稳定标识，之后移动仍复用 | FAIL（移动后生成新 id） |
| move_test.go | TestRemoteURLChangeDoesNotChangeIdentity | 更换 origin、新增 mirror/upstream 后身份与知识不变 | PASS |
| lifecycle_test.go | TestDeleteClearsMarkerAndReinitGetsNewIdentity | 真实仓库与夹具两种：删除清理数据目录与稳定标识，旧 id 不可解析/不可打开，重新初始化得到新 id 且旧知识不可检索 | PASS |
| lifecycle_test.go | TestDeleteThenMoveDoesNotResurrectOldIdentity | 删除后移动仓库再注册，不得复活旧身份 | PASS（当前无标识可复活；修复后仍需保持） |
| lifecycle_test.go | TestDeleteOneProjectKeepsOtherIdentity | 删除 A 不影响 B 身份、知识与列表 | PASS |
| mcp_identity_test.go | TestMCPWorktreeAndMoveShareIdentity | 真实 MCP 入口：init Worktree 与主仓库返回同一 id、列表不增项、共享知识可检索；移动后 init 仍返回原 id | FAIL |
| mcp_identity_test.go | TestMCPDeleteThenReinitIsolated | 真实 MCP 入口：删除后旧 id 访问与检索报错，重新初始化新 id 且旧知识不可检索 | PASS |
| regression_test.go | TestNonRepoAndSpoofedGitFileRejected | 普通子目录、无 .git、空/乱码 .git 文件、gitdir 指向不存在路径/普通目录/无仓库元数据目录均被拒绝 | PASS |
| regression_test.go | TestSymlinkAliasAndEscapeBoundaries | 仓库别名归并、子目录别名拒绝、另一仓库别名归并其自身；`ResolveInside`/`ResolveForWrite`/`EnsureInside` 对越界与符号链接逃逸仍拒绝 | PASS |
| regression_test.go | TestSeparateReposWithSameRemoteGetDistinctIdentity | 目录独立但远程地址相同的仓库各自得到唯一 project_id | PASS |
| regression_test.go | TestDeleteProjectAfterRepoDirectoryRemoved | 仓库目录已删时 DeleteProject 仍清理注册记录与数据目录 | PASS |

## 3. 基线预跑（实现前）

```bash
export GOMODCACHE=/tmp/rw-probe/gomod GOCACHE=/tmp/rw-probe/gocache GOTOOLCHAIN=local GOPROXY=off
cd /root/wiki-knowledge-graph
go vet ./test/acceptance/identity
go test ./test/acceptance/identity -count=1 -v
# 16 项：10 PASS / 6 FAIL；go vet 通过
```

失败项与缺口对应关系：

1. Worktree 注册被拒：`internal/security.IsRepoRoot` 只接受 `.git` 目录，Worktree 的 `.git` 为文件，报「不是 Git 仓库根目录」。
2. 改名/移动生成新 project_id：`RegisterProject` 仅按 `repo_root` 查重，未持久化不依赖路径的稳定标识。
3. 旧项目补写稳定标识后移动未保持身份：旧记录按路径命中后未补写可随仓库移动的标识。
4. 上述缺口导致 MCP 入口的 Worktree/移动用例失败。

### 3.1 identity-verify-2 接手复核（2026-12-20 11:26，修复前）

```bash
cd /root/wiki-knowledge-graph
# 离线环境同上
go vet ./test/acceptance/identity   # 退出码 0
go test ./test/acceptance/identity -count=1 -v
# 16 项：10 PASS / 6 FAIL
```

6 项 FAIL 与基线完全一致，说明 task-7 / identity-impl-2 的修复尚未落盘：

| 用例 | 失败现象 |
|---|---|
| TestRealWorktreesShareProjectIdentity | 注册 Worktree 报「不是 Git 仓库根目录: wt-one」 |
| TestWorktreeRegisteredBeforeMainKeepsMainRoot | 注册 Worktree 报「不是 Git 仓库根目录: wt-first」 |
| TestMCPWorktreeAndMoveShareIdentity | MCP `kb_project init` 对 Worktree 报「不是 Git 仓库根目录: wt」 |
| TestRenameAndMoveKeepsIdentityAndKnowledge | 改名后 project_id 变化（old 7364c5a4… → new 7704727a…） |
| TestFakeRepoRenameKeepsIdentity | 改名后 project_id 变化（old 4cbf3c79… → new 798fd1d9…） |
| TestLegacyRegisteredProjectWithoutMarkerKeepsIdentity | 旧记录补标识后移动仍生成新 id（want 11111111… → got 858d27d0…） |

其余 10 项 PASS。当前状态：验收测试已就绪，等待实现者修复完成；lead 通知后执行全量复核并补最终结论。

## 4. 最终复核（2026-12-20 11:36，identity-impl-2 修复完成后）

### 4.1 运行命令与结果

```bash
export GOMODCACHE=/tmp/rw-probe/gomod GOCACHE=/tmp/rw-probe/gocache GOTOOLCHAIN=local GOPROXY=off
cd /root/wiki-knowledge-graph
go vet ./...                                                        # 退出码 0
go test ./test/acceptance/identity -count=1 -v                      # 16 项全部 PASS
go test ./test/acceptance/isolation -count=1 -v                     # 17 项全部 PASS
go test ./... -count=1                                              # 全部 ok（EXIT:0）
go test -race ./test/acceptance/identity ./internal/storage ./internal/security -count=1  # ok，无数据竞争
```

`go test ./... -count=1` 各包均为 ok：cmd/repo-wiki、internal/cmd 无测试文件；config、context、gitdiff、graph、incremental、lifecycle、mcp、migrate、model、retrieval、scanner、security、storage、test/acceptance/identity、test/acceptance/isolation、test/acceptance/quality、test/acceptance/rebuild、test/isolation 全部通过。

### 4.2 逐项复核清单

- [x] Worktree 的 `.git` 文件被识别为仓库根，同时普通子目录、无 .git、空/乱码 `.git` 文件、gitdir 指向不存在/普通目录/无仓库元数据目录、`.git` 符号链接、子目录回指父级 `.git`、Worktree 回链不匹配均被拒绝（`TestRealWorktreesShareProjectIdentity`、`TestWorktreeSubdirectoriesRejected`、`TestNonRepoAndSpoofedGitFileRejected`、`TestInspectRepoRootRejectsSpoofedLayouts` 通过）。
- [x] 同一仓库多个 Worktree 共享主工作区 project_id，主工作区路径不被 Worktree 覆盖，列表仅 1 项；三个工作区与三个会话记录分别保留不覆盖；先注册 Worktree 再注册主仓库也一致且项目根归位主工作区（`TestRealWorktreesShareProjectIdentity`、`TestWorktreeRegisteredBeforeMainKeepsMainRoot`、`TestMultipleWorktreesShareProjectIsolatedWorkspace` 通过）。
- [x] 项目改名/跨目录移动后 project_id 不变、旧 id 可解析并指向新路径、项目列表不增项、旧知识可检索；新路径重新同步后源码与知识都在；`.git` 目录夹具改名同样保持（`TestRenameAndMoveKeepsIdentityAndKnowledge`、`TestFakeRepoRenameKeepsIdentity`、`TestProjectRenameOrMoveKeepsIdentity` 通过）。
- [x] 远程地址变化（改 origin、增 mirror/upstream）不改变身份且知识保留；目录独立但远程相同的三个仓库各自唯一（`TestRemoteURLChangeDoesNotChangeIdentity`、`TestSeparateReposWithSameRemoteGetDistinctIdentity`、`TestRemoteURLChangeKeepsIdentityAndKnowledge` 通过）。
- [x] 删除项目清理数据目录与稳定标识：旧 id 不可解析/不可打开/不可访问，重新初始化得到新 id 且旧知识不可检索，可重新索引当前源码；删除后移动不复活旧身份；删除 A 不影响 B；删除后仓库目录已删仍能清理；真实仓库与夹具两种都验证（`TestDeleteClearsMarkerAndReinitGetsNewIdentity`、`TestDeleteThenMoveDoesNotResurrectOldIdentity`、`TestDeleteOneProjectKeepsOtherIdentity`、`TestDeleteProjectAfterRepoDirectoryRemoved`、`TestMCPDeleteThenReinitIsolated`、`TestDeleteThenReinitializeIsClean` 通过）。
- [x] 兼容旧数据：仅有 repo_root 的旧记录按路径复用原 id 并补写稳定标识，补写后移动仍保持身份（`TestLegacyRegisteredProjectWithoutMarkerKeepsIdentity`、`TestLegacyProjectBackfillsMarkerAndWorktreeMatches` 通过）。
- [x] 真实 MCP 入口：init Worktree 与主仓库返回同一 id、列表不增项、共享知识可检索；移动后 init 仍返回原 id；删除后旧 id 访问与检索报错（`TestMCPWorktreeAndMoveShareIdentity`、`TestMCPDeleteThenReinitIsolated` 通过）。
- [x] 路径安全回归：符号链接别名归并、子目录别名拒绝、另一仓库别名归并自身；`ResolveInside`/`ResolveForWrite`/`EnsureInside` 对越界与符号链接逃逸仍拒绝（`TestSymlinkAliasAndEscapeBoundaries`、`TestSubdirAndSymlinkBinding`、`TestKnowledgeWriteCannotEscapeProjectDir`、`TestDeleteProjectRejectsSymlinkDataDir` 通过）。
- [x] `go vet ./...`、`go test ./...`、`test/acceptance/isolation` 17 项与 `test/isolation` 19 项全部通过。
- [x] 生产代码改动范围：`internal/security/{git.go,path.go}`、`internal/storage/{identity.go,register.go,registry.go}`；`internal/security/git.go` 149 行、`path.go` 112 行、`identity.go` 134 行、`register.go` 151 行、`registry.go` 128 行（非空非注释行），未超 240 行；注释为中文；gofmt 无差异。

### 4.3 实现改动审查（无阻塞问题）

- `security.InspectRepoRoot`：先 EvalSymlinks 仓库目录，`.git` 为符号链接直接拒绝；`.git` 目录必须可解析为目录；`.git` 文件必须为普通文件且 ≤4KB，解析 `gitdir:`（相对路径按仓库根解析）后要求目标含 `HEAD`；含 `commondir` 的按 linked worktree 处理，要求 `gitdir` 回链匹配本工作区 `.git`、公共目录含 `HEAD` 与 `objects`；独立 gitdir 要求 `HEAD`、`config`、`objects` 目录且目标基名不是 `.git`（防止子目录指向父级 `.git`）。回链比较使用 EvalSymlinks 后路径，不靠字符串前缀。
- `security.IsRepoRoot` 改为委托 `InspectRepoRoot`；错误信息不再拼接仓库基名，不泄露路径。
- `storage.identity`：稳定标识写入 Git 公共元数据目录的 `repo-wiki-project-id`（0600，worktree 自动共享主仓库 `.git`）；读取时拒绝符号链接/非普通文件，损坏或非 UUID 视为无标识；写入用临时文件+rename 原子替换，`projectMarkerPath` 经 `EnsureInside` 校验；抢占用 `O_EXCL`，并发注册时后写者复用先写者身份；清理仅在标识仍等于被删项目时移除。
- `storage.RegisterProject`：先读标识并按 ID 复用并刷新主工作区路径（Worktree 注册不覆盖主工作区路径）；标识失效时按路径匹配兼容旧数据并补写标识；旧数据仅有主工作区路径时 Worktree 通过公共目录反推主工作区路径匹配；首次由 Worktree 注册优先记录主工作区路径；首次注册/并发冲突路径均有回退处理；远程地址不参与身份计算。
- 删除流程：先记录项目再删除注册记录与数据目录，目录缺失时仍清理标识；项目目录符号链接拒绝、真实路径经 `EnsureInside` 校验后删除，无路径逃逸。
- 安全/路径无退回：`TestNonRepoAndSpoofedGitFileRejected`、`TestSymlinkAliasAndEscapeBoundaries`、`TestInspectRepoRootRejectsSpoofedLayouts` 覆盖的伪造与逃逸场景全部通过。

### 4.4 非阻塞观察与建议

1. 稳定标识放在仓库 `.git` 元数据目录：删除/移动仓库时若旧注册路径已失效，`DeleteProject` 的 `clearProjectMarker` 找不到标识会静默跳过，会在移动后的仓库里留下指向已删 id 的失效标识；后续重新注册检测到该 id 不存在会覆盖生成新身份，`TestDeleteThenMoveDoesNotResurrectOldIdentity` 与 `TestMarkerSymlinkRejectedAndStaleMarkerReplaced` 已验证不会复活旧身份，仅在极短窗口内残留失效文件，建议后续在移动感知删除时补充清理。
2. 项目标识写入仓库元数据目录属于对用户仓库的写入，权限 0600；如仓库目录只读，注册会失败（当前未要求只读仓库支持）。
3. 属主检查：工作区 /root/wiki-knowledge-graph 不在 /www/wwwroot 站点目录内，本次不适用。

## 5. 运行方式与备注

## 5. 运行方式与备注

- 测试全部使用 `t.TempDir()` 隔离，不依赖共享路径、固定端口或网络；真实 Git 场景仅在缺少 `git` 时跳过。
- 知识检索断言使用不含连字符的标记词，避免 FTS 分词差异误判。
- 属主检查：工作区 /root/wiki-knowledge-graph 不在 /www/wwwroot 站点目录内，本次不适用。
- 最终结论：**通过**（2026-12-20 11:36）。验收测试 16 项、隔离验收 17 项、实现者隔离测试 19 项、`go vet ./...`、`go test ./... -count=1`、`-race` 抽查全部通过；逐项证据见第 4 节。
