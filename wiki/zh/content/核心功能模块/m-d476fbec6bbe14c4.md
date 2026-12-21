# `internal/lifecycle · 2`

<cite>
**本文引用的文件**

- [publish.go](file://internal/lifecycle/publish.go)
- [rollback.go](file://internal/lifecycle/rollback.go)
- [status.go](file://internal/lifecycle/status.go)
- [types.go](file://internal/lifecycle/types.go)
- [write.go](file://internal/lifecycle/write.go)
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

`internal/lifecycle · 2` 覆盖 7 个文件，共 711 行，其中按路径识别的测试文件有 2 个。文件类型分布为 go 7 个。图谱记录了 29 个符号定义和 92 条从本范围发出的静态调用边。

状态为待验证。下文的定义与调用均来自工作区静态快照。先按文件表找到符号，再对照箭头和调用行检查实际分支。表格最多列出十二个文件，完整路径清单见模块索引。

**章节来源** [lifecycle_test.go](file://internal/lifecycle/lifecycle_test.go)、[publish.go](file://internal/lifecycle/publish.go)、[rollback.go](file://internal/lifecycle/rollback.go)

## 核心组件

### 文件自述（首行摘录）

- [publish.go L1](file://internal/lifecycle/publish.go#L1) · `publish 实现知识写入与磁盘文件的原子发布，供 MCP 写入与导出入库共用。`
- [rollback.go L1](file://internal/lifecycle/rollback.go#L1) · `rollback 实现知识版本回滚：恢复历史正文与状态，保留回滚前的版本以便再次追溯。`
- [status.go L1](file://internal/lifecycle/status.go#L1) · `status 实施知识状态流转：可能过期与已失效都必须留痕，不删除文档。`
- [types.go L1](file://internal/lifecycle/types.go#L1) · `Package lifecycle 管理知识生命周期：写入证据、状态流转、冲突保留与任务结束维护。`
- [write.go L1](file://internal/lifecycle/write.go#L1) · `write 实施知识写入：校验证据、保留原知识、记录冲突与贡献日志。`

| 文件 | 语言与行数 | 定义位置（按源码顺序，最多四处） |
|---|---|---|
| [lifecycle_test.go](file://internal/lifecycle/lifecycle_test.go)（测试） | go · 166 | `newStore` [lifecycle_test.go L14](file://internal/lifecycle/lifecycle_test.go#L14)、`TestWritePendingThenVerifiedVersioning` [lifecycle_test.go L38](file://internal/lifecycle/lifecycle_test.go#L38)、`TestWriteVerifiedRequiresEvidence` [lifecycle_test.go L61](file://internal/lifecycle/lifecycle_test.go#L61)、`TestWriteCannotOverrideVerifiedWithoutEvidence` [lifecycle_test.go L77](file://internal/lifecycle/lifecycle_test.go#L77) |
| [publish.go](file://internal/lifecycle/publish.go) | go · 57 | `CanOverrideVerified` [publish.go L13](file://internal/lifecycle/publish.go#L13)、`WriteKnowledgeFile` [publish.go L18](file://internal/lifecycle/publish.go#L18)、`PublishFile` [publish.go L35](file://internal/lifecycle/publish.go#L35) |
| [rollback.go](file://internal/lifecycle/rollback.go) | go · 88 | `Rollback` [rollback.go L14](file://internal/lifecycle/rollback.go#L14)、`rollback` [rollback.go L26](file://internal/lifecycle/rollback.go#L26)、`restoreVersion` [rollback.go L61](file://internal/lifecycle/rollback.go#L61) |
| [rollback_test.go](file://internal/lifecycle/rollback_test.go)（测试） | go · 70 | `TestWriteSavesVersionsAndRollback` [rollback_test.go L11](file://internal/lifecycle/rollback_test.go#L11)、`TestRollbackEvidenceAndDowngrade` [rollback_test.go L46](file://internal/lifecycle/rollback_test.go#L46) |
| [status.go](file://internal/lifecycle/status.go) | go · 86 | `MarkPossiblyStale` [status.go L14](file://internal/lifecycle/status.go#L14)、`markStale` [status.go L33](file://internal/lifecycle/status.go#L33)、`Deprecate` [status.go L61](file://internal/lifecycle/status.go#L61)、`deprecate` [status.go L71](file://internal/lifecycle/status.go#L71) |
| [types.go](file://internal/lifecycle/types.go) | go · 74 | `Conflicts` [types.go L67](file://internal/lifecycle/types.go#L67)、`ResolveConflict` [types.go L72](file://internal/lifecycle/types.go#L72) |
| [write.go](file://internal/lifecycle/write.go) | go · 170 | `WriteKnowledge` [write.go L16](file://internal/lifecycle/write.go#L16)、`changeKnowledge` [write.go L28](file://internal/lifecycle/write.go#L28)、`writeKnowledge` [write.go L41](file://internal/lifecycle/write.go#L41)、`persistKnowledge` [write.go L72](file://internal/lifecycle/write.go#L72) |


**章节来源** [publish.go L1](file://internal/lifecycle/publish.go#L1)、[rollback.go L1](file://internal/lifecycle/rollback.go#L1)、[status.go L1](file://internal/lifecycle/status.go#L1)

## 架构总览

```mermaid
flowchart LR
 N1["CanOverrideVerified · publish.go L13"]
 N2["canOverrideVerified · write.go L137"]
 N1 -->|L14| N2
 N3["WriteKnowledgeFile · publish.go L18"]
 N4["Transaction · transaction.go L35"]
 N3 -->|L20| N4
 N5["PublishFile · publish.go L35"]
 N6["Context · transaction.go L20"]
 N5 -->|L53| N6
 N7["Rollback · rollback.go L14"]
 N8["changeKnowledge · write.go L28"]
 N7 -->|L21| N8
 N9["rollback · rollback.go L26"]
 N10["GetDocVersion · version_store.go L47"]
 N9 -->|L27| N10
 N11["restoreVersion · rollback.go L61"]
 N12["UpsertDocs · docs.go L15"]
 N11 -->|L68| N12
 N13["markStale · status.go L33"]
 N14["GetDocMeta · lifecycle_store.go L60"]
 N13 -->|L39| N14
 N15["deprecate · status.go L71"]
 N16["SetDocStatus · lifecycle_store.go L115"]
 N15 -->|L79| N16
```

**图表来源** [publish.go L14](file://internal/lifecycle/publish.go#L14)、[publish.go L20](file://internal/lifecycle/publish.go#L20)、[publish.go L53](file://internal/lifecycle/publish.go#L53)、[rollback.go L21](file://internal/lifecycle/rollback.go#L21)、[rollback.go L27](file://internal/lifecycle/rollback.go#L27)、[rollback.go L68](file://internal/lifecycle/rollback.go#L68)、[status.go L39](file://internal/lifecycle/status.go#L39)、[status.go L79](file://internal/lifecycle/status.go#L79)


**章节来源** [publish.go L14](file://internal/lifecycle/publish.go#L14)、[rollback.go L21](file://internal/lifecycle/rollback.go#L21)、[status.go L39](file://internal/lifecycle/status.go#L39)

## 详细分析

从本组文件可追踪到 4 个其他分组，另有 38 条来自其他分组的调用边。分组是浏览目录，跨组调用可能发生在同一个语言包内。




### 调用路径与分支

箭头表示静态调用。分支条件、循环是否有元素以及提前返回都会影响实际执行路径。

#### 从 `Rollback` 到 `Transaction`

1. `Rollback` [rollback.go L14](file://internal/lifecycle/rollback.go#L14)。签名 `func(store *storage.Store, docKey string, version int) (WriteOutcome, error)`。调用 `changeKnowledge`。局部判断 `store == nil` [rollback.go L15](file://internal/lifecycle/rollback.go#L15)，成立时返回 [rollback.go L16](file://internal/lifecycle/rollback.go#L16)。
2. `changeKnowledge` [write.go L28](file://internal/lifecycle/write.go#L28)。签名 `func(store *storage.Store, fn func(*storage.Store) (WriteOutcome, error)) (WriteOutcome, error)`。调用 `store.Transaction`。调用后若 `err != nil` [write.go L35](file://internal/lifecycle/write.go#L35)，提前返回 [write.go L36](file://internal/lifecycle/write.go#L36)。
3. `Transaction` [transaction.go L35](file://internal/storage/transaction.go#L35)。目标定义位于本组之外。
- **变更影响** 若调整 `Transaction`，还需检查 `WriteKnowledgeFile` 在 [publish.go L20](file://internal/lifecycle/publish.go#L20) 的调用。

```mermaid
flowchart TD
 F0["Rollback · rollback.go L14"]
 F0 -->|调用 L21| F1["changeKnowledge · write.go L28"]
 F1 -->|调用 L30| F2["Transaction · transaction.go L35"]
```

**图表来源** [rollback.go L21](file://internal/lifecycle/rollback.go#L21)、[write.go L30](file://internal/lifecycle/write.go#L30)

- E1 · `CanOverrideVerified` 在 [publish.go L14](file://internal/lifecycle/publish.go#L14) 调用 `canOverrideVerified`，目标定义见 [write.go L137](file://internal/lifecycle/write.go#L137)。
- E2 · `WriteKnowledgeFile` 在 [publish.go L20](file://internal/lifecycle/publish.go#L20) 调用 `Transaction`，目标定义见 [transaction.go L35](file://internal/storage/transaction.go#L35)。
- E3 · `PublishFile` 在 [publish.go L53](file://internal/lifecycle/publish.go#L53) 调用 `Context`，目标定义见 [transaction.go L20](file://internal/storage/transaction.go#L20)。
- E4 · `Rollback` 在 [rollback.go L21](file://internal/lifecycle/rollback.go#L21) 调用 `changeKnowledge`，目标定义见 [write.go L28](file://internal/lifecycle/write.go#L28)。
- E5 · `rollback` 在 [rollback.go L27](file://internal/lifecycle/rollback.go#L27) 调用 `GetDocVersion`，目标定义见 [version_store.go L47](file://internal/storage/version_store.go#L47)。
- E6 · `restoreVersion` 在 [rollback.go L68](file://internal/lifecycle/rollback.go#L68) 调用 `UpsertDocs`，目标定义见 [docs.go L15](file://internal/storage/docs.go#L15)。
- E7 · `markStale` 在 [status.go L39](file://internal/lifecycle/status.go#L39) 调用 `GetDocMeta`，目标定义见 [lifecycle_store.go L60](file://internal/storage/lifecycle_store.go#L60)。
- E8 · `deprecate` 在 [status.go L79](file://internal/lifecycle/status.go#L79) 调用 `SetDocStatus`，目标定义见 [lifecycle_store.go L115](file://internal/storage/lifecycle_store.go#L115)。
- E9 · `Conflicts` 在 [types.go L68](file://internal/lifecycle/types.go#L68) 调用 `ListConflicts`，目标定义见 [lifecycle_store.go L198](file://internal/storage/lifecycle_store.go#L198)。
- E10 · `WriteKnowledge` 在 [write.go L20](file://internal/lifecycle/write.go#L20) 调用 `validateWrite`，目标定义见 [write.go L117](file://internal/lifecycle/write.go#L117)。
- E11 · `writeKnowledge` 在 [write.go L46](file://internal/lifecycle/write.go#L46) 调用 `GetDoc`，目标定义见 [docs.go L153](file://internal/storage/docs.go#L153)。
- E12 · `persistKnowledge` 在 [write.go L94](file://internal/lifecycle/write.go#L94) 调用 `UpsertDocMeta`，目标定义见 [lifecycle_store.go L15](file://internal/storage/lifecycle_store.go#L15)。

### 条件与返回值

以下为源码中的局部分支。判断是否可达时还需检查外层条件和前面的返回语句。

- `PublishFile` 在 [publish.go L41](file://internal/lifecycle/publish.go#L41) 判断 `err != nil`。该分支执行 `return err`，见 [publish.go L42](file://internal/lifecycle/publish.go#L42)。
- `MarkPossiblyStale` 在 [status.go L27](file://internal/lifecycle/status.go#L27) 判断 `err != nil`。该分支执行 `return 0, err`，见 [status.go L28](file://internal/lifecycle/status.go#L28)。
- `canOverrideVerified` 在 [write.go L138](file://internal/lifecycle/write.go#L138) 判断 `in.Status != model.StatusVerified || len(nonEmpty(in.SourceFiles)) == 0`。该分支执行 `return false`，见 [write.go L139](file://internal/lifecycle/write.go#L139)。
- `PublishFile` 在 [publish.go L47](file://internal/lifecycle/publish.go#L47) 判断 `err != nil`。该分支执行 `return err`，见 [publish.go L48](file://internal/lifecycle/publish.go#L48)。
- `markStale` 在 [status.go L40](file://internal/lifecycle/status.go#L40) 判断 `err != nil`。该分支执行 `return marked, err`，见 [status.go L41](file://internal/lifecycle/status.go#L41)。
- `canOverrideVerified` 在 [write.go L141](file://internal/lifecycle/write.go#L141) 判断 `strings.TrimSpace(in.Basis) == ""`。该分支执行 `return false`，见 [write.go L142](file://internal/lifecycle/write.go#L142)。
- `PublishFile` 在 [publish.go L50](file://internal/lifecycle/publish.go#L50) 判断 `closeErr != nil`。该分支执行 `return closeErr`，见 [publish.go L51](file://internal/lifecycle/publish.go#L51)。
- `deprecate` 在 [status.go L73](file://internal/lifecycle/status.go#L73) 判断 `err != nil`。该分支执行 `return err`，见 [status.go L74](file://internal/lifecycle/status.go#L74)。
- `canOverrideVerified` 在 [write.go L146](file://internal/lifecycle/write.go#L146) 判断 `!contains(in.SourceFiles, oldSrc) && !strings.Contains(in.Basis, oldSrc)`。该分支执行 `return false`，见 [write.go L147](file://internal/lifecycle/write.go#L147)。
- `contains` 在 [write.go L165](file://internal/lifecycle/write.go#L165) 判断 `s == v`。该分支执行 `return true`，见 [write.go L166](file://internal/lifecycle/write.go#L166)。


**章节来源** [rollback.go L14](file://internal/lifecycle/rollback.go#L14)、[write.go L28](file://internal/lifecycle/write.go#L28)、[transaction.go L35](file://internal/storage/transaction.go#L35)

## 依赖分析

实际读到 9 个不同的 Go 导入路径。以下每项列出一处导入文件，最多展示十二项。

- `errors` — [rollback.go](file://internal/lifecycle/rollback.go)
- `fmt` — [rollback.go](file://internal/lifecycle/rollback.go)
- `os` — [lifecycle_test.go](file://internal/lifecycle/lifecycle_test.go)
- `path/filepath` — [lifecycle_test.go](file://internal/lifecycle/lifecycle_test.go)
- `repo-wiki/internal/model` — [lifecycle_test.go](file://internal/lifecycle/lifecycle_test.go)
- `repo-wiki/internal/retrieval` — [rollback.go](file://internal/lifecycle/rollback.go)
- `repo-wiki/internal/storage` — [lifecycle_test.go](file://internal/lifecycle/lifecycle_test.go)
- `strings` — [lifecycle_test.go](file://internal/lifecycle/lifecycle_test.go)
- `testing` — [lifecycle_test.go](file://internal/lifecycle/lifecycle_test.go)

### 来自其他分组的调用

- I1 · `processCard` 在 [ingest.go L97](file://internal/ingest/ingest.go#L97) 调用 `CanOverrideVerified`，目标定义见 [publish.go L13](file://internal/lifecycle/publish.go#L13)。
- I2 · `processCard` 在 [ingest.go L114](file://internal/ingest/ingest.go#L114) 调用 `WriteKnowledgeFile`，目标定义见 [publish.go L18](file://internal/lifecycle/publish.go#L18)。
- I3 · `processCard` 在 [ingest.go L116](file://internal/ingest/ingest.go#L116) 调用 `WriteKnowledge`，目标定义见 [write.go L16](file://internal/lifecycle/write.go#L16)。
- I4 · `TestFromExportPreservesVerifiedConflict` 在 [ingest_test.go L143](file://internal/ingest/ingest_test.go#L143) 调用 `WriteKnowledge`，目标定义见 [write.go L16](file://internal/lifecycle/write.go#L16)。
- I5 · `TestCleanupCandidatesFindMissingSourcesOnly` 在 [cleanup_test.go L41](file://internal/lifecycle/cleanup_test.go#L41) 调用 `WriteKnowledge`，目标定义见 [write.go L16](file://internal/lifecycle/write.go#L16)。
- I6 · `TestCleanupCandidatesFindMissingSourcesOnly` 在 [cleanup_test.go L45](file://internal/lifecycle/cleanup_test.go#L45) 调用 `WriteKnowledge`，目标定义见 [write.go L16](file://internal/lifecycle/write.go#L16)。


**章节来源** [rollback.go](file://internal/lifecycle/rollback.go)、[lifecycle_test.go](file://internal/lifecycle/lifecycle_test.go)、[ingest.go L97](file://internal/ingest/ingest.go#L97)

## 性能考虑

在本范围发出的调用边中，`WriteKnowledge` 被指向 16 次，定义见 [write.go L16](file://internal/lifecycle/write.go#L16)。这个数字表示静态引用规模，不代表执行频次或耗时。若要调整该实现，先复核这些调用点，再用实际输入测量延迟与分配量。

**章节来源** [write.go L16](file://internal/lifecycle/write.go#L16)

## 结论

[本节为通用指导/总结性内容]

变更前按节点 ID 分别检查调用方和被调方。图中的调用仅表示静态分析的候选关系，同名目标可能有多个。每条边需要独立的调用点，间接路径不能作为直接调用的证明。修改后重新生成并校验文档，再用测试核对关键分支的输入和输出。

**章节来源** [lifecycle_test.go](file://internal/lifecycle/lifecycle_test.go)、[publish.go](file://internal/lifecycle/publish.go)、[rollback.go](file://internal/lifecycle/rollback.go)
