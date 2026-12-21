# `internal/retrieval · 2`

<cite>
**本文引用的文件**

- [normalize.go](file://internal/retrieval/normalize.go)
- [rank.go](file://internal/retrieval/rank.go)
- [sql_sites.go](file://internal/retrieval/sql_sites.go)
- [task_weights.go](file://internal/retrieval/task_weights.go)
- [normalize_test.go](file://internal/retrieval/normalize_test.go)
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

`internal/retrieval · 2` 覆盖 7 个文件，共 958 行，其中按路径识别的测试文件有 3 个。文件类型分布为 go 7 个。图谱记录了 45 个符号定义和 86 条从本范围发出的静态调用边。

状态为待验证。下文的定义与调用均来自工作区静态快照。先按文件表找到符号，再对照箭头和调用行检查实际分支。表格最多列出十二个文件，完整路径清单见模块索引。

**章节来源** [normalize.go](file://internal/retrieval/normalize.go)、[normalize_test.go](file://internal/retrieval/normalize_test.go)、[rank.go](file://internal/retrieval/rank.go)

## 核心组件

### 文件自述（首行摘录）

- [normalize.go L1](file://internal/retrieval/normalize.go#L1) · `Package retrieval 负责检索第二阶段的文本规范化、任务权重排序、置信度判定与低相关过滤。`

| 文件 | 语言与行数 | 定义位置（按源码顺序，最多四处） |
|---|---|---|
| [normalize.go](file://internal/retrieval/normalize.go) | go · 135 | `NormalizeText` [normalize.go L16](file://internal/retrieval/normalize.go#L16)、`NormalizeQuery` [normalize.go L21](file://internal/retrieval/normalize.go#L21)、`add` [normalize.go L31](file://internal/retrieval/normalize.go#L31)、`full` [normalize.go L42](file://internal/retrieval/normalize.go#L42) |
| [normalize_test.go](file://internal/retrieval/normalize_test.go)（测试） | go · 119 | `TestNormalizeTextChinese` [normalize_test.go L10](file://internal/retrieval/normalize_test.go#L10)、`TestNormalizeTextIdentifiers` [normalize_test.go L35](file://internal/retrieval/normalize_test.go#L35)、`TestNormalizeQueryMatchesText` [normalize_test.go L60](file://internal/retrieval/normalize_test.go#L60)、`TestNormalizeTextDedupAndLimit` [normalize_test.go L70](file://internal/retrieval/normalize_test.go#L70) |
| [rank.go](file://internal/retrieval/rank.go) | go · 229 | `DefaultWeights` [rank.go L27](file://internal/retrieval/rank.go#L27)、`Rank` [rank.go L33](file://internal/retrieval/rank.go#L33)、`RankWithWeights` [rank.go L38](file://internal/retrieval/rank.go#L38)、`scoreHit` [rank.go L117](file://internal/retrieval/rank.go#L117) |
| [rank_test.go](file://internal/retrieval/rank_test.go)（测试） | go · 137 | `TestRankOrderAndFilter` [rank_test.go L10](file://internal/retrieval/rank_test.go#L10)、`TestRankTaskWeightsDiffer` [rank_test.go L44](file://internal/retrieval/rank_test.go#L44)、`TestRankFiltersLowAndMergesAndCaps` [rank_test.go L81](file://internal/retrieval/rank_test.go#L81)、`TestRankMonotonicAndUnknownKind` [rank_test.go L122](file://internal/retrieval/rank_test.go#L122) |
| [sql_sites.go](file://internal/retrieval/sql_sites.go) | go · 140 | `sqlLocation` [sql_sites.go L18](file://internal/retrieval/sql_sites.go#L18)、`sqlOffset` [sql_sites.go L49](file://internal/retrieval/sql_sites.go#L49)、`sqlMatch` [sql_sites.go L57](file://internal/retrieval/sql_sites.go#L57)、`sqlName` [sql_sites.go L108](file://internal/retrieval/sql_sites.go#L108) |
| [task_weights.go](file://internal/retrieval/task_weights.go) | go · 157 | `canonicalKind` [task_weights.go L23](file://internal/retrieval/task_weights.go#L23)、`kindLabel` [task_weights.go L34](file://internal/retrieval/task_weights.go#L34)、`isExactKind` [task_weights.go L58](file://internal/retrieval/task_weights.go#L58)、`kindFactor` [task_weights.go L92](file://internal/retrieval/task_weights.go#L92) |
| [task_weights_test.go](file://internal/retrieval/task_weights_test.go)（测试） | go · 41 | `TestDefaultWeights` [task_weights_test.go L5](file://internal/retrieval/task_weights_test.go#L5)、`TestKindAndPathFactors` [task_weights_test.go L22](file://internal/retrieval/task_weights_test.go#L22) |


**章节来源** [normalize.go L1](file://internal/retrieval/normalize.go#L1)、[normalize_test.go](file://internal/retrieval/normalize_test.go)、[rank.go](file://internal/retrieval/rank.go)

## 架构总览

```mermaid
flowchart LR
 N1["NormalizeText · normalize.go L16"]
 N2["tokenize · normalize.go L46"]
 N1 -->|L17| N2
 N3["full · normalize.go L42"]
 N2 -->|L49| N3
 N4["emitHan · normalize.go L74"]
 N5["add · normalize.go L31"]
 N4 -->|L76| N5
 N6["emitWord · normalize.go L95"]
 N7["emitCamel · normalize.go L112"]
 N6 -->|L108| N7
 N8["camelBoundary · normalize.go L126"]
 N7 -->|L116| N8
 N9["Rank · rank.go L33"]
 N10["DefaultWeights · rank.go L27"]
 N9 -->|L34| N10
 N11["RankWithWeights · rank.go L38"]
 N12["activeWeights · rank.go L173"]
 N11 -->|L45| N12
 N13["scoreHit · rank.go L117"]
 N14["positiveScore · rank.go L163"]
 N13 -->|L118| N14
```

**图表来源** [normalize.go L17](file://internal/retrieval/normalize.go#L17)、[normalize.go L49](file://internal/retrieval/normalize.go#L49)、[normalize.go L76](file://internal/retrieval/normalize.go#L76)、[normalize.go L108](file://internal/retrieval/normalize.go#L108)、[normalize.go L116](file://internal/retrieval/normalize.go#L116)、[rank.go L34](file://internal/retrieval/rank.go#L34)、[rank.go L45](file://internal/retrieval/rank.go#L45)、[rank.go L118](file://internal/retrieval/rank.go#L118)


**章节来源** [normalize.go L17](file://internal/retrieval/normalize.go#L17)、[rank.go L34](file://internal/retrieval/rank.go#L34)

## 详细分析

从本组文件可追踪到 1 个其他分组，另有 13 条来自其他分组的调用边。分组是浏览目录，跨组调用可能发生在同一个语言包内。




### 调用路径与分支

箭头表示静态调用。分支条件、循环是否有元素以及提前返回都会影响实际执行路径。

#### 从 `NormalizeText` 到 `camelBoundary`

1. `NormalizeText` [normalize.go L16](file://internal/retrieval/normalize.go#L16)。签名 `func(text string) []string`。调用见 `return tokenize(text, maxIndexTokens)`。
2. `tokenize` [normalize.go L46](file://internal/retrieval/normalize.go#L46)。签名 `func(text string, limit int) []string`。循环条件为 `i < len(runes) && !sink.full()` [normalize.go L49](file://internal/retrieval/normalize.go#L49)，位于 `switch / case isWordRune(r)` 分支 [normalize.go L58](file://internal/retrieval/normalize.go#L58)。调用见 `emitWord(sink, string(runes[i:j]))`。末尾为 `return sink.out` [normalize.go L69](file://internal/retrieval/normalize.go#L69)。
3. `emitWord` [normalize.go L95](file://internal/retrieval/normalize.go#L95)。签名 `func(sink *tokenSink, raw string)`。遍历 `kept` 时 [normalize.go L107](file://internal/retrieval/normalize.go#L107)。调用见 `emitCamel(sink, seg)`。局部判断 `len(kept) == 0` [normalize.go L103](file://internal/retrieval/normalize.go#L103)，成立时执行 `return` [normalize.go L104](file://internal/retrieval/normalize.go#L104)。
4. `emitCamel` [normalize.go L112](file://internal/retrieval/normalize.go#L112)。签名 `func(sink *tokenSink, seg string)`。循环条件为 `i < len(runes)` [normalize.go L115](file://internal/retrieval/normalize.go#L115)。调用见 `camelBoundary(runes, i)`。
5. `camelBoundary` [normalize.go L126](file://internal/retrieval/normalize.go#L126)。签名 `func(runes []rune, i int) bool`。局部判断 `!unicode.IsUpper(cur)` [normalize.go L128](file://internal/retrieval/normalize.go#L128)，成立时执行 `return false` [normalize.go L129](file://internal/retrieval/normalize.go#L129)。
- **变更影响** 若调整 `tokenize`，还需检查 `NormalizeQuery` 在 [normalize.go L22](file://internal/retrieval/normalize.go#L22) 的调用。

```mermaid
flowchart TD
 F0["NormalizeText · normalize.go L16"]
 F0 -->|调用 L17| F1["tokenize · normalize.go L46"]
 F1 -->|调用 L63| F2["emitWord · normalize.go L95"]
 F2 -->|调用 L108| F3["emitCamel · normalize.go L112"]
 F3 -->|调用 L116| F4["camelBoundary · normalize.go L126"]
```

**图表来源** [normalize.go L17](file://internal/retrieval/normalize.go#L17)、[normalize.go L63](file://internal/retrieval/normalize.go#L63)、[normalize.go L108](file://internal/retrieval/normalize.go#L108)、[normalize.go L116](file://internal/retrieval/normalize.go#L116)

- E1 · `NormalizeText` 在 [normalize.go L17](file://internal/retrieval/normalize.go#L17) 调用 `tokenize`，目标定义见 [normalize.go L46](file://internal/retrieval/normalize.go#L46)。
- E2 · `tokenize` 在 [normalize.go L49](file://internal/retrieval/normalize.go#L49) 调用 `full`，目标定义见 [normalize.go L42](file://internal/retrieval/normalize.go#L42)。
- E3 · `emitHan` 在 [normalize.go L76](file://internal/retrieval/normalize.go#L76) 调用 `add`，目标定义见 [normalize.go L31](file://internal/retrieval/normalize.go#L31)。
- E4 · `emitWord` 在 [normalize.go L108](file://internal/retrieval/normalize.go#L108) 调用 `emitCamel`，目标定义见 [normalize.go L112](file://internal/retrieval/normalize.go#L112)。
- E5 · `emitCamel` 在 [normalize.go L116](file://internal/retrieval/normalize.go#L116) 调用 `camelBoundary`，目标定义见 [normalize.go L126](file://internal/retrieval/normalize.go#L126)。
- E6 · `Rank` 在 [rank.go L34](file://internal/retrieval/rank.go#L34) 调用 `DefaultWeights`，目标定义见 [rank.go L27](file://internal/retrieval/rank.go#L27)。
- E7 · `RankWithWeights` 在 [rank.go L45](file://internal/retrieval/rank.go#L45) 调用 `activeWeights`，目标定义见 [rank.go L173](file://internal/retrieval/rank.go#L173)。
- E8 · `scoreHit` 在 [rank.go L118](file://internal/retrieval/rank.go#L118) 调用 `positiveScore`，目标定义见 [rank.go L163](file://internal/retrieval/rank.go#L163)。
- E9 · `clamp01` 在 [rank.go L187](file://internal/retrieval/rank.go#L187) 调用 `clamp`，目标定义见 [rank.go L190](file://internal/retrieval/rank.go#L190)。
- E10 · `buildWhy` 在 [rank.go L202](file://internal/retrieval/rank.go#L202) 调用 `kindLabel`，目标定义见 [task_weights.go L34](file://internal/retrieval/task_weights.go#L34)。
- E11 · `sqlLocation` 在 [sql_sites.go L38](file://internal/retrieval/sql_sites.go#L38) 调用 `sqlMatch`，目标定义见 [sql_sites.go L57](file://internal/retrieval/sql_sites.go#L57)。
- E12 · `sqlMatch` 在 [sql_sites.go L77](file://internal/retrieval/sql_sites.go#L77) 调用 `tableIndex`，目标定义见 [sql_sites.go L116](file://internal/retrieval/sql_sites.go#L116)。

### 条件与返回值

以下为源码中的局部分支。判断是否可达时还需检查外层条件和前面的返回语句。

- `add` 在 [normalize.go L32](file://internal/retrieval/normalize.go#L32) 判断 `tok == "" || len(s.out) >= s.limit`。该分支执行 `return`，见 [normalize.go L33](file://internal/retrieval/normalize.go#L33)。
- `RankWithWeights` 在 [rank.go L39](file://internal/retrieval/rank.go#L39) 判断 `len(hits) == 0 || maxItems <= 0`。该分支执行 `return nil`，见 [rank.go L40](file://internal/retrieval/rank.go#L40)。
- `sqlLocation` 在 [sql_sites.go L20](file://internal/retrieval/sql_sites.go#L20) 判断 `err != nil || !sqlBeginning.MatchString(text)`。该分支执行 `return 0, false`，见 [sql_sites.go L21](file://internal/retrieval/sql_sites.go#L21)。
- `kindFactor` 在 [task_weights.go L94](file://internal/retrieval/task_weights.go#L94) 判断 `!ok`。该分支执行 `return 1`，见 [task_weights.go L95](file://internal/retrieval/task_weights.go#L95)。
- `emitHan` 在 [normalize.go L80](file://internal/retrieval/normalize.go#L80) 判断 `sink.full()`。该分支执行 `return`，见 [normalize.go L81](file://internal/retrieval/normalize.go#L81)。
- `positiveScore` 在 [rank.go L164](file://internal/retrieval/rank.go#L164) 判断 `math.IsNaN(s) || math.IsInf(s, 0)`。该分支执行 `return 0, false`，见 [rank.go L165](file://internal/retrieval/rank.go#L165)。
- `sqlLocation` 在 [sql_sites.go L25](file://internal/retrieval/sql_sites.go#L25) 判断 `len(spans) > maxTokens`。该分支执行 `return 0, false`，见 [sql_sites.go L26](file://internal/retrieval/sql_sites.go#L26)。
- `pathFactor` 在 [task_weights.go L106](file://internal/retrieval/task_weights.go#L106) 判断 `p == ""`。该分支执行 `return 1`，见 [task_weights.go L107](file://internal/retrieval/task_weights.go#L107)。
- `isWordRune` 在 [normalize.go L88](file://internal/retrieval/normalize.go#L88) 判断 `unicode.Is(unicode.Han, r)`。该分支执行 `return false`，见 [normalize.go L89](file://internal/retrieval/normalize.go#L89)。
- `activeWeights` 在 [rank.go L180](file://internal/retrieval/rank.go#L180) 判断 `w.Exact+w.Title+w.Body+w.Authority <= 0`。该分支执行 `return DefaultWeights()`，见 [rank.go L181](file://internal/retrieval/rank.go#L181)。
- `sqlOffset` 在 [sql_sites.go L50](file://internal/retrieval/sql_sites.go#L50) 判断 `literal[0] != '｀'`。该分支执行 `return 0`，见 [sql_sites.go L51](file://internal/retrieval/sql_sites.go#L51)。
- `pathFactor` 在 [task_weights.go L111](file://internal/retrieval/task_weights.go#L111) 判断 `isConfigPath(p)`。该分支执行 `return 1.20`，见 [task_weights.go L112](file://internal/retrieval/task_weights.go#L112)。


**章节来源** [normalize.go L16](file://internal/retrieval/normalize.go#L16)、[rank.go L34](file://internal/retrieval/rank.go#L34)、[task_weights.go L34](file://internal/retrieval/task_weights.go#L34)

## 依赖分析

实际读到 11 个不同的 Go 导入路径。以下每项列出一处导入文件，最多展示十二项。

- `fmt` — [rank.go](file://internal/retrieval/rank.go)
- `math` — [rank.go](file://internal/retrieval/rank.go)
- `path` — [task_weights.go](file://internal/retrieval/task_weights.go)
- `reflect` — [normalize_test.go](file://internal/retrieval/normalize_test.go)
- `regexp` — [sql_sites.go](file://internal/retrieval/sql_sites.go)
- `repo-wiki/internal/model` — [rank.go](file://internal/retrieval/rank.go)
- `sort` — [rank.go](file://internal/retrieval/rank.go)
- `strconv` — [normalize_test.go](file://internal/retrieval/normalize_test.go)
- `strings` — [normalize.go](file://internal/retrieval/normalize.go)
- `testing` — [normalize_test.go](file://internal/retrieval/normalize_test.go)
- `unicode` — [normalize.go](file://internal/retrieval/normalize.go)

### 来自其他分组的调用

- I1 · `preferProduction` 在 [candidates.go L225](file://internal/context/candidates.go#L225) 调用 `IsTestPath`，目标定义见 [task_weights.go L148](file://internal/retrieval/task_weights.go#L148)。
- I2 · `Build` 在 [engine.go L78](file://internal/context/engine.go#L78) 调用 `NormalizeQuery`，目标定义见 [normalize.go L21](file://internal/retrieval/normalize.go#L21)。
- I3 · `Build` 在 [engine.go L88](file://internal/context/engine.go#L88) 调用 `Rank`，目标定义见 [rank.go L33](file://internal/retrieval/rank.go#L33)。
- I4 · `extractKeywords` 在 [identify.go L49](file://internal/context/identify.go#L49) 调用 `NormalizeQuery`，目标定义见 [normalize.go L21](file://internal/retrieval/normalize.go#L21)。
- I5 · `questionTerms` 在 [questions.go L60](file://internal/context/questions.go#L60) 调用 `NormalizeQuery`，目标定义见 [normalize.go L21](file://internal/retrieval/normalize.go#L21)。
- I6 · `relaxedTerms` 在 [relaxed_query.go L86](file://internal/context/relaxed_query.go#L86) 调用 `NormalizeQuery`，目标定义见 [normalize.go L21](file://internal/retrieval/normalize.go#L21)。


**章节来源** [rank.go](file://internal/retrieval/rank.go)、[task_weights.go](file://internal/retrieval/task_weights.go)、[normalize_test.go](file://internal/retrieval/normalize_test.go)

## 性能考虑

在本范围发出的调用边中，`Rank` 被指向 12 次，定义见 [rank.go L33](file://internal/retrieval/rank.go#L33)。这个数字表示静态引用规模，不代表执行频次或耗时。若要调整该实现，先复核这些调用点，再用实际输入测量延迟与分配量。

**章节来源** [rank.go L33](file://internal/retrieval/rank.go#L33)

## 结论

[本节为通用指导/总结性内容]

变更前按节点 ID 分别检查调用方和被调方。图中的调用仅表示静态分析的候选关系，同名目标可能有多个。每条边需要独立的调用点，间接路径不能作为直接调用的证明。修改后重新生成并校验文档，再用测试核对关键分支的输入和输出。

**章节来源** [normalize.go](file://internal/retrieval/normalize.go)、[normalize_test.go](file://internal/retrieval/normalize_test.go)、[rank.go](file://internal/retrieval/rank.go)
