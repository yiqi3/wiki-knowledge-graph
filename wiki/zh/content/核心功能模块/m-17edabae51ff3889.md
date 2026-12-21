# `internal/incremental`

<cite>
**本文引用的文件**

- [diff.go](file://internal/incremental/diff.go)
- [docs.go](file://internal/incremental/docs.go)
- [rebuild.go](file://internal/incremental/rebuild.go)
- [sync.go](file://internal/incremental/sync.go)
- [consistency_test.go](file://internal/incremental/consistency_test.go)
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

`internal/incremental` 覆盖 12 个文件，共 1143 行，其中按路径识别的测试文件有 8 个。文件类型分布为 go 12 个。图谱记录了 36 个符号定义和 219 条从本范围发出的静态调用边。

状态为待验证。下文的定义与调用均来自工作区静态快照。先按文件表找到符号，再对照箭头和调用行检查实际分支。表格最多列出十二个文件，完整路径清单见模块索引。

**章节来源** [consistency_test.go](file://internal/incremental/consistency_test.go)、[diff.go](file://internal/incremental/diff.go)、[docs.go](file://internal/incremental/docs.go)

## 核心组件

### 文件自述（首行摘录）

- [diff.go L1](file://internal/incremental/diff.go#L1) · `diff 按文件哈希比对本次扫描结果与已入库记录，分出新增、修改、未变与删除。`
- [docs.go L1](file://internal/incremental/docs.go#L1) · `docs 只为变化文件重建 file 文档，未变文件不读盘也不重建。`
- [rebuild.go L1](file://internal/incremental/rebuild.go#L1) · `rebuild 实现全量重建：清空源码派生数据后按当前扫描结果全量写入。`
- [sync.go L1](file://internal/incremental/sync.go#L1) · `Package incremental 按文件哈希做增量同步：未变文件不重读、不重建文档、不重解析图谱。`

| 文件 | 语言与行数 | 定义位置（按源码顺序，最多四处） |
|---|---|---|
| [consistency_test.go](file://internal/incremental/consistency_test.go)（测试） | go · 103 | `TestSyncUnchangedCaller` [consistency_test.go L10](file://internal/incremental/consistency_test.go#L10)、`TestAtomicIndexRetry` [consistency_test.go L41](file://internal/incremental/consistency_test.go#L41)、`TestLocalCallsTakePriority` [consistency_test.go L78](file://internal/incremental/consistency_test.go#L78) |
| [diff.go](file://internal/incremental/diff.go) | go · 73 | `classify` [diff.go L22](file://internal/incremental/diff.go#L22)、`normalizePath` [diff.go L64](file://internal/incremental/diff.go#L64) |
| [docs.go](file://internal/incremental/docs.go) | go · 26 | `docKey` [docs.go L12](file://internal/incremental/docs.go#L12)、`buildFileDoc` [docs.go L15](file://internal/incremental/docs.go#L15) |
| [git_test.go](file://internal/incremental/git_test.go)（测试） | go · 88 | `TestGitScanRoundTrip` [git_test.go L14](file://internal/incremental/git_test.go#L14)、`TestScanFallbackAndCancellation` [git_test.go L75](file://internal/incremental/git_test.go#L75) |
| [go_module_test.go](file://internal/incremental/go_module_test.go)（测试） | go · 70 | `TestGoPackageBoundCalls` [go_module_test.go L8](file://internal/incremental/go_module_test.go#L8) |
| [helper_test.go](file://internal/incremental/helper_test.go)（测试） | go · 125 | `newEnv` [helper_test.go L14](file://internal/incremental/helper_test.go#L14)、`newEnvWithDB` [helper_test.go L20](file://internal/incremental/helper_test.go#L20)、`writeSource` [helper_test.go L44](file://internal/incremental/helper_test.go#L44)、`scanEntries` [helper_test.go L55](file://internal/incremental/helper_test.go#L55) |
| [large_test.go](file://internal/incremental/large_test.go)（测试） | go · 84 | `TestLargeSourceUpgrade` [large_test.go L15](file://internal/incremental/large_test.go#L15)、`TestBoundedSourceRead` [large_test.go L60](file://internal/incremental/large_test.go#L60) |
| [rebuild.go](file://internal/incremental/rebuild.go) | go · 40 | `Rebuild` [rebuild.go L19](file://internal/incremental/rebuild.go#L19) |
| [rebuild_test.go](file://internal/incremental/rebuild_test.go)（测试） | go · 148 | `TestRebuildClearsSourceDataAndKeepsKnowledge` [rebuild_test.go L12](file://internal/incremental/rebuild_test.go#L12)、`TestRebuildEmptyRepoClearsEverything` [rebuild_test.go L110](file://internal/incremental/rebuild_test.go#L110)、`TestRebuildRejectsMissingInput` [rebuild_test.go L137](file://internal/incremental/rebuild_test.go#L137) |
| [sync.go](file://internal/incremental/sync.go) | go · 128 | `Sync` [sync.go L31](file://internal/incremental/sync.go#L31)、`syncEntries` [sync.go L50](file://internal/incremental/sync.go#L50)、`applyFilesAndDocs` [sync.go L86](file://internal/incremental/sync.go#L86) |
| [sync_cleanup_test.go](file://internal/incremental/sync_cleanup_test.go)（测试） | go · 149 | `TestSyncDeleteRemovesFileDocsAndGraph` [sync_cleanup_test.go L10](file://internal/incremental/sync_cleanup_test.go#L10)、`TestSyncAddOnlyAnalyzesNewFile` [sync_cleanup_test.go L56](file://internal/incremental/sync_cleanup_test.go#L56)、`TestSyncModifyReconnectsCrossFileCall` [sync_cleanup_test.go L86](file://internal/incremental/sync_cleanup_test.go#L86)、`TestSyncRenameCountsDeleteAndAdd` [sync_cleanup_test.go L123](file://internal/incremental/sync_cleanup_test.go#L123) |
| [sync_test.go](file://internal/incremental/sync_test.go)（测试） | go · 109 | `TestSyncFirstRunIndexesAll` [sync_test.go L10](file://internal/incremental/sync_test.go#L10)、`TestSyncNoChangeSkipsEverything` [sync_test.go L38](file://internal/incremental/sync_test.go#L38)、`TestSyncModifyFileOnlyReanalyzesIt` [sync_test.go L64](file://internal/incremental/sync_test.go#L64) |


**章节来源** [diff.go L1](file://internal/incremental/diff.go#L1)、[docs.go L1](file://internal/incremental/docs.go#L1)、[rebuild.go L1](file://internal/incremental/rebuild.go#L1)

## 架构总览

```mermaid
flowchart LR
 N1["classify · diff.go L22"]
 N2["normalizePath · diff.go L64"]
 N1 -->|L25| N2
 N3["buildFileDoc · docs.go L15"]
 N4["ReadSource · source.go L14"]
 N3 -->|L16| N4
 N5["Rebuild · rebuild.go L19"]
 N6["Transaction · transaction.go L35"]
 N5 -->|L27| N6
 N7["syncEntries · sync.go L50"]
 N8["ListFiles · files.go L13"]
 N7 -->|L51| N8
 N9["applyFilesAndDocs · sync.go L86"]
 N10["Context · transaction.go L20"]
 N9 -->|L91| N10
 N11["TestSyncUnchangedCaller · consistency_test.go L10"]
 N12["newEnv · helper_test.go L14"]
 N11 -->|L11| N12
 N13["writeSource · helper_test.go L44"]
 N11 -->|L12| N13
 N14["mustSync · helper_test.go L64"]
 N11 -->|L13| N14
```

**图表来源** [diff.go L25](file://internal/incremental/diff.go#L25)、[docs.go L16](file://internal/incremental/docs.go#L16)、[rebuild.go L27](file://internal/incremental/rebuild.go#L27)、[sync.go L51](file://internal/incremental/sync.go#L51)、[sync.go L91](file://internal/incremental/sync.go#L91)、[consistency_test.go L11](file://internal/incremental/consistency_test.go#L11)、[consistency_test.go L12](file://internal/incremental/consistency_test.go#L12)、[consistency_test.go L13](file://internal/incremental/consistency_test.go#L13)


**章节来源** [diff.go L25](file://internal/incremental/diff.go#L25)、[docs.go L16](file://internal/incremental/docs.go#L16)、[rebuild.go L27](file://internal/incremental/rebuild.go#L27)

## 详细分析

从本组文件可追踪到 9 个其他分组，另有 12 条来自其他分组的调用边。分组是浏览目录，跨组调用可能发生在同一个语言包内。




### 调用路径与分支

箭头表示静态调用。分支条件、循环是否有元素以及提前返回都会影响实际执行路径。

#### 从 `syncEntries` 到 `ReadSource`

1. `syncEntries` [sync.go L50](file://internal/incremental/sync.go#L50)。签名 `func(store *storage.Store, repoRoot string, entries []model.FileEntry) (Result, error)`。调用见 `err := applyFilesAndDocs(store, repoRoot, changed, set.removed, &result)`。局部判断 `err != nil` [sync.go L52](file://internal/incremental/sync.go#L52)，成立时返回 [sync.go L53](file://internal/incremental/sync.go#L53)。
2. `applyFilesAndDocs` [sync.go L86](file://internal/incremental/sync.go#L86)。签名 `func(store *storage.Store, repoRoot string, changed []model.FileEntry, removed []string, result *Result) error`。遍历 `changed` 时 [sync.go L90](file://internal/incremental/sync.go#L90)。调用位于 `len(changed) > 0` 成立的分支 [sync.go L87](file://internal/incremental/sync.go#L87)。调用见 `doc, ok := buildFileDoc(repoRoot, f)`。末尾为 `return nil` [sync.go L127](file://internal/incremental/sync.go#L127)。
3. `buildFileDoc` [docs.go L15](file://internal/incremental/docs.go#L15)。签名 `func(repoRoot string, entry model.FileEntry) (model.Doc, bool)`。调用见 `data, ok := security.ReadSource(repoRoot, entry.Path)`。局部判断 `!ok` [docs.go L17](file://internal/incremental/docs.go#L17)，成立时返回 [docs.go L18](file://internal/incremental/docs.go#L18)。
4. `ReadSource` [source.go L14](file://internal/security/source.go#L14)。目标定义位于本组之外。

```mermaid
flowchart TD
 F0["syncEntries · sync.go L50"]
 F0 -->|调用 L69| F1["applyFilesAndDocs · sync.go L86"]
 F1 -->|调用 L94| F2["buildFileDoc · docs.go L15"]
 F2 -->|调用 L16| F3["ReadSource · source.go L14"]
```

**图表来源** [sync.go L69](file://internal/incremental/sync.go#L69)、[sync.go L94](file://internal/incremental/sync.go#L94)、[docs.go L16](file://internal/incremental/docs.go#L16)

- E1 · `classify` 在 [diff.go L25](file://internal/incremental/diff.go#L25) 调用 `normalizePath`，目标定义见 [diff.go L64](file://internal/incremental/diff.go#L64)。
- E2 · `buildFileDoc` 在 [docs.go L16](file://internal/incremental/docs.go#L16) 调用 `ReadSource`，目标定义见 [source.go L14](file://internal/security/source.go#L14)。
- E3 · `Rebuild` 在 [rebuild.go L27](file://internal/incremental/rebuild.go#L27) 调用 `Transaction`，目标定义见 [transaction.go L35](file://internal/storage/transaction.go#L35)。
- E4 · `syncEntries` 在 [sync.go L51](file://internal/incremental/sync.go#L51) 调用 `ListFiles`，目标定义见 [files.go L13](file://internal/storage/files.go#L13)。
- E5 · `applyFilesAndDocs` 在 [sync.go L91](file://internal/incremental/sync.go#L91) 调用 `Context`，目标定义见 [transaction.go L20](file://internal/storage/transaction.go#L20)。
- E6 · `TestSyncUnchangedCaller` 在 [consistency_test.go L11](file://internal/incremental/consistency_test.go#L11) 调用 `newEnv`，目标定义见 [helper_test.go L14](file://internal/incremental/helper_test.go#L14)。
- E7 · `TestSyncUnchangedCaller` 在 [consistency_test.go L12](file://internal/incremental/consistency_test.go#L12) 调用 `writeSource`，目标定义见 [helper_test.go L44](file://internal/incremental/helper_test.go#L44)。
- E8 · `TestSyncUnchangedCaller` 在 [consistency_test.go L13](file://internal/incremental/consistency_test.go#L13) 调用 `mustSync`，目标定义见 [helper_test.go L64](file://internal/incremental/helper_test.go#L64)。
- E9 · `TestSyncUnchangedCaller` 在 [consistency_test.go L15](file://internal/incremental/consistency_test.go#L15) 调用 `writeSource`，目标定义见 [helper_test.go L44](file://internal/incremental/helper_test.go#L44)。
- E10 · `TestSyncUnchangedCaller` 在 [consistency_test.go L16](file://internal/incremental/consistency_test.go#L16) 调用 `mustSync`，目标定义见 [helper_test.go L64](file://internal/incremental/helper_test.go#L64)。
- E11 · `TestSyncUnchangedCaller` 在 [consistency_test.go L20](file://internal/incremental/consistency_test.go#L20) 调用 `ListGraphEdges`，目标定义见 [graph_store.go L102](file://internal/storage/graph_store.go#L102)。
- E12 · `TestSyncUnchangedCaller` 在 [consistency_test.go L24](file://internal/incremental/consistency_test.go#L24) 调用 `nodeByPath`，目标定义见 [helper_test.go L74](file://internal/incremental/helper_test.go#L74)。

### 条件与返回值

以下为源码中的局部分支。判断是否可达时还需检查外层条件和前面的返回语句。

- `normalizePath` 在 [diff.go L65](file://internal/incremental/diff.go#L65) 判断 `!filepath.IsLocal(p)`。该分支执行 `return ""`，见 [diff.go L66](file://internal/incremental/diff.go#L66)。
- `syncEntries` 在 [sync.go L73](file://internal/incremental/sync.go#L73) 判断 `err != nil`。该分支执行 `return result, err`，见 [sync.go L74](file://internal/incremental/sync.go#L74)。


**章节来源** [sync.go L50](file://internal/incremental/sync.go#L50)、[docs.go L15](file://internal/incremental/docs.go#L15)、[source.go L14](file://internal/security/source.go#L14)

## 依赖分析

实际读到 16 个不同的 Go 导入路径。以下每项列出一处导入文件，最多展示十二项。

- `context` — [git_test.go](file://internal/incremental/git_test.go)
- `database/sql` — [consistency_test.go](file://internal/incremental/consistency_test.go)
- `errors` — [git_test.go](file://internal/incremental/git_test.go)
- `os` — [consistency_test.go](file://internal/incremental/consistency_test.go)
- `os/exec` — [git_test.go](file://internal/incremental/git_test.go)
- `path` — [docs.go](file://internal/incremental/docs.go)
- `path/filepath` — [consistency_test.go](file://internal/incremental/consistency_test.go)
- `repo-wiki/internal/config` — [large_test.go](file://internal/incremental/large_test.go)
- `repo-wiki/internal/graph` — [sync.go](file://internal/incremental/sync.go)
- `repo-wiki/internal/model` — [diff.go](file://internal/incremental/diff.go)
- `repo-wiki/internal/retrieval` — [docs.go](file://internal/incremental/docs.go)
- `repo-wiki/internal/scanner` — [git_test.go](file://internal/incremental/git_test.go)

### 来自其他分组的调用

- I1 · `scanAndStore` 在 [files.go L83](file://internal/cmd/files.go#L83) 调用 `Sync`，目标定义见 [sync.go L31](file://internal/incremental/sync.go#L31)。
- I2 · `handleIndex` 在 [index_tool.go L57](file://internal/mcp/index_tool.go#L57) 调用 `Rebuild`，目标定义见 [rebuild.go L19](file://internal/incremental/rebuild.go#L19)。
- I3 · `scanInto` 在 [project_tool.go L102](file://internal/mcp/project_tool.go#L102) 调用 `Sync`，目标定义见 [sync.go L31](file://internal/incremental/sync.go#L31)。
- I4 · `scanProject` 在 [api.go L130](file://internal/web/api.go#L130) 调用 `Sync`，目标定义见 [sync.go L31](file://internal/incremental/sync.go#L31)。
- I5 · `rebuildProject` 在 [api.go L152](file://internal/web/api.go#L152) 调用 `Rebuild`，目标定义见 [rebuild.go L19](file://internal/incremental/rebuild.go#L19)。
- I6 · `collect` 在 [build.go L87](file://internal/wikiexport/build.go#L87) 调用 `Sync`，目标定义见 [sync.go L31](file://internal/incremental/sync.go#L31)。


**章节来源** [git_test.go](file://internal/incremental/git_test.go)、[consistency_test.go](file://internal/incremental/consistency_test.go)、[docs.go](file://internal/incremental/docs.go)

## 性能考虑

在本范围发出的调用边中，`writeSource` 被指向 42 次，定义见 [helper_test.go L44](file://internal/incremental/helper_test.go#L44)。这个数字表示静态引用规模，不代表执行频次或耗时。若要调整该实现，先复核这些调用点，再用实际输入测量延迟与分配量。

**章节来源** [helper_test.go L44](file://internal/incremental/helper_test.go#L44)

## 结论

[本节为通用指导/总结性内容]

变更前按节点 ID 分别检查调用方和被调方。图中的调用仅表示静态分析的候选关系，同名目标可能有多个。每条边需要独立的调用点，间接路径不能作为直接调用的证明。修改后重新生成并校验文档，再用测试核对关键分支的输入和输出。

**章节来源** [consistency_test.go](file://internal/incremental/consistency_test.go)、[diff.go](file://internal/incremental/diff.go)、[docs.go](file://internal/incremental/docs.go)
