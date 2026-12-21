# `internal/wikiexport · 3`

<cite>
**本文引用的文件**

- [facts_claim.go](file://internal/wikiexport/facts_claim.go)
- [flow.go](file://internal/wikiexport/flow.go)
- [flow_ast.go](file://internal/wikiexport/flow_ast.go)
- [flow_render.go](file://internal/wikiexport/flow_render.go)
- [flow_scope.go](file://internal/wikiexport/flow_scope.go)
- [go_audit.go](file://internal/wikiexport/go_audit.go)
- [guards.go](file://internal/wikiexport/guards.go)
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

`internal/wikiexport · 3` 覆盖 11 个文件，共 1134 行，其中按路径识别的测试文件有 4 个。文件类型分布为 go 11 个。图谱记录了 45 个符号定义和 107 条从本范围发出的静态调用边。

状态为待验证。下文的定义与调用均来自工作区静态快照。先按文件表找到符号，再对照箭头和调用行检查实际分支。表格最多列出十二个文件，完整路径清单见模块索引。

**章节来源** [facts_claim.go](file://internal/wikiexport/facts_claim.go)、[facts_test.go](file://internal/wikiexport/facts_test.go)、[flow.go](file://internal/wikiexport/flow.go)

## 核心组件

| 文件 | 语言与行数 | 定义位置（按源码顺序，最多四处） |
|---|---|---|
| [facts_claim.go](file://internal/wikiexport/facts_claim.go) | go · 113 | `sentences` [facts_claim.go L18](file://internal/wikiexport/facts_claim.go#L18)、`factClaim` [facts_claim.go L23](file://internal/wikiexport/facts_claim.go#L23)、`everyFact` [facts_claim.go L53](file://internal/wikiexport/facts_claim.go#L53)、`anyFact` [facts_claim.go L67](file://internal/wikiexport/facts_claim.go#L67) |
| [facts_test.go](file://internal/wikiexport/facts_test.go)（测试） | go · 110 | `TestFactFactsIgnoreUnparseableSnippets` [facts_test.go L5](file://internal/wikiexport/facts_test.go#L5)、`TestFactReceiverMismatchGeneralized` [facts_test.go L21](file://internal/wikiexport/facts_test.go#L21)、`TestFactEmptySliceReturn` [facts_test.go L43](file://internal/wikiexport/facts_test.go#L43)、`TestFactErrorReturn` [facts_test.go L60](file://internal/wikiexport/facts_test.go#L60) |
| [flow.go](file://internal/wikiexport/flow.go) | go · 112 | `flowGraph` [flow.go L18](file://internal/wikiexport/flow.go#L18)、`includes` [flow.go L60](file://internal/wikiexport/flow.go#L60)、`rank` [flow.go L64](file://internal/wikiexport/flow.go#L64)、`choose` [flow.go L88](file://internal/wikiexport/flow.go#L88) |
| [flow_ast.go](file://internal/wikiexport/flow_ast.go) | go · 175 | `newFlowFile` [flow_ast.go L24](file://internal/wikiexport/flow_ast.go#L24)、`line` [flow_ast.go L57](file://internal/wikiexport/flow_ast.go#L57)、`site` [flow_ast.go L61](file://internal/wikiexport/flow_ast.go#L61)、`describe` [flow_ast.go L70](file://internal/wikiexport/flow_ast.go#L70) |
| [flow_render.go](file://internal/wikiexport/flow_render.go) | go · 85 | `flowAnalysis` [flow_render.go L11](file://internal/wikiexport/flow_render.go#L11)、`writePath` [flow_render.go L28](file://internal/wikiexport/flow_render.go#L28)、`chart` [flow_render.go L76](file://internal/wikiexport/flow_render.go#L76) |
| [flow_scope.go](file://internal/wikiexport/flow_scope.go) | go · 127 | `enclosing` [flow_scope.go L10](file://internal/wikiexport/flow_scope.go#L10)、`callShape` [flow_scope.go L58](file://internal/wikiexport/flow_scope.go#L58)、`exitAfter` [flow_scope.go L84](file://internal/wikiexport/flow_scope.go#L84) |
| [flow_test.go](file://internal/wikiexport/flow_test.go)（测试） | go · 136 | `flowNode` [flow_test.go L11](file://internal/wikiexport/flow_test.go#L11)、`flowSource` [flow_test.go L15](file://internal/wikiexport/flow_test.go#L15)、`TestFlowUsesPhysicalEvidence` [flow_test.go L25](file://internal/wikiexport/flow_test.go#L25)、`TestFlowRejectsAmbiguousOrExcludedCalls` [flow_test.go L62](file://internal/wikiexport/flow_test.go#L62) |
| [go_audit.go](file://internal/wikiexport/go_audit.go) | go · 132 | `newAudit` [go_audit.go L36](file://internal/wikiexport/go_audit.go#L36)、`add` [go_audit.go L40](file://internal/wikiexport/go_audit.go#L40)、`check` [go_audit.go L60](file://internal/wikiexport/go_audit.go#L60)、`Import` [go_audit.go L68](file://internal/wikiexport/go_audit.go#L68) |
| [go_audit_test.go](file://internal/wikiexport/go_audit_test.go)（测试） | go · 26 | `TestAuditTargetsByTypeAndPosition` [go_audit_test.go L5](file://internal/wikiexport/go_audit_test.go#L5) |
| [guards.go](file://internal/wikiexport/guards.go) | go · 94 | `guards` [guards.go L12](file://internal/wikiexport/guards.go#L12)、`excerpt` [guards.go L49](file://internal/wikiexport/guards.go#L49)、`branches` [guards.go L72](file://internal/wikiexport/guards.go#L72) |
| [guards_test.go](file://internal/wikiexport/guards_test.go)（测试） | go · 24 | `TestLocalGuardEvidence` [guards_test.go L8](file://internal/wikiexport/guards_test.go#L8) |


**章节来源** [facts_claim.go](file://internal/wikiexport/facts_claim.go)、[facts_test.go](file://internal/wikiexport/facts_test.go)、[flow.go](file://internal/wikiexport/flow.go)

## 架构总览

```mermaid
flowchart LR
 N1["factClaim · facts_claim.go L23"]
 N2["sentences · facts_claim.go L18"]
 N1 -->|L24| N2
 N3["receiverClaim · facts_claim.go L77"]
 N4["packageNamed · facts_claim.go L106"]
 N3 -->|L84| N4
 N5["flowGraph · flow.go L18"]
 N6["production · build_scope.go L9"]
 N5 -->|L22| N6
 N7["choose · flow.go L88"]
 N8["includes · flow.go L60"]
 N7 -->|L98| N8
 N9["newFlowFile · flow_ast.go L24"]
 N10["line · flow_ast.go L57"]
 N9 -->|L34| N10
 N11["describe · flow_ast.go L70"]
 N12["excerpt · guards.go L49"]
 N11 -->|L80| N12
 N13["callContext · flow_ast.go L103"]
 N14["literal · evidence.go L16"]
 N13 -->|L140| N14
 N15["flowAnalysis · flow_render.go L11"]
 N15 -->|L12| N5
```

**图表来源** [facts_claim.go L24](file://internal/wikiexport/facts_claim.go#L24)、[facts_claim.go L84](file://internal/wikiexport/facts_claim.go#L84)、[flow.go L22](file://internal/wikiexport/flow.go#L22)、[flow.go L98](file://internal/wikiexport/flow.go#L98)、[flow_ast.go L34](file://internal/wikiexport/flow_ast.go#L34)、[flow_ast.go L80](file://internal/wikiexport/flow_ast.go#L80)、[flow_ast.go L140](file://internal/wikiexport/flow_ast.go#L140)、[flow_render.go L12](file://internal/wikiexport/flow_render.go#L12)


**章节来源** [facts_claim.go L24](file://internal/wikiexport/facts_claim.go#L24)、[flow.go L22](file://internal/wikiexport/flow.go#L22)、[flow_ast.go L34](file://internal/wikiexport/flow_ast.go#L34)

## 详细分析

从本组文件可追踪到 4 个其他分组，另有 46 条来自其他分组的调用边。分组是浏览目录，跨组调用可能发生在同一个语言包内。




### 调用路径与分支

箭头表示静态调用。分支条件、循环是否有元素以及提前返回都会影响实际执行路径。

#### 从 `flowAnalysis` 到 `excerpt`

1. `flowAnalysis` [flow_render.go L11](file://internal/wikiexport/flow_render.go#L11)。接收者 `*unit`。签名 `func() string`。调用见 `g.writePath(&b, p)`。局部判断 `len(p) == 0` [flow_render.go L14](file://internal/wikiexport/flow_render.go#L14)，成立时执行 `return ""` [flow_render.go L15](file://internal/wikiexport/flow_render.go#L15)。
2. `writePath` [flow_render.go L28](file://internal/wikiexport/flow_render.go#L28)。接收者 `flowGraph`。签名 `func(b *strings.Builder, p flowPath)`。循环条件为 `i <= len(p)` [flow_render.go L40](file://internal/wikiexport/flow_render.go#L40)。调用见 `info := g.files[n.Path].describe(n, edge, cite)`。
3. `describe` [flow_ast.go L70](file://internal/wikiexport/flow_ast.go#L70)。接收者 `*flowFile`。签名 `func(n model.GraphNode, e *call, cite func(int) string) string`。调用位于 `site != nil` 成立的分支 [flow_ast.go L91](file://internal/wikiexport/flow_ast.go#L91)。调用见 `f.callContext(fn, site, cite)`。局部判断 `f == nil` [flow_ast.go L71](file://internal/wikiexport/flow_ast.go#L71)，成立时执行 `return ""` [flow_ast.go L72](file://internal/wikiexport/flow_ast.go#L72)。
4. `callContext` [flow_ast.go L103](file://internal/wikiexport/flow_ast.go#L103)。接收者 `*flowFile`。签名 `func(fn *ast.FuncDecl, site *ast.CallExpr, cite func(int) string) string`。调用见 `text := excerpt(f.fs, statement)`。局部判断 `text != ""`，成立时返回 [flow_ast.go L140](file://internal/wikiexport/flow_ast.go#L140)。
5. `excerpt` [guards.go L49](file://internal/wikiexport/guards.go#L49)。签名 `func(fs *token.FileSet, n ast.Node) string`。局部判断 `n.End()-n.Pos() > 160` [guards.go L50](file://internal/wikiexport/guards.go#L50)，成立时执行 `return ""` [guards.go L51](file://internal/wikiexport/guards.go#L51)。
- **变更影响** 若调整 `excerpt`，还需检查 `localReturn` 在 [flow_ast.go L157](file://internal/wikiexport/flow_ast.go#L157) 的调用。

```mermaid
flowchart TD
 F0["flowAnalysis · flow_render.go L11"]
 F0 -->|调用 L19| F1["writePath · flow_render.go L28"]
 F1 -->|调用 L56| F2["describe · flow_ast.go L70"]
 F2 -->|调用 L93| F3["callContext · flow_ast.go L103"]
 F3 -->|调用 L139| F4["excerpt · guards.go L49"]
```

**图表来源** [flow_render.go L19](file://internal/wikiexport/flow_render.go#L19)、[flow_render.go L56](file://internal/wikiexport/flow_render.go#L56)、[flow_ast.go L93](file://internal/wikiexport/flow_ast.go#L93)、[flow_ast.go L139](file://internal/wikiexport/flow_ast.go#L139)

- E1 · `factClaim` 在 [facts_claim.go L24](file://internal/wikiexport/facts_claim.go#L24) 调用 `sentences`，目标定义见 [facts_claim.go L18](file://internal/wikiexport/facts_claim.go#L18)。
- E2 · `receiverClaim` 在 [facts_claim.go L84](file://internal/wikiexport/facts_claim.go#L84) 调用 `packageNamed`，目标定义见 [facts_claim.go L106](file://internal/wikiexport/facts_claim.go#L106)。
- E3 · `flowGraph` 在 [flow.go L22](file://internal/wikiexport/flow.go#L22) 调用 `production`，目标定义见 [build_scope.go L9](file://internal/wikiexport/build_scope.go#L9)。
- E4 · `choose` 在 [flow.go L98](file://internal/wikiexport/flow.go#L98) 调用 `includes`，目标定义见 [flow.go L60](file://internal/wikiexport/flow.go#L60)。
- E5 · `newFlowFile` 在 [flow_ast.go L34](file://internal/wikiexport/flow_ast.go#L34) 调用 `line`，目标定义见 [flow_ast.go L57](file://internal/wikiexport/flow_ast.go#L57)。
- E6 · `describe` 在 [flow_ast.go L80](file://internal/wikiexport/flow_ast.go#L80) 调用 `excerpt`，目标定义见 [guards.go L49](file://internal/wikiexport/guards.go#L49)。
- E7 · `callContext` 在 [flow_ast.go L140](file://internal/wikiexport/flow_ast.go#L140) 调用 `literal`，目标定义见 [evidence.go L16](file://internal/wikiexport/evidence.go#L16)。
- E8 · `flowAnalysis` 在 [flow_render.go L12](file://internal/wikiexport/flow_render.go#L12) 调用 `flowGraph`，目标定义见 [flow.go L18](file://internal/wikiexport/flow.go#L18)。
- E9 · `writePath` 在 [flow_render.go L34](file://internal/wikiexport/flow_render.go#L34) 调用 `link`，目标定义见 [evidence.go L19](file://internal/wikiexport/evidence.go#L19)。
- E10 · `callShape` 在 [flow_scope.go L61](file://internal/wikiexport/flow_scope.go#L61) 调用 `callIdent`，目标定义见 [go_audit.go L116](file://internal/wikiexport/go_audit.go#L116)。
- E11 · `check` 在 [go_audit.go L63](file://internal/wikiexport/go_audit.go#L63) 调用 `Import`，目标定义见 [go_audit.go L68](file://internal/wikiexport/go_audit.go#L68)。
- E12 · `factClaim` 在 [facts_claim.go L37](file://internal/wikiexport/facts_claim.go#L37) 调用 `everyFact`，目标定义见 [facts_claim.go L53](file://internal/wikiexport/facts_claim.go#L53)。

### 条件与返回值

以下为源码中的局部分支。判断是否可达时还需检查外层条件和前面的返回语句。

- `factClaim` 在 [facts_claim.go L46](file://internal/wikiexport/facts_claim.go#L46) 判断 `p.receiverClaim(sentence, cited)`。该分支执行 `return true`，见 [facts_claim.go L47](file://internal/wikiexport/facts_claim.go#L47)。
- `rank` 在 [flow.go L65](file://internal/wikiexport/flow.go#L65) 判断 `len(p) == 0`。该分支执行 `return 0`，见 [flow.go L66](file://internal/wikiexport/flow.go#L66)。
- `newFlowFile` 在 [flow_ast.go L25](file://internal/wikiexport/flow_ast.go#L25) 判断 `file == nil`。该分支执行 `return nil`，见 [flow_ast.go L26](file://internal/wikiexport/flow_ast.go#L26)。
- `flowAnalysis` 在 [flow_render.go L14](file://internal/wikiexport/flow_render.go#L14) 判断 `len(p) == 0`。该分支执行 `return ""`，见 [flow_render.go L15](file://internal/wikiexport/flow_render.go#L15)。
- `enclosing` 在 [flow_scope.go L51](file://internal/wikiexport/flow_scope.go#L51) 判断 `len(parts) == 0`。该分支执行 `return ""`，见 [flow_scope.go L52](file://internal/wikiexport/flow_scope.go#L52)。
- `add` 在 [go_audit.go L45](file://internal/wikiexport/go_audit.go#L45) 判断 `err != nil`。该分支执行 `return nil`，见 [go_audit.go L46](file://internal/wikiexport/go_audit.go#L46)。
- `guards` 在 [guards.go L13](file://internal/wikiexport/guards.go#L13) 判断 `f == nil`。该分支执行 `return nil`，见 [guards.go L14](file://internal/wikiexport/guards.go#L14)。
- `everyFact` 在 [facts_claim.go L60](file://internal/wikiexport/facts_claim.go#L60) 判断 `!ok(f)`。该分支执行 `return false`，见 [facts_claim.go L61](file://internal/wikiexport/facts_claim.go#L61)。
- `site` 在 [flow_ast.go L64](file://internal/wikiexport/flow_ast.go#L64) 判断 `fn == nil || c == nil || c.Pos() < fn.Body.Pos() || c.End() > fn.Body.End()`。该分支执行 `return nil`，见 [flow_ast.go L65](file://internal/wikiexport/flow_ast.go#L65)。
- `Import` 在 [go_audit.go L70](file://internal/wikiexport/go_audit.go#L70) 判断 `seen && p != nil`。该分支执行 `return p, nil`，见 [go_audit.go L71](file://internal/wikiexport/go_audit.go#L71)。
- `excerpt` 在 [guards.go L50](file://internal/wikiexport/guards.go#L50) 判断 `n.End()-n.Pos() > 160`。该分支执行 `return ""`，见 [guards.go L51](file://internal/wikiexport/guards.go#L51)。
- `anyFact` 在 [facts_claim.go L69](file://internal/wikiexport/facts_claim.go#L69) 判断 `has(f) && ok(f)`。该分支执行 `return true`，见 [facts_claim.go L70](file://internal/wikiexport/facts_claim.go#L70)。


**章节来源** [flow_render.go L11](file://internal/wikiexport/flow_render.go#L11)、[flow_ast.go L70](file://internal/wikiexport/flow_ast.go#L70)、[guards.go L49](file://internal/wikiexport/guards.go#L49)

## 依赖分析

实际读到 15 个不同的 Go 导入路径。以下每项列出一处导入文件，最多展示十二项。

- `errors` — [go_audit.go](file://internal/wikiexport/go_audit.go)
- `fmt` — [flow_ast.go](file://internal/wikiexport/flow_ast.go)
- `go/ast` — [flow_ast.go](file://internal/wikiexport/flow_ast.go)
- `go/format` — [guards.go](file://internal/wikiexport/guards.go)
- `go/parser` — [go_audit.go](file://internal/wikiexport/go_audit.go)
- `go/token` — [facts_claim.go](file://internal/wikiexport/facts_claim.go)
- `go/types` — [go_audit.go](file://internal/wikiexport/go_audit.go)
- `maps` — [go_audit.go](file://internal/wikiexport/go_audit.go)
- `path` — [flow.go](file://internal/wikiexport/flow.go)
- `regexp` — [facts_claim.go](file://internal/wikiexport/facts_claim.go)
- `repo-wiki/internal/model` — [flow_ast.go](file://internal/wikiexport/flow_ast.go)
- `repo-wiki/internal/retrieval` — [flow.go](file://internal/wikiexport/flow.go)

### 来自其他分组的调用

- I1 · `synchronous` 在 [active.go L26](file://internal/wikiexport/active.go#L26) 调用 `site`，目标定义见 [flow_ast.go L61](file://internal/wikiexport/flow_ast.go#L61)。
- I2 · `dynamicMake` 在 [allocation.go L12](file://internal/wikiexport/allocation.go#L12) 调用 `callIdent`，目标定义见 [go_audit.go L116](file://internal/wikiexport/go_audit.go#L116)。
- I3 · `traceAllocations` 在 [allocation.go L68](file://internal/wikiexport/allocation.go#L68) 调用 `flowGraph`，目标定义见 [flow.go L18](file://internal/wikiexport/flow.go#L18)。
- I4 · `TestTraceAllocationsAndNegatedClaim` 在 [allocation_test.go L23](file://internal/wikiexport/allocation_test.go#L23) 调用 `newAudit`，目标定义见 [go_audit.go L36](file://internal/wikiexport/go_audit.go#L36)。
- I5 · `TestTraceAllocationsAndNegatedClaim` 在 [allocation_test.go L25](file://internal/wikiexport/allocation_test.go#L25) 调用 `add`，目标定义见 [go_audit.go L40](file://internal/wikiexport/go_audit.go#L40)。
- I6 · `TestTraceAllocationsAndNegatedClaim` 在 [allocation_test.go L32](file://internal/wikiexport/allocation_test.go#L32) 调用 `newFlowFile`，目标定义见 [flow_ast.go L24](file://internal/wikiexport/flow_ast.go#L24)。


**章节来源** [go_audit.go](file://internal/wikiexport/go_audit.go)、[flow_ast.go](file://internal/wikiexport/flow_ast.go)、[guards.go](file://internal/wikiexport/guards.go)

## 性能考虑

在本范围发出的调用边中，`factClaim` 被指向 13 次，定义见 [facts_claim.go L23](file://internal/wikiexport/facts_claim.go#L23)。这个数字表示静态引用规模，不代表执行频次或耗时。若要调整该实现，先复核这些调用点，再用实际输入测量延迟与分配量。

**章节来源** [facts_claim.go L23](file://internal/wikiexport/facts_claim.go#L23)

## 结论

[本节为通用指导/总结性内容]

变更前按节点 ID 分别检查调用方和被调方。图中的调用仅表示静态分析的候选关系，同名目标可能有多个。每条边需要独立的调用点，间接路径不能作为直接调用的证明。修改后重新生成并校验文档，再用测试核对关键分支的输入和输出。

**章节来源** [facts_claim.go](file://internal/wikiexport/facts_claim.go)、[facts_test.go](file://internal/wikiexport/facts_test.go)、[flow.go](file://internal/wikiexport/flow.go)
