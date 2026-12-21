# `internal/security`

<cite>
**本文引用的文件**

- [git.go](file://internal/security/git.go)
- [path.go](file://internal/security/path.go)
- [source.go](file://internal/security/source.go)
- [git_test.go](file://internal/security/git_test.go)
- [path_test.go](file://internal/security/path_test.go)
</cite>

## 目录
1. [简介](#简介)
2. [核心组件](#核心组件)
3. [架构总览](#架构总览)
4. [详细分析](#详细分析)
5. [依赖分析](#依赖分析)
6. [性能考虑](#性能考虑)
7. [结论](#结论)

## 简介

`internal/security` 覆盖 5 个文件，共 635 行，其中按路径识别的测试文件有 2 个。文件类型分布为 go 5 个。图谱记录了 31 个符号定义和 58 条从本范围发出的静态调用边。

状态为待验证。下文的定义与调用均来自工作区静态快照。先按文件表找到符号，再对照箭头和调用行检查实际分支。表格最多列出十二个文件，完整路径清单见模块索引。

**章节来源** [git.go](file://internal/security/git.go)、[git_test.go](file://internal/security/git_test.go)、[path.go](file://internal/security/path.go)

## 核心组件

### 文件自述（首行摘录）

- [git.go L1](file://internal/security/git.go#L1) · `git 识别仓库根与 Worktree，并定位共享的 git 公共元数据目录。`
- [path.go L1](file://internal/security/path.go#L1) · `Package security 提供项目内路径与仓库根的安全校验。`

| 文件 | 语言与行数 | 定义位置（按源码顺序，最多四处） |
|---|---|---|
| [git.go](file://internal/security/git.go) | go · 170 | `InspectRepoRoot` [git.go L23](file://internal/security/git.go#L23)、`inspectGitFile` [git.go L63](file://internal/security/git.go#L63)、`parseGitDirContent` [git.go L104](file://internal/security/git.go#L104)、`resolveCommonDir` [git.go L116](file://internal/security/git.go#L116) |
| [git_test.go](file://internal/security/git_test.go)（测试） | go · 128 | `writeTestFile` [git_test.go L9](file://internal/security/git_test.go#L9)、`fakeMainRepo` [git_test.go L20](file://internal/security/git_test.go#L20)、`fakeWorktree` [git_test.go L32](file://internal/security/git_test.go#L32)、`TestInspectRepoRootAcceptsWorktree` [git_test.go L47](file://internal/security/git_test.go#L47) |
| [path.go](file://internal/security/path.go) | go · 123 | `ResolveInside` [path.go L17](file://internal/security/path.go#L17)、`localTarget` [path.go L32](file://internal/security/path.go#L32)、`EnsureInside` [path.go L55](file://internal/security/path.go#L55)、`IsRepoRoot` [path.go L96](file://internal/security/path.go#L96) |
| [path_test.go](file://internal/security/path_test.go)（测试） | go · 181 | `TestResolveInsideAcceptsNestedPath` [path_test.go L10](file://internal/security/path_test.go#L10)、`TestResolveInsideRejectsInvalidInput` [path_test.go L27](file://internal/security/path_test.go#L27)、`TestResolveInsideRejectsSymlinkEscape` [path_test.go L37](file://internal/security/path_test.go#L37)、`TestResolveInsideAcceptsInternalSymlink` [path_test.go L58](file://internal/security/path_test.go#L58) |
| [source.go](file://internal/security/source.go) | go · 33 | `ReadSource` [source.go L14](file://internal/security/source.go#L14) |


**章节来源** [git.go L1](file://internal/security/git.go#L1)、[path.go L1](file://internal/security/path.go#L1)、[git_test.go](file://internal/security/git_test.go)

## 架构总览

```mermaid
flowchart LR
 N1["InspectRepoRoot · git.go L23"]
 N2["inspectGitFile · git.go L63"]
 N1 -->|L55| N2
 N3["parseGitDirContent · git.go L104"]
 N2 -->|L68| N3
 N4["resolveCommonDir · git.go L116"]
 N5["isDir · git.go L167"]
 N4 -->|L129| N5
 N6["hasGitObjects · git.go L158"]
 N7["hasRegularFile · git.go L162"]
 N6 -->|L159| N7
 N8["ResolveInside · path.go L17"]
 N9["localTarget · path.go L32"]
 N8 -->|L18| N9
 N10["EnsureInside · path.go L55"]
 N11["inside · path.go L101"]
 N10 -->|L68| N11
 N12["IsRepoRoot · path.go L96"]
 N12 -->|L97| N1
 N13["ResolveForWrite · path.go L114"]
 N13 -->|L119| N10
```

**图表来源** [git.go L55](file://internal/security/git.go#L55)、[git.go L68](file://internal/security/git.go#L68)、[git.go L129](file://internal/security/git.go#L129)、[git.go L159](file://internal/security/git.go#L159)、[path.go L18](file://internal/security/path.go#L18)、[path.go L68](file://internal/security/path.go#L68)、[path.go L97](file://internal/security/path.go#L97)、[path.go L119](file://internal/security/path.go#L119)


**章节来源** [git.go L55](file://internal/security/git.go#L55)、[path.go L18](file://internal/security/path.go#L18)

## 详细分析

从本组文件可追踪到 0 个其他分组，另有 46 条来自其他分组的调用边。分组是浏览目录，跨组调用可能发生在同一个语言包内。




### 调用路径与分支

箭头表示静态调用。分支条件、循环是否有元素以及提前返回都会影响实际执行路径。

#### 从 `IsRepoRoot` 到 `isDir`

1. `IsRepoRoot` [path.go L96](file://internal/security/path.go#L96)。签名 `func(dir string) error`。调用见 `_, err := InspectRepoRoot(dir)`。末尾为 `return err` [path.go L98](file://internal/security/path.go#L98)。
2. `InspectRepoRoot` [git.go L23](file://internal/security/git.go#L23)。签名 `func(dir string) (GitLayout, error)`。调用见 `layout, ok := inspectGitFile(real, gitPath)`。局部判断 `err != nil` [git.go L25](file://internal/security/git.go#L25)，成立时返回 [git.go L26](file://internal/security/git.go#L26)。
3. `inspectGitFile` [git.go L63](file://internal/security/git.go#L63)。签名 `func(repoDir, gitPath string) (GitLayout, bool)`。调用见 `common, ok := resolveCommonDir(target)`。局部判断 `err != nil || len(data) > maxGitFileBytes` [git.go L65](file://internal/security/git.go#L65)，成立时返回 [git.go L66](file://internal/security/git.go#L66)。
4. `resolveCommonDir` [git.go L116](file://internal/security/git.go#L116)。签名 `func(gitDir string) (string, bool)`。调用见 `isDir(common)`。局部判断 `err != nil || len(data) > maxGitFileBytes` [git.go L118](file://internal/security/git.go#L118)，成立时执行 `return "", false` [git.go L119](file://internal/security/git.go#L119)。
5. `isDir` [git.go L167](file://internal/security/git.go#L167)。签名 `func(path string) bool`。末尾为 `return err == nil && info.IsDir()` [git.go L169](file://internal/security/git.go#L169)。
- **变更影响** 若调整 `isDir`，还需检查 `hasGitObjects` 在 [git.go L159](file://internal/security/git.go#L159) 的调用。

```mermaid
flowchart TD
 F0["IsRepoRoot · path.go L96"]
 F0 -->|调用 L97| F1["InspectRepoRoot · git.go L23"]
 F1 -->|调用 L55| F2["inspectGitFile · git.go L63"]
 F2 -->|调用 L87| F3["resolveCommonDir · git.go L116"]
 F3 -->|调用 L129| F4["isDir · git.go L167"]
```

**图表来源** [path.go L97](file://internal/security/path.go#L97)、[git.go L55](file://internal/security/git.go#L55)、[git.go L87](file://internal/security/git.go#L87)、[git.go L129](file://internal/security/git.go#L129)

- E1 · `InspectRepoRoot` 在 [git.go L55](file://internal/security/git.go#L55) 调用 `inspectGitFile`，目标定义见 [git.go L63](file://internal/security/git.go#L63)。
- E2 · `inspectGitFile` 在 [git.go L68](file://internal/security/git.go#L68) 调用 `parseGitDirContent`，目标定义见 [git.go L104](file://internal/security/git.go#L104)。
- E3 · `resolveCommonDir` 在 [git.go L129](file://internal/security/git.go#L129) 调用 `isDir`，目标定义见 [git.go L167](file://internal/security/git.go#L167)。
- E4 · `hasGitObjects` 在 [git.go L159](file://internal/security/git.go#L159) 调用 `hasRegularFile`，目标定义见 [git.go L162](file://internal/security/git.go#L162)。
- E5 · `ResolveInside` 在 [path.go L18](file://internal/security/path.go#L18) 调用 `localTarget`，目标定义见 [path.go L32](file://internal/security/path.go#L32)。
- E6 · `EnsureInside` 在 [path.go L68](file://internal/security/path.go#L68) 调用 `inside`，目标定义见 [path.go L101](file://internal/security/path.go#L101)。
- E7 · `IsRepoRoot` 在 [path.go L97](file://internal/security/path.go#L97) 调用 `InspectRepoRoot`，目标定义见 [git.go L23](file://internal/security/git.go#L23)。
- E8 · `ResolveForWrite` 在 [path.go L119](file://internal/security/path.go#L119) 调用 `EnsureInside`，目标定义见 [path.go L55](file://internal/security/path.go#L55)。
- E9 · `ReadSource` 在 [source.go L15](file://internal/security/source.go#L15) 调用 `ResolveInside`，目标定义见 [path.go L17](file://internal/security/path.go#L17)。
- E10 · `inspectGitFile` 在 [git.go L79](file://internal/security/git.go#L79) 调用 `hasRegularFile`，目标定义见 [git.go L162](file://internal/security/git.go#L162)。
- E11 · `inspectGitFile` 在 [git.go L82](file://internal/security/git.go#L82) 调用 `hasRegularFile`，目标定义见 [git.go L162](file://internal/security/git.go#L162)。
- E12 · `inspectGitFile` 在 [git.go L84](file://internal/security/git.go#L84) 调用 `backlinkMatches`，目标定义见 [git.go L135](file://internal/security/git.go#L135)。

### 条件与返回值

以下为源码中的局部分支。判断是否可达时还需检查外层条件和前面的返回语句。

- `resolveCommonDir` 在 [git.go L118](file://internal/security/git.go#L118) 判断 `err != nil || len(data) > maxGitFileBytes`。该分支执行 `return "", false`，见 [git.go L119](file://internal/security/git.go#L119)。
- `ResolveInside` 在 [path.go L19](file://internal/security/path.go#L19) 判断 `err != nil`。该分支执行 `return "", err`，见 [path.go L20](file://internal/security/path.go#L20)。
- `ReadSource` 在 [source.go L16](file://internal/security/source.go#L16) 判断 `err != nil`。该分支执行 `return nil, false`，见 [source.go L17](file://internal/security/source.go#L17)。
- `resolveCommonDir` 在 [git.go L129](file://internal/security/git.go#L129) 判断 `err != nil || !isDir(common)`。该分支执行 `return "", false`，见 [git.go L130](file://internal/security/git.go#L130)。
- `ResolveInside` 在 [path.go L23](file://internal/security/path.go#L23) 判断 `err != nil`。该分支执行 `return "", err`，见 [path.go L24](file://internal/security/path.go#L24)。
- `ReadSource` 在 [source.go L20](file://internal/security/source.go#L20) 判断 `err != nil || !info.Mode().IsRegular() || info.Size() > MaxSourceBytes`。该分支执行 `return nil, false`，见 [source.go L21](file://internal/security/source.go#L21)。
- `backlinkMatches` 在 [git.go L137](file://internal/security/git.go#L137) 判断 `err != nil || len(data) > maxGitFileBytes`。该分支执行 `return false`，见 [git.go L138](file://internal/security/git.go#L138)。
- `ResolveInside` 在 [path.go L26](file://internal/security/path.go#L26) 判断 `!inside(realRoot, realTarget)`。该分支执行 `return "", ErrOutOfRoot`，见 [path.go L27](file://internal/security/path.go#L27)。
- `ReadSource` 在 [source.go L24](file://internal/security/source.go#L24) 判断 `err != nil`。该分支执行 `return nil, false`，见 [source.go L25](file://internal/security/source.go#L25)。
- `backlinkMatches` 在 [git.go L148](file://internal/security/git.go#L148) 判断 `err != nil`。该分支执行 `return false`，见 [git.go L149](file://internal/security/git.go#L149)。
- `localTarget` 在 [path.go L40](file://internal/security/path.go#L40) 判断 `!filepath.IsLocal(rel)`。该分支执行 `return "", "", ErrOutOfRoot`，见 [path.go L41](file://internal/security/path.go#L41)。
- `ReadSource` 在 [source.go L29](file://internal/security/source.go#L29) 判断 `err != nil || len(data) > MaxSourceBytes || bytes.IndexByte(data, 0) >= 0`。该分支执行 `return nil, false`，见 [source.go L30](file://internal/security/source.go#L30)。


**章节来源** [path.go L96](file://internal/security/path.go#L96)、[git.go L23](file://internal/security/git.go#L23)、[source.go L15](file://internal/security/source.go#L15)

## 依赖分析

实际读到 8 个不同的 Go 导入路径。以下每项列出一处导入文件，最多展示十二项。

- `bytes` — [source.go](file://internal/security/source.go)
- `errors` — [git.go](file://internal/security/git.go)
- `fmt` — [path.go](file://internal/security/path.go)
- `io` — [source.go](file://internal/security/source.go)
- `os` — [git.go](file://internal/security/git.go)
- `path/filepath` — [git.go](file://internal/security/git.go)
- `strings` — [git.go](file://internal/security/git.go)
- `testing` — [git_test.go](file://internal/security/git_test.go)

### 来自其他分组的调用

- I1 · `ReadModule` 在 [go_imports.go L24](file://internal/graph/go_imports.go#L24) 调用 `ResolveInside`，目标定义见 [path.go L17](file://internal/security/path.go#L17)。
- I2 · `analyzeUserFile` 在 [index.go L58](file://internal/graph/index.go#L58) 调用 `ReadSource`，目标定义见 [source.go L14](file://internal/security/source.go#L14)。
- I3 · `buildFileDoc` 在 [docs.go L16](file://internal/incremental/docs.go#L16) 调用 `ReadSource`，目标定义见 [source.go L14](file://internal/security/source.go#L14)。
- I4 · `TestBoundedSourceRead` 在 [large_test.go L68](file://internal/incremental/large_test.go#L68) 调用 `ReadSource`，目标定义见 [source.go L14](file://internal/security/source.go#L14)。
- I5 · `TestBoundedSourceRead` 在 [large_test.go L81](file://internal/incremental/large_test.go#L81) 调用 `ReadSource`，目标定义见 [source.go L14](file://internal/security/source.go#L14)。
- I6 · `FromExport` 在 [ingest.go L37](file://internal/ingest/ingest.go#L37) 调用 `EnsureInside`，目标定义见 [path.go L55](file://internal/security/path.go#L55)。


**章节来源** [source.go](file://internal/security/source.go)、[git.go](file://internal/security/git.go)、[path.go](file://internal/security/path.go)

## 性能考虑

在本范围发出的调用边中，`writeTestFile` 被指向 14 次，定义见 [git_test.go L9](file://internal/security/git_test.go#L9)。这个数字表示静态引用规模，不代表执行频次或耗时。若要调整该实现，先复核这些调用点，再用实际输入测量延迟与分配量。

**章节来源** [git_test.go L9](file://internal/security/git_test.go#L9)

## 结论

[本节为通用指导/总结性内容]

变更前按节点 ID 分别检查调用方和被调方。图中的调用仅表示静态分析的候选关系，同名目标可能有多个。每条边需要独立的调用点，间接路径不能作为直接调用的证明。修改后重新生成并校验文档，再用测试核对关键分支的输入和输出。

**章节来源** [git.go](file://internal/security/git.go)、[git_test.go](file://internal/security/git_test.go)、[path.go](file://internal/security/path.go)
