# `internal/storage · 1`

<cite>
**本文引用的文件**

- [call_mode.go](file://internal/storage/call_mode.go)
- [calls.go](file://internal/storage/calls.go)
- [conditions.go](file://internal/storage/conditions.go)
- [docs.go](file://internal/storage/docs.go)
- [dsn.go](file://internal/storage/dsn.go)
- [files.go](file://internal/storage/files.go)
- [go_sources.go](file://internal/storage/go_sources.go)
- [graph_build.go](file://internal/storage/graph_build.go)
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

`internal/storage · 1` 覆盖 11 个文件，共 775 行，其中按路径识别的测试文件有 3 个。文件类型分布为 go 11 个。图谱记录了 35 个符号定义和 47 条从本范围发出的静态调用边。

状态为待验证。下文的定义与调用均来自工作区静态快照。先按文件表找到符号，再对照箭头和调用行检查实际分支。表格最多列出十二个文件，完整路径清单见模块索引。

**章节来源** [call_mode.go](file://internal/storage/call_mode.go)、[call_mode_test.go](file://internal/storage/call_mode_test.go)、[calls.go](file://internal/storage/calls.go)

## 核心组件

### 文件自述（首行摘录）

- [docs.go L1](file://internal/storage/docs.go#L1) · `docs 保存知识文档并维护 FTS5 全文索引。`
- [dsn.go L1](file://internal/storage/dsn.go#L1) · `dsn 生成 SQLite 连接串，统一启用 WAL、忙等待与外键。`
- [files.go L1](file://internal/storage/files.go#L1) · `files 保存源码文件的索引元数据。`

| 文件 | 语言与行数 | 定义位置（按源码顺序，最多四处） |
|---|---|---|
| [call_mode.go](file://internal/storage/call_mode.go) | go · 19 | `addCallMode` [call_mode.go L6](file://internal/storage/call_mode.go#L6) |
| [call_mode_test.go](file://internal/storage/call_mode_test.go)（测试） | go · 24 | `TestCallModeMigration` [call_mode_test.go L5](file://internal/storage/call_mode_test.go#L5) |
| [calls.go](file://internal/storage/calls.go) | go · 98 | `createCallCache` [calls.go L12](file://internal/storage/calls.go#L12)、`SaveCallSites` [calls.go L30](file://internal/storage/calls.go#L30)、`CallSitesFor` [calls.go L51](file://internal/storage/calls.go#L51)、`upgradeCallTargets` [calls.go L71](file://internal/storage/calls.go#L71) |
| [calls_test.go](file://internal/storage/calls_test.go)（测试） | go · 62 | `TestCallCacheUpgrade` [calls_test.go L8](file://internal/storage/calls_test.go#L8)、`TestV8MigrationPreservesExistingCalls` [calls_test.go L37](file://internal/storage/calls_test.go#L37) |
| [conditions.go](file://internal/storage/conditions.go) | go · 23 | `SearchConditions` [conditions.go L10](file://internal/storage/conditions.go#L10) |
| [docs.go](file://internal/storage/docs.go) | go · 175 | `UpsertDocs` [docs.go L15](file://internal/storage/docs.go#L15)、`DeleteDocs` [docs.go L45](file://internal/storage/docs.go#L45)、`SearchDocs` [docs.go L60](file://internal/storage/docs.go#L60)、`searchDocs` [docs.go L71](file://internal/storage/docs.go#L71) |
| [dsn.go](file://internal/storage/dsn.go) | go · 56 | `sqliteDSN` [dsn.go L14](file://internal/storage/dsn.go#L14)、`initializeSQLite` [dsn.go L35](file://internal/storage/dsn.go#L35) |
| [files.go](file://internal/storage/files.go) | go · 113 | `ListFiles` [files.go L13](file://internal/storage/files.go#L13)、`GetFile` [files.go L31](file://internal/storage/files.go#L31)、`UpsertFiles` [files.go L45](file://internal/storage/files.go#L45)、`DeleteFiles` [files.go L70](file://internal/storage/files.go#L70) |
| [go_sources.go](file://internal/storage/go_sources.go) | go · 133 | `goFileBudget` [go_sources.go L17](file://internal/storage/go_sources.go#L17)、`goRows` [go_sources.go L19](file://internal/storage/go_sources.go#L19)、`eachGoFile` [go_sources.go L61](file://internal/storage/go_sources.go#L61)、`SearchGoSites` [go_sources.go L92](file://internal/storage/go_sources.go#L92) |
| [graph_build.go](file://internal/storage/graph_build.go) | go · 51 | `createBuildScopes` [graph_build.go L5](file://internal/storage/graph_build.go#L5)、`SaveGraphBuilds` [graph_build.go L17](file://internal/storage/graph_build.go#L17)、`GraphBuilds` [graph_build.go L36](file://internal/storage/graph_build.go#L36) |
| [graph_build_test.go](file://internal/storage/graph_build_test.go)（测试） | go · 21 | `TestGraphBuildMigrationReanalyzesGoOnce` [graph_build_test.go L5](file://internal/storage/graph_build_test.go#L5) |


**章节来源** [docs.go L1](file://internal/storage/docs.go#L1)、[dsn.go L1](file://internal/storage/dsn.go#L1)、[files.go L1](file://internal/storage/files.go#L1)

## 架构总览

```mermaid
flowchart LR
 N1["SaveCallSites · calls.go L30"]
 N2["write · transaction.go L41"]
 N1 -->|L34| N2
 N3["UpdateGraphModule · calls.go L93"]
 N4["countAffected · source_data.go L41"]
 N3 -->|L96| N4
 N5["SearchConditions · conditions.go L10"]
 N6["cleanTokens · docs.go L110"]
 N5 -->|L16| N6
 N7["SearchDocs · docs.go L60"]
 N8["searchDocs · docs.go L71"]
 N7 -->|L61| N8
 N9["matchDocs · docs.go L86"]
 N8 -->|L83| N9
 N10["scopeSQL · scope.go L103"]
 N9 -->|L87| N10
 N11["GetDoc · docs.go L153"]
 N11 -->|L155| N11
 N12["eachGoFile · go_sources.go L61"]
 N13["goRows · go_sources.go L19"]
 N12 -->|L65| N13
```

**图表来源** [calls.go L34](file://internal/storage/calls.go#L34)、[calls.go L96](file://internal/storage/calls.go#L96)、[conditions.go L16](file://internal/storage/conditions.go#L16)、[docs.go L61](file://internal/storage/docs.go#L61)、[docs.go L83](file://internal/storage/docs.go#L83)、[docs.go L87](file://internal/storage/docs.go#L87)、[docs.go L155](file://internal/storage/docs.go#L155)、[go_sources.go L65](file://internal/storage/go_sources.go#L65)


**章节来源** [calls.go L34](file://internal/storage/calls.go#L34)、[conditions.go L16](file://internal/storage/conditions.go#L16)、[docs.go L61](file://internal/storage/docs.go#L61)

## 详细分析

从本组文件可追踪到 4 个其他分组，另有 116 条来自其他分组的调用边。分组是浏览目录，跨组调用可能发生在同一个语言包内。




### 调用路径与分支

箭头表示静态调用。分支条件、循环是否有元素以及提前返回都会影响实际执行路径。

#### 从 `SearchDocs` 到 `scopeSQL`

1. `SearchDocs` [docs.go L60](file://internal/storage/docs.go#L60)。接收者 `*Store`。签名 `func(tokens []string, limit int) ([]model.DocHit, error)`。调用见 `hits, err := s.searchDocs(tokens, limit, false)`。局部判断 `err != nil || s.shared == nil` [docs.go L62](file://internal/storage/docs.go#L62)，成立时执行 `return hits, err` [docs.go L63](file://internal/storage/docs.go#L63)。
2. `searchDocs` [docs.go L71](file://internal/storage/docs.go#L71)。接收者 `*Store`。签名 `func(tokens []string, limit int, knowledgeOnly bool) ([]model.DocHit, error)`。调用 `s.matchDocs`。局部判断 `len(cleaned) == 0` [docs.go L73](file://internal/storage/docs.go#L73)，成立时执行 `return nil, nil` [docs.go L74](file://internal/storage/docs.go#L74)。
3. `matchDocs` [docs.go L86](file://internal/storage/docs.go#L86)。接收者 `*Store`。签名 `func(query string, limit int, knowledgeOnly bool) ([]model.DocHit, error)`。调用 `s.scopeSQL`。局部判断 `err != nil` [docs.go L94](file://internal/storage/docs.go#L94)，成立时返回 [docs.go L95](file://internal/storage/docs.go#L95)。
4. `scopeSQL` [scope.go L103](file://internal/storage/scope.go#L103)。目标定义位于本组之外。
- **变更影响** 若调整 `matchDocs`，还需检查 `SearchConditions` 在 [conditions.go L22](file://internal/storage/conditions.go#L22) 的调用。

```mermaid
flowchart TD
 F0["SearchDocs · docs.go L60"]
 F0 -->|调用 L61| F1["searchDocs · docs.go L71"]
 F1 -->|调用 L83| F2["matchDocs · docs.go L86"]
 F2 -->|调用 L87| F3["scopeSQL · scope.go L103"]
```

**图表来源** [docs.go L61](file://internal/storage/docs.go#L61)、[docs.go L83](file://internal/storage/docs.go#L83)、[docs.go L87](file://internal/storage/docs.go#L87)

- E1 · `SaveCallSites` 在 [calls.go L34](file://internal/storage/calls.go#L34) 调用 `write`，目标定义见 [transaction.go L41](file://internal/storage/transaction.go#L41)。
- E2 · `UpdateGraphModule` 在 [calls.go L96](file://internal/storage/calls.go#L96) 调用 `countAffected`，目标定义见 [source_data.go L41](file://internal/storage/source_data.go#L41)。
- E3 · `SearchConditions` 在 [conditions.go L16](file://internal/storage/conditions.go#L16) 调用 `cleanTokens`，目标定义见 [docs.go L110](file://internal/storage/docs.go#L110)。
- E4 · `SearchDocs` 在 [docs.go L61](file://internal/storage/docs.go#L61) 调用 `searchDocs`，目标定义见 [docs.go L71](file://internal/storage/docs.go#L71)。
- E5 · `searchDocs` 在 [docs.go L83](file://internal/storage/docs.go#L83) 调用 `matchDocs`，目标定义见 [docs.go L86](file://internal/storage/docs.go#L86)。
- E6 · `matchDocs` 在 [docs.go L87](file://internal/storage/docs.go#L87) 调用 `scopeSQL`，目标定义见 [scope.go L103](file://internal/storage/scope.go#L103)。
- E7 · `GetDoc` 在 [docs.go L155](file://internal/storage/docs.go#L155) 调用 `GetDoc`，目标定义见 [docs.go L153](file://internal/storage/docs.go#L153)。
- E8 · `eachGoFile` 在 [go_sources.go L65](file://internal/storage/go_sources.go#L65) 调用 `goRows`，目标定义见 [go_sources.go L19](file://internal/storage/go_sources.go#L19)。
- E9 · `SearchGoSites` 在 [go_sources.go L100](file://internal/storage/go_sources.go#L100) 调用 `goFileBudget`，目标定义见 [go_sources.go L17](file://internal/storage/go_sources.go#L17)。
- E10 · `TestCallModeMigration` 在 [call_mode_test.go L6](file://internal/storage/call_mode_test.go#L6) 调用 `newProjectStore`，目标定义见 [lifecycle_graph_test.go L9](file://internal/storage/lifecycle_graph_test.go#L9)。
- E11 · `TestCallModeMigration` 在 [call_mode_test.go L10](file://internal/storage/call_mode_test.go#L10) 调用 `migrate`，目标定义见 [schema.go L14](file://internal/storage/schema.go#L14)。
- E12 · `TestCallModeMigration` 在 [call_mode_test.go L14](file://internal/storage/call_mode_test.go#L14) 调用 `UpdateGraphModule`，目标定义见 [calls.go L93](file://internal/storage/calls.go#L93)。

### 条件与返回值

以下为源码中的局部分支。判断是否可达时还需检查外层条件和前面的返回语句。

- `SaveCallSites` 在 [calls.go L31](file://internal/storage/calls.go#L31) 判断 `len(calls) == 0`。该分支执行 `return nil`，见 [calls.go L32](file://internal/storage/calls.go#L32)。
- `SearchConditions` 在 [conditions.go L11](file://internal/storage/conditions.go#L11) 判断 `len(groups) < 3 || len(groups) > 12 || limit <= 0`。该分支执行 `return nil, nil`，见 [conditions.go L12](file://internal/storage/conditions.go#L12)。
- `UpsertDocs` 在 [docs.go L16](file://internal/storage/docs.go#L16) 判断 `len(docs) == 0`。该分支执行 `return nil`，见 [docs.go L17](file://internal/storage/docs.go#L17)。
- `initializeSQLite` 在 [dsn.go L51](file://internal/storage/dsn.go#L51) 判断 `!errors.As(err, &sqlErr) || sqlErr.Code()&255 != 5 || time.Now().Add(delay).After(deadline)`。该分支执行 `return err`，见 [dsn.go L52](file://internal/storage/dsn.go#L52)。
- `ListFiles` 在 [files.go L15](file://internal/storage/files.go#L15) 判断 `err != nil`。该分支执行 `return nil, err`，见 [files.go L16](file://internal/storage/files.go#L16)。
- `goRows` 在 [go_sources.go L30](file://internal/storage/go_sources.go#L30) 判断 `len(terms) == 0 || len(terms) > 12`。该分支执行 `return nil, nil`，见 [go_sources.go L31](file://internal/storage/go_sources.go#L31)。
- `SaveGraphBuilds` 在 [graph_build.go L18](file://internal/storage/graph_build.go#L18) 判断 `len(files) == 0`。该分支执行 `return nil`，见 [graph_build.go L19](file://internal/storage/graph_build.go#L19)。
- `CallSitesFor` 在 [calls.go L55](file://internal/storage/calls.go#L55) 判断 `err != nil`。该分支执行 `return nil, err`，见 [calls.go L56](file://internal/storage/calls.go#L56)。
- `SearchConditions` 在 [conditions.go L17](file://internal/storage/conditions.go#L17) 判断 `len(words) == 0 || len(words) > 8`。该分支执行 `return nil, nil`，见 [conditions.go L18](file://internal/storage/conditions.go#L18)。
- `DeleteDocs` 在 [docs.go L46](file://internal/storage/docs.go#L46) 判断 `len(keys) == 0`。该分支执行 `return nil`，见 [docs.go L47](file://internal/storage/docs.go#L47)。
- `UpsertFiles` 在 [files.go L46](file://internal/storage/files.go#L46) 判断 `len(files) == 0`。该分支执行 `return nil`，见 [files.go L47](file://internal/storage/files.go#L47)。
- `goRows` 在 [go_sources.go L55](file://internal/storage/go_sources.go#L55) 判断 `err != nil`。该分支执行 `return nil, err`，见 [go_sources.go L56](file://internal/storage/go_sources.go#L56)。


**章节来源** [docs.go L60](file://internal/storage/docs.go#L60)、[scope.go L103](file://internal/storage/scope.go#L103)、[conditions.go L22](file://internal/storage/conditions.go#L22)

## 依赖分析

实际读到 15 个不同的 Go 导入路径。以下每项列出一处导入文件，最多展示十二项。

- `database/sql` — [call_mode.go](file://internal/storage/call_mode.go)
- `errors` — [docs.go](file://internal/storage/docs.go)
- `fmt` — [docs.go](file://internal/storage/docs.go)
- `go/token` — [go_sources.go](file://internal/storage/go_sources.go)
- `modernc.org/sqlite` — [dsn.go](file://internal/storage/dsn.go)
- `net/url` — [dsn.go](file://internal/storage/dsn.go)
- `path` — [go_sources.go](file://internal/storage/go_sources.go)
- `path/filepath` — [dsn.go](file://internal/storage/dsn.go)
- `repo-wiki/internal/model` — [calls_test.go](file://internal/storage/calls_test.go)
- `repo-wiki/internal/retrieval` — [go_sources.go](file://internal/storage/go_sources.go)
- `strings` — [conditions.go](file://internal/storage/conditions.go)
- `sync` — [dsn.go](file://internal/storage/dsn.go)

### 来自其他分组的调用

- I1 · `scanAndStore` 在 [files.go L75](file://internal/cmd/files.go#L75) 调用 `ListFiles`，目标定义见 [files.go L13](file://internal/storage/files.go#L13)。
- I2 · `qualifiedEngine` 在 [qualified_test.go L79](file://internal/context/qualified_test.go#L79) 调用 `UpsertFiles`，目标定义见 [files.go L45](file://internal/storage/files.go#L45)。
- I3 · `qualifiedEngine` 在 [qualified_test.go L82](file://internal/context/qualified_test.go#L82) 调用 `UpsertDocs`，目标定义见 [docs.go L15](file://internal/storage/docs.go#L15)。
- I4 · `applyBuildScopes` 在 [build_calls.go L20](file://internal/graph/build_calls.go#L20) 调用 `SaveGraphBuilds`，目标定义见 [graph_build.go L17](file://internal/storage/graph_build.go#L17)。
- I5 · `applyBuildScopes` 在 [build_calls.go L23](file://internal/graph/build_calls.go#L23) 调用 `GraphBuilds`，目标定义见 [graph_build.go L36](file://internal/storage/graph_build.go#L36)。
- I6 · `saveCalls` 在 [calls.go L15](file://internal/graph/calls.go#L15) 调用 `SaveCallSites`，目标定义见 [calls.go L30](file://internal/storage/calls.go#L30)。


**章节来源** [call_mode.go](file://internal/storage/call_mode.go)、[docs.go](file://internal/storage/docs.go)、[go_sources.go](file://internal/storage/go_sources.go)

## 性能考虑

在本范围发出的调用边中，`write` 被指向 7 次，定义见 [transaction.go L41](file://internal/storage/transaction.go#L41)。这个数字表示静态引用规模，不代表执行频次或耗时。若要调整该实现，先复核这些调用点，再用实际输入测量延迟与分配量。

**章节来源** [transaction.go L41](file://internal/storage/transaction.go#L41)

## 结论

[本节为通用指导/总结性内容]

变更前按节点 ID 分别检查调用方和被调方。图中的调用仅表示静态分析的候选关系，同名目标可能有多个。每条边需要独立的调用点，间接路径不能作为直接调用的证明。修改后重新生成并校验文档，再用测试核对关键分支的输入和输出。

**章节来源** [call_mode.go](file://internal/storage/call_mode.go)、[call_mode_test.go](file://internal/storage/call_mode_test.go)、[calls.go](file://internal/storage/calls.go)
