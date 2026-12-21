# `internal/wikiexport · 2`

<cite>
**本文引用的文件**

- [catalog.go](file://internal/wikiexport/catalog.go)
- [claims.go](file://internal/wikiexport/claims.go)
- [cost.go](file://internal/wikiexport/cost.go)
- [draft.go](file://internal/wikiexport/draft.go)
- [entry.go](file://internal/wikiexport/entry.go)
- [evidence.go](file://internal/wikiexport/evidence.go)
- [excerpts.go](file://internal/wikiexport/excerpts.go)
- [facts.go](file://internal/wikiexport/facts.go)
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

`internal/wikiexport · 2` 覆盖 11 个文件，共 1331 行，其中按路径识别的测试文件有 3 个。文件类型分布为 go 11 个。图谱记录了 49 个符号定义和 112 条从本范围发出的静态调用边。

状态为待验证。下文的定义与调用均来自工作区静态快照。先按文件表找到符号，再对照箭头和调用行检查实际分支。表格最多列出十二个文件，完整路径清单见模块索引。

**章节来源** [build_scope_test.go](file://internal/wikiexport/build_scope_test.go)、[catalog.go](file://internal/wikiexport/catalog.go)、[claims.go](file://internal/wikiexport/claims.go)

## 核心组件

### 文件自述（首行摘录）

- [catalog.go L1](file://internal/wikiexport/catalog.go#L1) · `Package wikiexport 从工作区快照生成离线文档，所有导出物与知识库状态分离。`

| 文件 | 语言与行数 | 定义位置（按源码顺序，最多四处） |
|---|---|---|
| [build_scope_test.go](file://internal/wikiexport/build_scope_test.go)（测试） | go · 52 | `TestDefaultBuildAuditAndSamples` [build_scope_test.go L11](file://internal/wikiexport/build_scope_test.go#L11)、`TestProductionAuditIsolatedFromPackageTests` [build_scope_test.go L44](file://internal/wikiexport/build_scope_test.go#L44) |
| [catalog.go](file://internal/wikiexport/catalog.go) | go · 236 | `digest` [catalog.go L66](file://internal/wikiexport/catalog.go#L66)、`readSources` [catalog.go L71](file://internal/wikiexport/catalog.go#L71)、`snapshot` [catalog.go L97](file://internal/wikiexport/catalog.go#L97)、`group` [catalog.go L143](file://internal/wikiexport/catalog.go#L143) |
| [claims.go](file://internal/wikiexport/claims.go) | go · 111 | `missingCapacity` [claims.go L17](file://internal/wikiexport/claims.go#L17)、`ambiguousMethod` [claims.go L30](file://internal/wikiexport/claims.go#L30)、`flagged` [claims.go L65](file://internal/wikiexport/claims.go#L65)、`mixedCosts` [claims.go L92](file://internal/wikiexport/claims.go#L92) |
| [cost.go](file://internal/wikiexport/cost.go) | go · 37 | `resetsSlice` [cost.go L10](file://internal/wikiexport/cost.go#L10)、`costEvidence` [cost.go L22](file://internal/wikiexport/cost.go#L22) |
| [cost_test.go](file://internal/wikiexport/cost_test.go)（测试） | go · 43 | `TestSliceNotesRequireBuiltinAndReset` [cost_test.go L8](file://internal/wikiexport/cost_test.go#L8)、`TestOverviewCoverageTracksOmittedGroups` [cost_test.go L32](file://internal/wikiexport/cost_test.go#L32) |
| [draft.go](file://internal/wikiexport/draft.go) | go · 205 | `prompt` [draft.go L41](file://internal/wikiexport/draft.go#L41)、`Valid` [draft.go L59](file://internal/wikiexport/draft.go#L59)、`symbolList` [draft.go L76](file://internal/wikiexport/draft.go#L76)、`tasks` [draft.go L84](file://internal/wikiexport/draft.go#L84) |
| [entry.go](file://internal/wikiexport/entry.go) | go · 77 | `usageLine` [entry.go L11](file://internal/wikiexport/entry.go#L11) |
| [evidence.go](file://internal/wikiexport/evidence.go) | go · 161 | `literal` [evidence.go L16](file://internal/wikiexport/evidence.go#L16)、`link` [evidence.go L19](file://internal/wikiexport/evidence.go#L19)、`paths` [evidence.go L29](file://internal/wikiexport/evidence.go#L29)、`stats` [evidence.go L37](file://internal/wikiexport/evidence.go#L37) |
| [excerpts.go](file://internal/wikiexport/excerpts.go) | go · 174 | `candidates` [excerpts.go L37](file://internal/wikiexport/excerpts.go#L37)、`extractSnippet` [excerpts.go L61](file://internal/wikiexport/excerpts.go#L61)、`prepare` [excerpts.go L98](file://internal/wikiexport/excerpts.go#L98)、`samples` [excerpts.go L119](file://internal/wikiexport/excerpts.go#L119) |
| [export_test.go](file://internal/wikiexport/export_test.go)（测试） | go · 98 | `TestDraftCacheIsolationAndReferences` [export_test.go L17](file://internal/wikiexport/export_test.go#L17)、`TestRefsAndUnsafeOutput` [export_test.go L56](file://internal/wikiexport/export_test.go#L56)、`TestCompactIndexAndSectionSources` [export_test.go L80](file://internal/wikiexport/export_test.go#L80) |
| [facts.go](file://internal/wikiexport/facts.go) | go · 137 | `receiverName` [facts.go L19](file://internal/wikiexport/facts.go#L19)、`baseTypeName` [facts.go L27](file://internal/wikiexport/facts.go#L27)、`typeText` [facts.go L45](file://internal/wikiexport/facts.go#L45)、`resultKinds` [facts.go L54](file://internal/wikiexport/facts.go#L54) |


**章节来源** [catalog.go L1](file://internal/wikiexport/catalog.go#L1)、[build_scope_test.go](file://internal/wikiexport/build_scope_test.go)、[claims.go](file://internal/wikiexport/claims.go)

## 架构总览

```mermaid
flowchart LR
 N1["readSources · catalog.go L71"]
 N2["ReadSource · source.go L14"]
 N1 -->|L77| N2
 N3["snapshot · catalog.go L97"]
 N4["Transaction · transaction.go L35"]
 N3 -->|L99| N4
 N5["group · catalog.go L143"]
 N6["digest · catalog.go L66"]
 N5 -->|L161| N6
 N7["link · catalog.go L168"]
 N8["permits · go_audit.go L130"]
 N7 -->|L207| N8
 N9["ambiguousMethod · claims.go L30"]
 N10["snippetFact · facts.go L79"]
 N9 -->|L37| N10
 N11["flagged · claims.go L65"]
 N12["snippetFacts · facts.go L127"]
 N11 -->|L67| N12
 N13["resetsSlice · cost.go L10"]
 N14["callIdent · go_audit.go L116"]
 N13 -->|L11| N14
 N15["costEvidence · cost.go L22"]
 N16["production · build_scope.go L9"]
 N15 -->|L25| N16
```

**图表来源** [catalog.go L77](file://internal/wikiexport/catalog.go#L77)、[catalog.go L99](file://internal/wikiexport/catalog.go#L99)、[catalog.go L161](file://internal/wikiexport/catalog.go#L161)、[catalog.go L207](file://internal/wikiexport/catalog.go#L207)、[claims.go L37](file://internal/wikiexport/claims.go#L37)、[claims.go L67](file://internal/wikiexport/claims.go#L67)、[cost.go L11](file://internal/wikiexport/cost.go#L11)、[cost.go L25](file://internal/wikiexport/cost.go#L25)


**章节来源** [catalog.go L77](file://internal/wikiexport/catalog.go#L77)、[claims.go L37](file://internal/wikiexport/claims.go#L37)、[cost.go L11](file://internal/wikiexport/cost.go#L11)

## 详细分析

从本组文件可追踪到 9 个其他分组，另有 141 条来自其他分组的调用边。分组是浏览目录，跨组调用可能发生在同一个语言包内。




### 调用路径与分支

箭头表示静态调用。分支条件、循环是否有元素以及提前返回都会影响实际执行路径。

#### 从 `drafts` 到 `IsTestPath`

1. `drafts` [draft.go L123](file://internal/wikiexport/draft.go#L123)。接收者 `*catalog`。签名 `func(ctx context.Context, old manifest, next *manifest, o Options, r *Result) error`。调用见 `err := dispatchTasks(ctx, c.tasks(units, old, next, o, r), next, o, r)`。局部判断 `err != nil`，成立时执行 `return err` [draft.go L131](file://internal/wikiexport/draft.go#L131)。
2. `tasks` [draft.go L84](file://internal/wikiexport/draft.go#L84)。接收者 `*catalog`。签名 `func(units []*unit, old manifest, next *manifest, o Options, r *Result) []task`。遍历 `units` 时 [draft.go L86](file://internal/wikiexport/draft.go#L86)。调用见 `p := m.prompt()`。末尾为 `return tasks` [draft.go L119](file://internal/wikiexport/draft.go#L119)。
3. `prompt` [draft.go L41](file://internal/wikiexport/draft.go#L41)。接收者 `*unit`。签名 `func() Prompt`。调用见 `m.sample(12)`。末尾为 `return p` [draft.go L54](file://internal/wikiexport/draft.go#L54)。
4. `sample` [evidence.go L76](file://internal/wikiexport/evidence.go#L76)。接收者 `*unit`。签名 `func(limit int) []call`。遍历 `m.Calls` 时 [evidence.go L80](file://internal/wikiexport/evidence.go#L80)。调用见 `retrieval.IsTestPath(e.From.Path)`。末尾为 `return append(main, rest[:min(len(rest), limit-len(main))]...)` [evidence.go L92](file://internal/wikiexport/evidence.go#L92)。
5. `IsTestPath` [task_weights.go L148](file://internal/retrieval/task_weights.go#L148)。目标定义位于本组之外。
- **变更影响** 若调整 `sample`，还需检查 `diagram` 在 [evidence.go L111](file://internal/wikiexport/evidence.go#L111) 的调用。

```mermaid
flowchart TD
 F0["drafts · draft.go L123"]
 F0 -->|调用 L130| F1["tasks · draft.go L84"]
 F1 -->|调用 L87| F2["prompt · draft.go L41"]
 F2 -->|调用 L45| F3["sample · evidence.go L76"]
 F3 -->|调用 L81| F4["IsTestPath · task_weights.go L148"]
```

**图表来源** [draft.go L130](file://internal/wikiexport/draft.go#L130)、[draft.go L87](file://internal/wikiexport/draft.go#L87)、[draft.go L45](file://internal/wikiexport/draft.go#L45)、[evidence.go L81](file://internal/wikiexport/evidence.go#L81)

- E1 · `readSources` 在 [catalog.go L77](file://internal/wikiexport/catalog.go#L77) 调用 `ReadSource`，目标定义见 [source.go L14](file://internal/security/source.go#L14)。
- E2 · `snapshot` 在 [catalog.go L99](file://internal/wikiexport/catalog.go#L99) 调用 `Transaction`，目标定义见 [transaction.go L35](file://internal/storage/transaction.go#L35)。
- E3 · `group` 在 [catalog.go L161](file://internal/wikiexport/catalog.go#L161) 调用 `digest`，目标定义见 [catalog.go L66](file://internal/wikiexport/catalog.go#L66)。
- E4 · `link` 在 [catalog.go L207](file://internal/wikiexport/catalog.go#L207) 调用 `permits`，目标定义见 [go_audit.go L130](file://internal/wikiexport/go_audit.go#L130)。
- E5 · `ambiguousMethod` 在 [claims.go L37](file://internal/wikiexport/claims.go#L37) 调用 `snippetFact`，目标定义见 [facts.go L79](file://internal/wikiexport/facts.go#L79)。
- E6 · `flagged` 在 [claims.go L67](file://internal/wikiexport/claims.go#L67) 调用 `snippetFacts`，目标定义见 [facts.go L127](file://internal/wikiexport/facts.go#L127)。
- E7 · `resetsSlice` 在 [cost.go L11](file://internal/wikiexport/cost.go#L11) 调用 `callIdent`，目标定义见 [go_audit.go L116](file://internal/wikiexport/go_audit.go#L116)。
- E8 · `costEvidence` 在 [cost.go L25](file://internal/wikiexport/cost.go#L25) 调用 `production`，目标定义见 [build_scope.go L9](file://internal/wikiexport/build_scope.go#L9)。
- E9 · `prompt` 在 [draft.go L44](file://internal/wikiexport/draft.go#L44) 调用 `examples`，目标定义见 [review.go L96](file://internal/wikiexport/review.go#L96)。
- E10 · `Valid` 在 [draft.go L61](file://internal/wikiexport/draft.go#L61) 调用 `parseArticle`，目标定义见 [article.go L36](file://internal/wikiexport/article.go#L36)。
- E11 · `symbolList` 在 [draft.go L79](file://internal/wikiexport/draft.go#L79) 调用 `link`，目标定义见 [evidence.go L19](file://internal/wikiexport/evidence.go#L19)。
- E12 · `tasks` 在 [draft.go L87](file://internal/wikiexport/draft.go#L87) 调用 `prompt`，目标定义见 [draft.go L41](file://internal/wikiexport/draft.go#L41)。

### 条件与返回值

以下为源码中的局部分支。判断是否可达时还需检查外层条件和前面的返回语句。

- `snapshot` 在 [catalog.go L116](file://internal/wikiexport/catalog.go#L116) 判断 `err != nil`。该分支执行 `return nil, err`，见 [catalog.go L117](file://internal/wikiexport/catalog.go#L117)。
- `ambiguousMethod` 在 [claims.go L50](file://internal/wikiexport/claims.go#L50) 判断 `empty && fact != nil && fact.cleanReturns && fact.sliceResult && !fact.nonNilSlice`。该分支执行 `return true`，见 [claims.go L51](file://internal/wikiexport/claims.go#L51)。
- `resetsSlice` 在 [cost.go L15](file://internal/wikiexport/cost.go#L15) 判断 `!ok || s.Low != nil || s.High == nil`。该分支执行 `return false`，见 [cost.go L16](file://internal/wikiexport/cost.go#L16)。
- `Valid` 在 [draft.go L60](file://internal/wikiexport/draft.go#L60) 判断 `len(p.Excerpts) > 0`。该分支执行 `return p.parseArticle(text) != nil`，见 [draft.go L61](file://internal/wikiexport/draft.go#L61)。
- `usageLine` 在 [entry.go L12](file://internal/wikiexport/entry.go#L12) 判断 `fn.Type.TypeParams != nil`。该分支执行 `return ""`，见 [entry.go L13](file://internal/wikiexport/entry.go#L13)。
- `sample` 在 [evidence.go L85](file://internal/wikiexport/evidence.go#L85) 判断 `len(main) == limit`。该分支执行 `return main`，见 [evidence.go L86](file://internal/wikiexport/evidence.go#L86)。
- `samples` 在 [excerpts.go L135](file://internal/wikiexport/excerpts.go#L135) 判断 `len(result) >= 9`。该分支执行 `return result`，见 [excerpts.go L136](file://internal/wikiexport/excerpts.go#L136)。
- `receiverName` 在 [facts.go L20](file://internal/wikiexport/facts.go#L20) 判断 `recv == nil || len(recv.List) == 0`。该分支执行 `return ""`，见 [facts.go L21](file://internal/wikiexport/facts.go#L21)。
- `ambiguousMethod` 在 [claims.go L58](file://internal/wikiexport/claims.go#L58) 判断 `slices.Contains(words, role) && !slices.Contains(words, name)`。该分支执行 `return true`，见 [claims.go L59](file://internal/wikiexport/claims.go#L59)。
- `Valid` 在 [draft.go L69](file://internal/wikiexport/draft.go#L69) 判断 `err != nil || n < 1 || ref[0] == 'E' && n > len(p.Calls) || ref[0] == 'S' && n > len(p.Symbols)`。该分支执行 `return false`，见 [draft.go L70](file://internal/wikiexport/draft.go#L70)。
- `usageLine` 在 [entry.go L17](file://internal/wikiexport/entry.go#L17) 判断 `len(p.Names) == 0`。该分支执行 `return ""`，见 [entry.go L18](file://internal/wikiexport/entry.go#L18)。
- `typeText` 在 [facts.go L47](file://internal/wikiexport/facts.go#L47) 判断 `format.Node(&b, fs, e) != nil`。该分支执行 `return ""`，见 [facts.go L48](file://internal/wikiexport/facts.go#L48)。


**章节来源** [draft.go L123](file://internal/wikiexport/draft.go#L123)、[evidence.go L76](file://internal/wikiexport/evidence.go#L76)、[task_weights.go L148](file://internal/retrieval/task_weights.go#L148)

## 依赖分析

实际读到 34 个不同的 Go 导入路径。以下每项列出一处导入文件，最多展示十二项。

- `bytes` — [catalog.go](file://internal/wikiexport/catalog.go)
- `cmp` — [catalog.go](file://internal/wikiexport/catalog.go)
- `context` — [draft.go](file://internal/wikiexport/draft.go)
- `crypto/sha256` — [catalog.go](file://internal/wikiexport/catalog.go)
- `encoding/hex` — [catalog.go](file://internal/wikiexport/catalog.go)
- `encoding/json` — [draft.go](file://internal/wikiexport/draft.go)
- `errors` — [catalog.go](file://internal/wikiexport/catalog.go)
- `fmt` — [catalog.go](file://internal/wikiexport/catalog.go)
- `go.yaml.in/yaml/v3` — [export_test.go](file://internal/wikiexport/export_test.go)
- `go/ast` — [cost.go](file://internal/wikiexport/cost.go)
- `go/build` — [build_scope_test.go](file://internal/wikiexport/build_scope_test.go)
- `go/format` — [excerpts.go](file://internal/wikiexport/excerpts.go)

### 来自其他分组的调用

- I1 · `adjust` 在 [wiki_ai.go L162](file://internal/cmd/wiki_ai.go#L162) 调用 `Compact`，目标定义见 [excerpts.go L148](file://internal/wikiexport/excerpts.go#L148)。
- I2 · `buildNotes` 在 [active.go L80](file://internal/wikiexport/active.go#L80) 调用 `link`，目标定义见 [evidence.go L19](file://internal/wikiexport/evidence.go#L19)。
- I3 · `buildNotes` 在 [active.go L80](file://internal/wikiexport/active.go#L80) 调用 `literal`，目标定义见 [evidence.go L16](file://internal/wikiexport/evidence.go#L16)。
- I4 · `traceAllocations` 在 [allocation.go L78](file://internal/wikiexport/allocation.go#L78) 调用 `link`，目标定义见 [evidence.go L19](file://internal/wikiexport/evidence.go#L19)。
- I5 · `allocationEvidence` 在 [allocation.go L122](file://internal/wikiexport/allocation.go#L122) 调用 `literal`，目标定义见 [evidence.go L16](file://internal/wikiexport/evidence.go#L16)。
- I6 · `TestGuardedSliceClaims` 在 [allocation_test.go L11](file://internal/wikiexport/allocation_test.go#L11) 调用 `missingCapacity`，目标定义见 [claims.go L17](file://internal/wikiexport/claims.go#L17)。


**章节来源** [catalog.go](file://internal/wikiexport/catalog.go)、[draft.go](file://internal/wikiexport/draft.go)、[export_test.go](file://internal/wikiexport/export_test.go)

## 性能考虑

在本范围发出的调用边中，`link` 被指向 9 次，定义见 [evidence.go L19](file://internal/wikiexport/evidence.go#L19)。这个数字表示静态引用规模，不代表执行频次或耗时。若要调整该实现，先复核这些调用点，再用实际输入测量延迟与分配量。

**章节来源** [evidence.go L19](file://internal/wikiexport/evidence.go#L19)

## 结论

[本节为通用指导/总结性内容]

变更前按节点 ID 分别检查调用方和被调方。图中的调用仅表示静态分析的候选关系，同名目标可能有多个。每条边需要独立的调用点，间接路径不能作为直接调用的证明。修改后重新生成并校验文档，再用测试核对关键分支的输入和输出。

**章节来源** [build_scope_test.go](file://internal/wikiexport/build_scope_test.go)、[catalog.go](file://internal/wikiexport/catalog.go)、[claims.go](file://internal/wikiexport/claims.go)
