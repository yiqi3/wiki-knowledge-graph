# `internal/context · 2`

<cite>
**本文引用的文件**

- [history.go](file://internal/context/history.go)
- [identify.go](file://internal/context/identify.go)
- [items.go](file://internal/context/items.go)
- [names.go](file://internal/context/names.go)
- [platform.go](file://internal/context/platform.go)
- [questions.go](file://internal/context/questions.go)
- [relations.go](file://internal/context/relations.go)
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

`internal/context · 2` 覆盖 10 个文件，共 811 行，其中按路径识别的测试文件有 3 个。文件类型分布为 go 10 个。图谱记录了 33 个符号定义和 52 条从本范围发出的静态调用边。

状态为待验证。下文的定义与调用均来自工作区静态快照。先按文件表找到符号，再对照箭头和调用行检查实际分支。表格最多列出十二个文件，完整路径清单见模块索引。

**章节来源** [focus_test.go](file://internal/context/focus_test.go)、[history.go](file://internal/context/history.go)、[identify.go](file://internal/context/identify.go)

## 核心组件

### 文件自述（首行摘录）

- [identify.go L1](file://internal/context/identify.go#L1) · `identify 负责任务类型自动识别与关键词提炼。`
- [items.go L1](file://internal/context/items.go#L1) · `items 把排序结果按预算与上限装入七段结构，并记录被淘汰的缺口。`
- [relations.go L1](file://internal/context/relations.go#L1) · `relations 把图谱中的静态关系装入上下文的关系段；只给带证据的关系。`

| 文件 | 语言与行数 | 定义位置（按源码顺序，最多四处） |
|---|---|---|
| [focus_test.go](file://internal/context/focus_test.go)（测试） | go · 38 | `TestFocusKeepsExplicitUsages` [focus_test.go L8](file://internal/context/focus_test.go#L8)、`GetDoc` [focus_test.go L27](file://internal/context/focus_test.go#L27)、`TestSameLineEvidence` [focus_test.go L28](file://internal/context/focus_test.go#L28) |
| [history.go](file://internal/context/history.go) | go · 55 | `stale` [history.go L12](file://internal/context/history.go#L12)、`addHistory` [history.go L16](file://internal/context/history.go#L16) |
| [identify.go](file://internal/context/identify.go) | go · 69 | `identifyTask` [identify.go L14](file://internal/context/identify.go#L14)、`extractKeywords` [identify.go L48](file://internal/context/identify.go#L48) |
| [items.go](file://internal/context/items.go) | go · 91 | `addRanked` [items.go L20](file://internal/context/items.go#L20)、`addFile` [items.go L73](file://internal/context/items.go#L73)、`omit` [items.go L84](file://internal/context/items.go#L84)、`isCodeKind` [items.go L89](file://internal/context/items.go#L89) |
| [names.go](file://internal/context/names.go) | go · 221 | `wantsTests` [names.go L21](file://internal/context/names.go#L21)、`declarationIDs` [names.go L26](file://internal/context/names.go#L26)、`wantsUses` [names.go L51](file://internal/context/names.go#L51)、`namedSources` [names.go L60](file://internal/context/names.go#L60) |
| [platform.go](file://internal/context/platform.go) | go · 61 | `preferPlatform` [platform.go L14](file://internal/context/platform.go#L14)、`sourcePlatform` [platform.go L44](file://internal/context/platform.go#L44) |
| [qualified_test.go](file://internal/context/qualified_test.go)（测试） | go · 94 | `TestQualifiedGoDeclarations` [qualified_test.go L14](file://internal/context/qualified_test.go#L14)、`qualifiedEngine` [qualified_test.go L49](file://internal/context/qualified_test.go#L49)、`TestDeclarationIDsDoNotCaptureFilesOrReferences` [qualified_test.go L88](file://internal/context/qualified_test.go#L88) |
| [questions.go](file://internal/context/questions.go) | go · 77 | `questionHits` [questions.go L13](file://internal/context/questions.go#L13)、`questionTerms` [questions.go L57](file://internal/context/questions.go#L57) |
| [relations.go](file://internal/context/relations.go) | go · 53 | `fillRelations` [relations.go L14](file://internal/context/relations.go#L14) |
| [relations_test.go](file://internal/context/relations_test.go)（测试） | go · 52 | `GraphNeighbors` [relations_test.go L13](file://internal/context/relations_test.go#L13)、`TestBuildIncludesGraphRelations` [relations_test.go L21](file://internal/context/relations_test.go#L21)、`TestBuildRelationsEmptyWithoutGraph` [relations_test.go L39](file://internal/context/relations_test.go#L39) |


**章节来源** [identify.go L1](file://internal/context/identify.go#L1)、[items.go L1](file://internal/context/items.go#L1)、[relations.go L1](file://internal/context/relations.go#L1)

## 架构总览

```mermaid
flowchart LR
 N1["addHistory · history.go L16"]
 N2["isCodeKind · items.go L89"]
 N1 -->|L24| N2
 N3["extractKeywords · identify.go L48"]
 N4["NormalizeQuery · normalize.go L21"]
 N3 -->|L49| N4
 N5["addRanked · items.go L20"]
 N6["omit · items.go L84"]
 N5 -->|L30| N6
 N7["declarationIDs · names.go L26"]
 N8["wantsUses · names.go L51"]
 N7 -->|L38| N8
 N9["specificLocation · names.go L164"]
 N8 -->|L52| N9
 N10["namedSources · names.go L60"]
 N11["queryNames · names.go L168"]
 N10 -->|L65| N11
 N12["qualifiesLongName · names.go L209"]
 N11 -->|L186| N12
 N13["preferPlatform · platform.go L14"]
 N14["sourcePlatform · platform.go L44"]
 N13 -->|L33| N14
```

**图表来源** [history.go L24](file://internal/context/history.go#L24)、[identify.go L49](file://internal/context/identify.go#L49)、[items.go L30](file://internal/context/items.go#L30)、[names.go L38](file://internal/context/names.go#L38)、[names.go L52](file://internal/context/names.go#L52)、[names.go L65](file://internal/context/names.go#L65)、[names.go L186](file://internal/context/names.go#L186)、[platform.go L33](file://internal/context/platform.go#L33)


**章节来源** [history.go L24](file://internal/context/history.go#L24)、[identify.go L49](file://internal/context/identify.go#L49)、[items.go L30](file://internal/context/items.go#L30)

## 详细分析

从本组文件可追踪到 6 个其他分组，另有 27 条来自其他分组的调用边。分组是浏览目录，跨组调用可能发生在同一个语言包内。




### 调用路径与分支

箭头表示静态调用。分支条件、循环是否有元素以及提前返回都会影响实际执行路径。

#### 从 `questionHits` 到 `NormalizeQuery`

1. `questionHits` [questions.go L13](file://internal/context/questions.go#L13)。接收者 `*Engine`。签名 `func(ctx context.Context, query string, ids []string, limit int) ([]model.DocHit, error)`。调用见 `terms := questionTerms(query)`。局部判断 `len(terms) == 0` [questions.go L15](file://internal/context/questions.go#L15)，成立时执行 `return nil, nil` [questions.go L16](file://internal/context/questions.go#L16)。
2. `questionTerms` [questions.go L57](file://internal/context/questions.go#L57)。签名 `func(query string) []string`。调用见 `words := retrieval.NormalizeQuery(text)`。末尾为 `return out` [questions.go L76](file://internal/context/questions.go#L76)。
3. `NormalizeQuery` [normalize.go L21](file://internal/retrieval/normalize.go#L21)。目标定义位于本组之外。
- **变更影响** 若调整 `NormalizeQuery`，还需检查 `extractKeywords` 在 [identify.go L49](file://internal/context/identify.go#L49) 的调用。

```mermaid
flowchart TD
 F0["questionHits · questions.go L13"]
 F0 -->|调用 L14| F1["questionTerms · questions.go L57"]
 F1 -->|调用 L60| F2["NormalizeQuery · normalize.go L21"]
```

**图表来源** [questions.go L14](file://internal/context/questions.go#L14)、[questions.go L60](file://internal/context/questions.go#L60)

- E1 · `addHistory` 在 [history.go L24](file://internal/context/history.go#L24) 调用 `isCodeKind`，目标定义见 [items.go L89](file://internal/context/items.go#L89)。
- E2 · `extractKeywords` 在 [identify.go L49](file://internal/context/identify.go#L49) 调用 `NormalizeQuery`，目标定义见 [normalize.go L21](file://internal/retrieval/normalize.go#L21)。
- E3 · `addRanked` 在 [items.go L30](file://internal/context/items.go#L30) 调用 `omit`，目标定义见 [items.go L84](file://internal/context/items.go#L84)。
- E4 · `declarationIDs` 在 [names.go L38](file://internal/context/names.go#L38) 调用 `wantsUses`，目标定义见 [names.go L51](file://internal/context/names.go#L51)。
- E5 · `wantsUses` 在 [names.go L52](file://internal/context/names.go#L52) 调用 `specificLocation`，目标定义见 [names.go L164](file://internal/context/names.go#L164)。
- E6 · `namedSources` 在 [names.go L65](file://internal/context/names.go#L65) 调用 `queryNames`，目标定义见 [names.go L168](file://internal/context/names.go#L168)。
- E7 · `queryNames` 在 [names.go L186](file://internal/context/names.go#L186) 调用 `qualifiesLongName`，目标定义见 [names.go L209](file://internal/context/names.go#L209)。
- E8 · `preferPlatform` 在 [platform.go L33](file://internal/context/platform.go#L33) 调用 `sourcePlatform`，目标定义见 [platform.go L44](file://internal/context/platform.go#L44)。
- E9 · `questionHits` 在 [questions.go L14](file://internal/context/questions.go#L14) 调用 `questionTerms`，目标定义见 [questions.go L57](file://internal/context/questions.go#L57)。
- E10 · `TestFocusKeepsExplicitUsages` 在 [focus_test.go L10](file://internal/context/focus_test.go#L10) 调用 `New`，目标定义见 [engine.go L21](file://internal/context/engine.go#L21)。
- E11 · `TestFocusKeepsExplicitUsages` 在 [focus_test.go L10](file://internal/context/focus_test.go#L10) 调用 `DefaultOptions`，目标定义见 [types.go L24](file://internal/context/types.go#L24)。
- E12 · `TestFocusKeepsExplicitUsages` 在 [focus_test.go L12](file://internal/context/focus_test.go#L12) 调用 `focus`，目标定义见 [focus.go L16](file://internal/context/focus.go#L16)。

### 条件与返回值

以下为源码中的局部分支。判断是否可达时还需检查外层条件和前面的返回语句。

- `addHistory` 在 [history.go L18](file://internal/context/history.go#L18) 判断 `!ok || !s.resp.History.Enabled || len(s.resp.Knowledge) == 0`。该分支执行 `return nil`，见 [history.go L19](file://internal/context/history.go#L19)。
- `addRanked` 在 [items.go L55](file://internal/context/items.go#L55) 判断 `err != nil`。该分支执行 `return err`，见 [items.go L56](file://internal/context/items.go#L56)。
- `declarationIDs` 在 [names.go L38](file://internal/context/names.go#L38) 判断 `!explicit && !locateName.MatchString(intent) && !englishSelectorLocation.MatchString(query) || wantsUses(intent)`。该分支执行 `return nil`，见 [names.go L39](file://internal/context/names.go#L39)。
- `preferPlatform` 在 [platform.go L15](file://internal/context/platform.go#L15) 判断 `len(hits) < 2`。该分支执行 `return hits`，见 [platform.go L16](file://internal/context/platform.go#L16)。
- `questionHits` 在 [questions.go L15](file://internal/context/questions.go#L15) 判断 `len(terms) == 0`。该分支执行 `return nil, nil`，见 [questions.go L16](file://internal/context/questions.go#L16)。
- `fillRelations` 在 [relations.go L15](file://internal/context/relations.go#L15) 判断 `!resp.Relations.Enabled`。该分支执行 `return`，见 [relations.go L16](file://internal/context/relations.go#L16)。
- `addHistory` 在 [history.go L32](file://internal/context/history.go#L32) 判断 `err != nil`。该分支执行 `return err`，见 [history.go L33](file://internal/context/history.go#L33)。
- `namedSources` 在 [names.go L62](file://internal/context/names.go#L62) 判断 `!ok || len(ids) == 0`。该分支执行 `return nil, nil`，见 [names.go L63](file://internal/context/names.go#L63)。
- `preferPlatform` 在 [platform.go L19](file://internal/context/platform.go#L19) 判断 `len(platforms) == 0`。该分支执行 `return hits`，见 [platform.go L20](file://internal/context/platform.go#L20)。
- `questionHits` 在 [questions.go L29](file://internal/context/questions.go#L29) 判断 `err != nil`。该分支执行 `return nil, err`，见 [questions.go L30](file://internal/context/questions.go#L30)。
- `namedSources` 在 [names.go L66](file://internal/context/names.go#L66) 判断 `len(names) == 0`。该分支执行 `return nil, nil`，见 [names.go L67](file://internal/context/names.go#L67)。
- `preferPlatform` 在 [platform.go L24](file://internal/context/platform.go#L24) 判断 `p != want`。该分支执行 `return hits`，见 [platform.go L25](file://internal/context/platform.go#L25)。


**章节来源** [questions.go L13](file://internal/context/questions.go#L13)、[normalize.go L21](file://internal/retrieval/normalize.go#L21)、[identify.go L49](file://internal/context/identify.go#L49)

## 依赖分析

实际读到 13 个不同的 Go 导入路径。以下每项列出一处导入文件，最多展示十二项。

- `context` — [qualified_test.go](file://internal/context/qualified_test.go)
- `os` — [qualified_test.go](file://internal/context/qualified_test.go)
- `path` — [platform.go](file://internal/context/platform.go)
- `path/filepath` — [qualified_test.go](file://internal/context/qualified_test.go)
- `regexp` — [names.go](file://internal/context/names.go)
- `repo-wiki/internal/model` — [focus_test.go](file://internal/context/focus_test.go)
- `repo-wiki/internal/retrieval` — [identify.go](file://internal/context/identify.go)
- `repo-wiki/internal/storage` — [qualified_test.go](file://internal/context/qualified_test.go)
- `slices` — [names.go](file://internal/context/names.go)
- `strings` — [history.go](file://internal/context/history.go)
- `testing` — [focus_test.go](file://internal/context/focus_test.go)
- `unicode` — [questions.go](file://internal/context/questions.go)

### 来自其他分组的调用

- I1 · `candidates` 在 [candidates.go L81](file://internal/context/candidates.go#L81) 调用 `declarationIDs`，目标定义见 [names.go L26](file://internal/context/names.go#L26)。
- I2 · `candidates` 在 [candidates.go L82](file://internal/context/candidates.go#L82) 调用 `namedSources`，目标定义见 [names.go L60](file://internal/context/names.go#L60)。
- I3 · `candidates` 在 [candidates.go L84](file://internal/context/candidates.go#L84) 调用 `wantsUses`，目标定义见 [names.go L51](file://internal/context/names.go#L51)。
- I4 · `candidates` 在 [candidates.go L85](file://internal/context/candidates.go#L85) 调用 `namedSources`，目标定义见 [names.go L60](file://internal/context/names.go#L60)。
- I5 · `candidates` 在 [candidates.go L94](file://internal/context/candidates.go#L94) 调用 `looksLikeGoSymbol`，目标定义见 [names.go L160](file://internal/context/names.go#L160)。
- I6 · `candidates` 在 [candidates.go L95](file://internal/context/candidates.go#L95) 调用 `namedSources`，目标定义见 [names.go L60](file://internal/context/names.go#L60)。


**章节来源** [qualified_test.go](file://internal/context/qualified_test.go)、[platform.go](file://internal/context/platform.go)、[names.go](file://internal/context/names.go)

## 性能考虑

在本范围发出的调用边中，`New` 被指向 5 次，定义见 [engine.go L21](file://internal/context/engine.go#L21)。这个数字表示静态引用规模，不代表执行频次或耗时。若要调整该实现，先复核这些调用点，再用实际输入测量延迟与分配量。

**章节来源** [engine.go L21](file://internal/context/engine.go#L21)

## 结论

[本节为通用指导/总结性内容]

变更前按节点 ID 分别检查调用方和被调方。图中的调用仅表示静态分析的候选关系，同名目标可能有多个。每条边需要独立的调用点，间接路径不能作为直接调用的证明。修改后重新生成并校验文档，再用测试核对关键分支的输入和输出。

**章节来源** [focus_test.go](file://internal/context/focus_test.go)、[history.go](file://internal/context/history.go)、[identify.go](file://internal/context/identify.go)
