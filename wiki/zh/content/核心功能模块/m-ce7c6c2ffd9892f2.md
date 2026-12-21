# `internal/wikiexport · 4`

<cite>
**本文引用的文件**

- [method.go](file://internal/wikiexport/method.go)
- [output.go](file://internal/wikiexport/output.go)
- [overview.go](file://internal/wikiexport/overview.go)
- [overview_refs.go](file://internal/wikiexport/overview_refs.go)
- [overview_render.go](file://internal/wikiexport/overview_render.go)
- [pages.go](file://internal/wikiexport/pages.go)
- [peer.go](file://internal/wikiexport/peer.go)
- [quick.go](file://internal/wikiexport/quick.go)
- [quick_demo.go](file://internal/wikiexport/quick_demo.go)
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

`internal/wikiexport · 4` 覆盖 11 个文件，共 1893 行，其中按路径识别的测试文件有 2 个。文件类型分布为 go 11 个。图谱记录了 65 个符号定义和 186 条从本范围发出的静态调用边。

状态为待验证。下文的定义与调用均来自工作区静态快照。先按文件表找到符号，再对照箭头和调用行检查实际分支。表格最多列出十二个文件，完整路径清单见模块索引。

**章节来源** [method.go](file://internal/wikiexport/method.go)、[output.go](file://internal/wikiexport/output.go)、[overview.go](file://internal/wikiexport/overview.go)

## 核心组件

| 文件 | 语言与行数 | 定义位置（按源码顺序，最多四处） |
|---|---|---|
| [method.go](file://internal/wikiexport/method.go) | go · 49 | `qualifiedName` [method.go L10](file://internal/wikiexport/method.go#L10)、`effectMatches` [method.go L21](file://internal/wikiexport/method.go#L21)、`costScope` [method.go L34](file://internal/wikiexport/method.go#L34) |
| [output.go](file://internal/wikiexport/output.go) | go · 235 | `safeTarget` [output.go L38](file://internal/wikiexport/output.go#L38)、`read` [output.go L61](file://internal/wikiexport/output.go#L61)、`previous` [output.go L81](file://internal/wikiexport/output.go#L81)、`splitManual` [output.go L98](file://internal/wikiexport/output.go#L98) |
| [overview.go](file://internal/wikiexport/overview.go) | go · 182 | `prompt` [overview.go L29](file://internal/wikiexport/overview.go#L29)、`guidedStart` [overview.go L34](file://internal/wikiexport/overview.go#L34)、`sourcePairs` [overview.go L47](file://internal/wikiexport/overview.go#L47)、`signature` [overview.go L61](file://internal/wikiexport/overview.go#L61) |
| [overview_refs.go](file://internal/wikiexport/overview_refs.go) | go · 141 | `overviewRefs` [overview_refs.go L15](file://internal/wikiexport/overview_refs.go#L15) |
| [overview_render.go](file://internal/wikiexport/overview_render.go) | go · 187 | `validOverview` [overview_render.go L12](file://internal/wikiexport/overview_render.go#L12)、`navigation` [overview_render.go L59](file://internal/wikiexport/overview_render.go#L59)、`architecture` [overview_render.go L108](file://internal/wikiexport/overview_render.go#L108)、`extractedOverview` [overview_render.go L161](file://internal/wikiexport/overview_render.go#L161) |
| [overview_test.go](file://internal/wikiexport/overview_test.go)（测试） | go · 174 | `report` [overview_test.go L14](file://internal/wikiexport/overview_test.go#L14)、`synthesisCatalog` [overview_test.go L23](file://internal/wikiexport/overview_test.go#L23)、`TestModuleBarrierAndOverviewCache` [overview_test.go L35](file://internal/wikiexport/overview_test.go#L35)、`TestOverviewReferencesAndEntry` [overview_test.go L84](file://internal/wikiexport/overview_test.go#L84) |
| [pages.go](file://internal/wikiexport/pages.go) | go · 172 | `goImports` [pages.go L17](file://internal/wikiexport/pages.go#L17)、`stack` [pages.go L31](file://internal/wikiexport/pages.go#L31)、`style` [pages.go L55](file://internal/wikiexport/pages.go#L55)、`boundary` [pages.go L87](file://internal/wikiexport/pages.go#L87) |
| [peer.go](file://internal/wikiexport/peer.go) | go · 220 | `ReviewInput` [peer.go L20](file://internal/wikiexport/peer.go#L20)、`Revise` [peer.go L43](file://internal/wikiexport/peer.go#L43)、`approved` [peer.go L87](file://internal/wikiexport/peer.go#L87)、`repairAudited` [peer.go L100](file://internal/wikiexport/peer.go#L100) |
| [peer_test.go](file://internal/wikiexport/peer_test.go)（测试） | go · 213 | `TestPeerDisambiguatesCosts` [peer_test.go L14](file://internal/wikiexport/peer_test.go#L14)、`TestGuidedStartAndNilEvidence` [peer_test.go L21](file://internal/wikiexport/peer_test.go#L21)、`TestPeerGoUnitsAndMethod` [peer_test.go L31](file://internal/wikiexport/peer_test.go#L31)、`TestBuildNotesCountsAllActiveFiles` [peer_test.go L45](file://internal/wikiexport/peer_test.go#L45) |
| [quick.go](file://internal/wikiexport/quick.go) | go · 202 | `prepareQuick` [quick.go L21](file://internal/wikiexport/quick.go#L21)、`quickDecl` [quick.go L60](file://internal/wikiexport/quick.go#L60)、`quickExamples` [quick.go L116](file://internal/wikiexport/quick.go#L116)、`quickStart` [quick.go L156](file://internal/wikiexport/quick.go#L156) |
| [quick_demo.go](file://internal/wikiexport/quick_demo.go) | go · 118 | `quickInvocation` [quick_demo.go L21](file://internal/wikiexport/quick_demo.go#L21)、`quickArgument` [quick_demo.go L52](file://internal/wikiexport/quick_demo.go#L52)、`quickPrintable` [quick_demo.go L75](file://internal/wikiexport/quick_demo.go#L75)、`renderDemo` [quick_demo.go L87](file://internal/wikiexport/quick_demo.go#L87) |


**章节来源** [method.go](file://internal/wikiexport/method.go)、[output.go](file://internal/wikiexport/output.go)、[overview.go](file://internal/wikiexport/overview.go)

## 架构总览

```mermaid
flowchart LR
 N1["costScope · method.go L34"]
 N2["qualifiedName · method.go L10"]
 N1 -->|L45| N2
 N3["safeTarget · output.go L38"]
 N4["ResolveForWrite · path.go L114"]
 N3 -->|L39| N4
 N5["read · output.go L61"]
 N5 -->|L62| N3
 N6["previous · output.go L81"]
 N6 -->|L83| N5
 N7["changes · output.go L117"]
 N8["splitManual · output.go L98"]
 N7 -->|L132| N8
 N9["publish · output.go L162"]
 N10["validRefs · refs.go L11"]
 N9 -->|L165| N10
 N11["apply · output.go L196"]
 N12["digest · catalog.go L66"]
 N11 -->|L211| N12
 N13["sourcePairs · overview.go L47"]
 N14["sample · evidence.go L76"]
 N13 -->|L49| N14
```

**图表来源** [method.go L45](file://internal/wikiexport/method.go#L45)、[output.go L39](file://internal/wikiexport/output.go#L39)、[output.go L62](file://internal/wikiexport/output.go#L62)、[output.go L83](file://internal/wikiexport/output.go#L83)、[output.go L132](file://internal/wikiexport/output.go#L132)、[output.go L165](file://internal/wikiexport/output.go#L165)、[output.go L211](file://internal/wikiexport/output.go#L211)、[overview.go L49](file://internal/wikiexport/overview.go#L49)


**章节来源** [method.go L45](file://internal/wikiexport/method.go#L45)、[output.go L39](file://internal/wikiexport/output.go#L39)、[overview.go L49](file://internal/wikiexport/overview.go#L49)

## 详细分析

从本组文件可追踪到 5 个其他分组，另有 60 条来自其他分组的调用边。分组是浏览目录，跨组调用可能发生在同一个语言包内。




### 调用路径与分支

箭头表示静态调用。分支条件、循环是否有元素以及提前返回都会影响实际执行路径。

#### 从 `publish` 到 `ResolveForWrite`

1. `publish` [output.go L162](file://internal/wikiexport/output.go#L162)。接收者 `bundle`。签名 `func(root string, old, next manifest, r *Result, check bool) error`。调用见 `edits, err := out.changes(root, old, next, r)`。调用后若 `err != nil` [output.go L171](file://internal/wikiexport/output.go#L171)，执行 `return err` [output.go L172](file://internal/wikiexport/output.go#L172)。
2. `changes` [output.go L117](file://internal/wikiexport/output.go#L117)。接收者 `bundle`。签名 `func(root string, old, next manifest, r *Result) ([]change, error)`。遍历 `slices.Sorted(maps.Keys(names))` 时 [output.go L121](file://internal/wikiexport/output.go#L121)。调用见 `was, err := read(root, name)`。调用后若 `err != nil` [output.go L126](file://internal/wikiexport/output.go#L126)，执行 `return nil, err` [output.go L127](file://internal/wikiexport/output.go#L127)。
3. `read` [output.go L61](file://internal/wikiexport/output.go#L61)。签名 `func(root, name string) ([]byte, error)`。调用见 `file, err := safeTarget(root, name)`。调用后若 `err != nil` [output.go L63](file://internal/wikiexport/output.go#L63)，执行 `return nil, err` [output.go L64](file://internal/wikiexport/output.go#L64)。
4. `safeTarget` [output.go L38](file://internal/wikiexport/output.go#L38)。签名 `func(root, rel string) (string, error)`。调用见 `target, err := security.ResolveForWrite(root, filepath.FromSlash(rel))`。调用后若 `err != nil` [output.go L40](file://internal/wikiexport/output.go#L40)，执行 `return "", errOutput` [output.go L41](file://internal/wikiexport/output.go#L41)。
5. `ResolveForWrite` [path.go L114](file://internal/security/path.go#L114)。目标定义位于本组之外。
- **变更影响** 若调整 `read`，还需检查 `previous` 在 [output.go L83](file://internal/wikiexport/output.go#L83) 的调用。

```mermaid
flowchart TD
 F0["publish · output.go L162"]
 F0 -->|调用 L170| F1["changes · output.go L117"]
 F1 -->|调用 L125| F2["read · output.go L61"]
 F2 -->|调用 L62| F3["safeTarget · output.go L38"]
 F3 -->|调用 L39| F4["ResolveForWrite · path.go L114"]
```

**图表来源** [output.go L170](file://internal/wikiexport/output.go#L170)、[output.go L125](file://internal/wikiexport/output.go#L125)、[output.go L62](file://internal/wikiexport/output.go#L62)、[output.go L39](file://internal/wikiexport/output.go#L39)

- E1 · `costScope` 在 [method.go L45](file://internal/wikiexport/method.go#L45) 调用 `qualifiedName`，目标定义见 [method.go L10](file://internal/wikiexport/method.go#L10)。
- E2 · `safeTarget` 在 [output.go L39](file://internal/wikiexport/output.go#L39) 调用 `ResolveForWrite`，目标定义见 [path.go L114](file://internal/security/path.go#L114)。
- E3 · `read` 在 [output.go L62](file://internal/wikiexport/output.go#L62) 调用 `safeTarget`，目标定义见 [output.go L38](file://internal/wikiexport/output.go#L38)。
- E4 · `previous` 在 [output.go L83](file://internal/wikiexport/output.go#L83) 调用 `read`，目标定义见 [output.go L61](file://internal/wikiexport/output.go#L61)。
- E5 · `changes` 在 [output.go L132](file://internal/wikiexport/output.go#L132) 调用 `splitManual`，目标定义见 [output.go L98](file://internal/wikiexport/output.go#L98)。
- E6 · `publish` 在 [output.go L165](file://internal/wikiexport/output.go#L165) 调用 `validRefs`，目标定义见 [refs.go L11](file://internal/wikiexport/refs.go#L11)。
- E7 · `apply` 在 [output.go L211](file://internal/wikiexport/output.go#L211) 调用 `digest`，目标定义见 [catalog.go L66](file://internal/wikiexport/catalog.go#L66)。
- E8 · `sourcePairs` 在 [overview.go L49](file://internal/wikiexport/overview.go#L49) 调用 `sample`，目标定义见 [evidence.go L76](file://internal/wikiexport/evidence.go#L76)。
- E9 · `signature` 在 [overview.go L62](file://internal/wikiexport/overview.go#L62) 调用 `internalPath`，目标定义见 [semantic.go L10](file://internal/wikiexport/semantic.go#L10)。
- E10 · `brief` 在 [overview.go L95](file://internal/wikiexport/overview.go#L95) 调用 `costScope`，目标定义见 [method.go L34](file://internal/wikiexport/method.go#L34)。
- E11 · `summarize` 在 [overview.go L119](file://internal/wikiexport/overview.go#L119) 调用 `parseArticle`，目标定义见 [article.go L36](file://internal/wikiexport/article.go#L36)。
- E12 · `overviewRefs` 在 [overview_refs.go L91](file://internal/wikiexport/overview_refs.go#L91) 调用 `effectMatches`，目标定义见 [method.go L21](file://internal/wikiexport/method.go#L21)。

### 条件与返回值

以下为源码中的局部分支。判断是否可达时还需检查外层条件和前面的返回语句。

- `effectMatches` 在 [method.go L22](file://internal/wikiexport/method.go#L22) 判断 `s.trace == nil || len(s.trace.names) < 2`。该分支执行 `return false`，见 [method.go L23](file://internal/wikiexport/method.go#L23)。
- `safeTarget` 在 [output.go L40](file://internal/wikiexport/output.go#L40) 判断 `err != nil`。该分支执行 `return "", errOutput`，见 [output.go L41](file://internal/wikiexport/output.go#L41)。
- `signature` 在 [overview.go L62](file://internal/wikiexport/overview.go#L62) 判断 `s.Test || internalPath(s.file)`。该分支执行 `return ""`，见 [overview.go L63](file://internal/wikiexport/overview.go#L63)。
- `validOverview` 在 [overview_render.go L15](file://internal/wikiexport/overview_render.go#L15) 判断 `len(doc.Sections) != 7 || len(p.Excerpts) == 0`。该分支执行 `return false`，见 [overview_render.go L16](file://internal/wikiexport/overview_render.go#L16)。
- `goImports` 在 [pages.go L18](file://internal/wikiexport/pages.go#L18) 判断 `f == nil`。该分支执行 `return nil`，见 [pages.go L19](file://internal/wikiexport/pages.go#L19)。
- `ReviewInput` 在 [peer.go L21](file://internal/wikiexport/peer.go#L21) 判断 `p.Focus < 1 || p.Focus > 7`。该分支执行 `return p.reviewCosts()`，见 [peer.go L22](file://internal/wikiexport/peer.go#L22)。
- `quickDecl` 在 [quick.go L76](file://internal/wikiexport/quick.go#L76) 判断 `fn.Recv != nil || fn.Body == nil`。该分支执行 `return false`，见 [quick.go L77](file://internal/wikiexport/quick.go#L77)。
- `effectMatches` 在 [method.go L26](file://internal/wikiexport/method.go#L26) 判断 `!words[n]`。该分支执行 `return false`，见 [method.go L27](file://internal/wikiexport/method.go#L27)。
- `safeTarget` 在 [output.go L44](file://internal/wikiexport/output.go#L44) 判断 `cur == filepath.Dir(cur)`。该分支执行 `return "", errOutput`，见 [output.go L45](file://internal/wikiexport/output.go#L45)。
- `signature` 在 [overview.go L66](file://internal/wikiexport/overview.go#L66) 判断 `!ok || len(head) > 190`。该分支执行 `return ""`，见 [overview.go L67](file://internal/wikiexport/overview.go#L67)。
- `validOverview` 在 [overview_render.go L35](file://internal/wikiexport/overview_render.go#L35) 判断 `id < 1 || id > len(p.Excerpts)`。该分支执行 `return false`，见 [overview_render.go L36](file://internal/wikiexport/overview_render.go#L36)。
- `Revise` 在 [peer.go L49](file://internal/wikiexport/peer.go#L49) 判断 `doc == nil || len(raw) > MaxArticleBytes`。该分支执行 `return "", false`，见 [peer.go L50](file://internal/wikiexport/peer.go#L50)。


**章节来源** [output.go L162](file://internal/wikiexport/output.go#L162)、[path.go L114](file://internal/security/path.go#L114)、[method.go L45](file://internal/wikiexport/method.go#L45)

## 依赖分析

实际读到 28 个不同的 Go 导入路径。以下每项列出一处导入文件，最多展示十二项。

- `bytes` — [output.go](file://internal/wikiexport/output.go)
- `context` — [overview_test.go](file://internal/wikiexport/overview_test.go)
- `encoding/json` — [output.go](file://internal/wikiexport/output.go)
- `errors` — [output.go](file://internal/wikiexport/output.go)
- `fmt` — [output.go](file://internal/wikiexport/output.go)
- `go.yaml.in/yaml/v3` — [pages.go](file://internal/wikiexport/pages.go)
- `go/ast` — [overview.go](file://internal/wikiexport/overview.go)
- `go/parser` — [overview.go](file://internal/wikiexport/overview.go)
- `go/token` — [overview.go](file://internal/wikiexport/overview.go)
- `go/types` — [quick.go](file://internal/wikiexport/quick.go)
- `io` — [peer.go](file://internal/wikiexport/peer.go)
- `io/fs` — [output.go](file://internal/wikiexport/output.go)

### 来自其他分组的调用

- I1 · `resource` 在 [wiki_mcp.go L30](file://internal/cmd/wiki_mcp.go#L30) 调用 `ReviewInput`，目标定义见 [peer.go L20](file://internal/wikiexport/peer.go#L20)。
- I2 · `buildNotes` 在 [active.go L80](file://internal/wikiexport/active.go#L80) 调用 `shorten`，目标定义见 [overview.go L80](file://internal/wikiexport/overview.go#L80)。
- I3 · `traceAllocations` 在 [allocation.go L94](file://internal/wikiexport/allocation.go#L94) 调用 `shorten`，目标定义见 [overview.go L80](file://internal/wikiexport/overview.go#L80)。
- I4 · `parseArticle` 在 [article.go L62](file://internal/wikiexport/article.go#L62) 调用 `validOverview`，目标定义见 [overview_render.go L12](file://internal/wikiexport/overview_render.go#L12)。
- I5 · `attach` 在 [article.go L92](file://internal/wikiexport/article.go#L92) 调用 `architecture`，目标定义见 [overview_render.go L108](file://internal/wikiexport/overview_render.go#L108)。
- I6 · `attach` 在 [article.go L93](file://internal/wikiexport/article.go#L93) 调用 `navigation`，目标定义见 [overview_render.go L59](file://internal/wikiexport/overview_render.go#L59)。


**章节来源** [output.go](file://internal/wikiexport/output.go)、[overview_test.go](file://internal/wikiexport/overview_test.go)、[pages.go](file://internal/wikiexport/pages.go)

## 性能考虑

在本范围发出的调用边中，`link` 被指向 11 次，定义见 [evidence.go L19](file://internal/wikiexport/evidence.go#L19)。这个数字表示静态引用规模，不代表执行频次或耗时。若要调整该实现，先复核这些调用点，再用实际输入测量延迟与分配量。

**章节来源** [evidence.go L19](file://internal/wikiexport/evidence.go#L19)

## 结论

[本节为通用指导/总结性内容]

变更前按节点 ID 分别检查调用方和被调方。图中的调用仅表示静态分析的候选关系，同名目标可能有多个。每条边需要独立的调用点，间接路径不能作为直接调用的证明。修改后重新生成并校验文档，再用测试核对关键分支的输入和输出。

**章节来源** [method.go](file://internal/wikiexport/method.go)、[output.go](file://internal/wikiexport/output.go)、[overview.go](file://internal/wikiexport/overview.go)
