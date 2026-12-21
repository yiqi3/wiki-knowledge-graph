# `internal/cmd · 3`

<cite>
**本文引用的文件**

- [wiki_cooldown.go](file://internal/cmd/wiki_cooldown.go)
- [wiki_mcp.go](file://internal/cmd/wiki_mcp.go)
- [wiki_peer.go](file://internal/cmd/wiki_peer.go)
- [wiki_window.go](file://internal/cmd/wiki_window.go)
- [wiki_cooldown_test.go](file://internal/cmd/wiki_cooldown_test.go)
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

`internal/cmd · 3` 覆盖 10 个文件，共 665 行，其中按路径识别的测试文件有 6 个。文件类型分布为 go 10 个。图谱记录了 23 个符号定义和 42 条从本范围发出的静态调用边。

状态为待验证。下文的定义与调用均来自工作区静态快照。先按文件表找到符号，再对照箭头和调用行检查实际分支。表格最多列出十二个文件，完整路径清单见模块索引。

**章节来源** [wiki_cooldown.go](file://internal/cmd/wiki_cooldown.go)、[wiki_cooldown_test.go](file://internal/cmd/wiki_cooldown_test.go)、[wiki_mcp.go](file://internal/cmd/wiki_mcp.go)

## 核心组件

| 文件 | 语言与行数 | 定义位置（按源码顺序，最多四处） |
|---|---|---|
| [wiki_cooldown.go](file://internal/cmd/wiki_cooldown.go) | go · 164 | `retryDelay` [wiki_cooldown.go L18](file://internal/cmd/wiki_cooldown.go#L18)、`throttle` [wiki_cooldown.go L32](file://internal/cmd/wiki_cooldown.go#L32)、`enter` [wiki_cooldown.go L68](file://internal/cmd/wiki_cooldown.go#L68)、`finishProbe` [wiki_cooldown.go L132](file://internal/cmd/wiki_cooldown.go#L132) |
| [wiki_cooldown_test.go](file://internal/cmd/wiki_cooldown_test.go)（测试） | go · 134 | `TestRetry429SameModel` [wiki_cooldown_test.go L14](file://internal/cmd/wiki_cooldown_test.go#L14)、`TestSharedPauseAndCancellation` [wiki_cooldown_test.go L55](file://internal/cmd/wiki_cooldown_test.go#L55)、`TestRetryAfterFormats` [wiki_cooldown_test.go L88](file://internal/cmd/wiki_cooldown_test.go#L88)、`TestRateLimitStopsAtDeadline` [wiki_cooldown_test.go L103](file://internal/cmd/wiki_cooldown_test.go#L103) |
| [wiki_mcp.go](file://internal/cmd/wiki_mcp.go) | go · 78 | `resource` [wiki_mcp.go L21](file://internal/cmd/wiki_mcp.go#L21)、`readEvidence` [wiki_mcp.go L48](file://internal/cmd/wiki_mcp.go#L48) |
| [wiki_mcp_test.go](file://internal/cmd/wiki_mcp_test.go)（测试） | go · 44 | `TestMCPEvidenceIsolation` [wiki_mcp_test.go L12](file://internal/cmd/wiki_mcp_test.go#L12)、`TestMCPEvidenceRejectsMissingOrCanceled` [wiki_mcp_test.go L32](file://internal/cmd/wiki_mcp_test.go#L32) |
| [wiki_mode_test.go](file://internal/cmd/wiki_mode_test.go)（测试） | go · 22 | `TestWikiKeepsCallMode` [wiki_mode_test.go L11](file://internal/cmd/wiki_mode_test.go#L11) |
| [wiki_peer.go](file://internal/cmd/wiki_peer.go) | go · 16 | `peer` [wiki_peer.go L11](file://internal/cmd/wiki_peer.go#L11) |
| [wiki_peer_test.go](file://internal/cmd/wiki_peer_test.go)（测试） | go · 46 | `TestPeerPrefersAlternateWithSharedRateGate` [wiki_peer_test.go L12](file://internal/cmd/wiki_peer_test.go#L12)、`TestPeerRequiresChangesForFlaggedSectionsOnly` [wiki_peer_test.go L34](file://internal/cmd/wiki_peer_test.go#L34) |
| [wiki_test.go](file://internal/cmd/wiki_test.go)（测试） | go · 75 | `TestDraftFallback` [wiki_test.go L17](file://internal/cmd/wiki_test.go#L17)、`TestBookRejectsInventedReferencesBeforeFallback` [wiki_test.go L50](file://internal/cmd/wiki_test.go#L50) |
| [wiki_window.go](file://internal/cmd/wiki_window.go) | go · 43 | `reduceParallel` [wiki_window.go L9](file://internal/cmd/wiki_window.go#L9)、`releaseSlot` [wiki_window.go L22](file://internal/cmd/wiki_window.go#L22) |
| [wiki_window_test.go](file://internal/cmd/wiki_window_test.go)（测试） | go · 43 | `TestWindowWaitAndRecover` [wiki_window_test.go L9](file://internal/cmd/wiki_window_test.go#L9) |


**章节来源** [wiki_cooldown.go](file://internal/cmd/wiki_cooldown.go)、[wiki_cooldown_test.go](file://internal/cmd/wiki_cooldown_test.go)、[wiki_mcp.go](file://internal/cmd/wiki_mcp.go)

## 架构总览

```mermaid
flowchart LR
 N1["throttle · wiki_cooldown.go L32"]
 N2["reduceParallel · wiki_window.go L9"]
 N1 -->|L42| N2
 N3["attempt · wiki_cooldown.go L144"]
 N4["enter · wiki_cooldown.go L68"]
 N3 -->|L148| N4
 N5["resource · wiki_mcp.go L21"]
 N6["ReviewInput · peer.go L20"]
 N5 -->|L30| N6
 N7["peer · wiki_peer.go L11"]
 N8["dispatch · wiki_ai.go L92"]
 N7 -->|L12| N8
 N9["retryDelay · wiki_cooldown.go L18"]
 N1 -->|L57| N9
 N10["payload · wiki_budget.go L25"]
 N3 -->|L153| N10
 N11["requestDraft · wiki_ai.go L179"]
 N3 -->|L155| N11
 N12["record · wiki_ai.go L48"]
 N3 -->|L159| N12
```

**图表来源** [wiki_cooldown.go L42](file://internal/cmd/wiki_cooldown.go#L42)、[wiki_cooldown.go L148](file://internal/cmd/wiki_cooldown.go#L148)、[wiki_mcp.go L30](file://internal/cmd/wiki_mcp.go#L30)、[wiki_peer.go L12](file://internal/cmd/wiki_peer.go#L12)、[wiki_cooldown.go L57](file://internal/cmd/wiki_cooldown.go#L57)、[wiki_cooldown.go L153](file://internal/cmd/wiki_cooldown.go#L153)、[wiki_cooldown.go L155](file://internal/cmd/wiki_cooldown.go#L155)、[wiki_cooldown.go L159](file://internal/cmd/wiki_cooldown.go#L159)


**章节来源** [wiki_cooldown.go L42](file://internal/cmd/wiki_cooldown.go#L42)、[wiki_mcp.go L30](file://internal/cmd/wiki_mcp.go#L30)、[wiki_peer.go L12](file://internal/cmd/wiki_peer.go#L12)

## 详细分析

从本组文件可追踪到 2 个其他分组，另有 6 条来自其他分组的调用边。分组是浏览目录，跨组调用可能发生在同一个语言包内。




### 调用路径与分支

箭头表示静态调用。分支条件、循环是否有元素以及提前返回都会影响实际执行路径。

#### 从 `resource` 到 `ReviewInput`

1. `resource` [wiki_mcp.go L21](file://internal/cmd/wiki_mcp.go#L21)。接收者 `evidenceScope`。签名 `func(ctx context.Context, req *mcp.ReadResourceRequest) (*mcp.ReadResourceResult, error)`。位于 `switch / case s.peer && len(s.prompt.Candidate) > 0` 分支 [wiki_mcp.go L29](file://internal/cmd/wiki_mcp.go#L29)。调用见 `input := s.prompt.ReviewInput()`。局部判断 `ctx.Err() != nil || req.Params.URI != evidenceURI` [wiki_mcp.go L22](file://internal/cmd/wiki_mcp.go#L22)，成立时返回 [wiki_mcp.go L23](file://internal/cmd/wiki_mcp.go#L23)。
2. `ReviewInput` [peer.go L20](file://internal/wikiexport/peer.go#L20)。目标定义位于本组之外。

```mermaid
flowchart TD
 F0["resource · wiki_mcp.go L21"]
 F0 -->|调用 L30| F1["ReviewInput · peer.go L20"]
```

**图表来源** [wiki_mcp.go L30](file://internal/cmd/wiki_mcp.go#L30)

- E1 · `throttle` 在 [wiki_cooldown.go L42](file://internal/cmd/wiki_cooldown.go#L42) 调用 `reduceParallel`，目标定义见 [wiki_window.go L9](file://internal/cmd/wiki_window.go#L9)。
- E2 · `attempt` 在 [wiki_cooldown.go L148](file://internal/cmd/wiki_cooldown.go#L148) 调用 `enter`，目标定义见 [wiki_cooldown.go L68](file://internal/cmd/wiki_cooldown.go#L68)。
- E3 · `resource` 在 [wiki_mcp.go L30](file://internal/cmd/wiki_mcp.go#L30) 调用 `ReviewInput`，目标定义见 [peer.go L20](file://internal/wikiexport/peer.go#L20)。
- E4 · `peer` 在 [wiki_peer.go L12](file://internal/cmd/wiki_peer.go#L12) 调用 `dispatch`，目标定义见 [wiki_ai.go L92](file://internal/cmd/wiki_ai.go#L92)。
- E5 · `throttle` 在 [wiki_cooldown.go L57](file://internal/cmd/wiki_cooldown.go#L57) 调用 `retryDelay`，目标定义见 [wiki_cooldown.go L18](file://internal/cmd/wiki_cooldown.go#L18)。
- E6 · `attempt` 在 [wiki_cooldown.go L153](file://internal/cmd/wiki_cooldown.go#L153) 调用 `payload`，目标定义见 [wiki_budget.go L25](file://internal/cmd/wiki_budget.go#L25)。
- E7 · `attempt` 在 [wiki_cooldown.go L155](file://internal/cmd/wiki_cooldown.go#L155) 调用 `requestDraft`，目标定义见 [wiki_ai.go L179](file://internal/cmd/wiki_ai.go#L179)。
- E8 · `attempt` 在 [wiki_cooldown.go L159](file://internal/cmd/wiki_cooldown.go#L159) 调用 `record`，目标定义见 [wiki_ai.go L48](file://internal/cmd/wiki_ai.go#L48)。
- E9 · `TestRetry429SameModel` 在 [wiki_cooldown_test.go L39](file://internal/cmd/wiki_cooldown_test.go#L39) 调用 `chat`，目标定义见 [wiki_ai.go L106](file://internal/cmd/wiki_ai.go#L106)。
- E10 · `TestSharedPauseAndCancellation` 在 [wiki_cooldown_test.go L57](file://internal/cmd/wiki_cooldown_test.go#L57) 调用 `throttle`，目标定义见 [wiki_cooldown.go L32](file://internal/cmd/wiki_cooldown.go#L32)。
- E11 · `TestSharedPauseAndCancellation` 在 [wiki_cooldown_test.go L59](file://internal/cmd/wiki_cooldown_test.go#L59) 调用 `throttle`，目标定义见 [wiki_cooldown.go L32](file://internal/cmd/wiki_cooldown.go#L32)。
- E12 · `TestSharedPauseAndCancellation` 在 [wiki_cooldown_test.go L65](file://internal/cmd/wiki_cooldown_test.go#L65) 调用 `enter`，目标定义见 [wiki_cooldown.go L68](file://internal/cmd/wiki_cooldown.go#L68)。

### 条件与返回值

以下为源码中的局部分支。判断是否可达时还需检查外层条件和前面的返回语句。

- `retryDelay` 在 [wiki_cooldown.go L21](file://internal/cmd/wiki_cooldown.go#L21) 判断 `sec > 0`。该分支执行 `return time.Duration(min(sec, uint64((1<<63-1)/time.Second))) * time.Second`，见 [wiki_cooldown.go L22](file://internal/cmd/wiki_cooldown.go#L22)。
- `readEvidence` 在 [wiki_mcp.go L49](file://internal/cmd/wiki_mcp.go#L49) 判断 `ctx.Err() != nil`。该分支执行 `return nil, false`，见 [wiki_mcp.go L50](file://internal/cmd/wiki_mcp.go#L50)。
- `releaseSlot` 在 [wiki_window.go L28](file://internal/cmd/wiki_window.go#L28) 判断 `w.limit == 0`。该分支执行 `return`，见 [wiki_window.go L29](file://internal/cmd/wiki_window.go#L29)。
- `throttle` 在 [wiki_cooldown.go L38](file://internal/cmd/wiki_cooldown.go#L38) 判断 `d.stats.RateStopped || d.denied`。该分支执行 `return`，见 [wiki_cooldown.go L39](file://internal/cmd/wiki_cooldown.go#L39)。
- `readEvidence` 在 [wiki_mcp.go L57](file://internal/cmd/wiki_mcp.go#L57) 判断 `err != nil`。该分支执行 `return nil, false`，见 [wiki_mcp.go L58](file://internal/cmd/wiki_mcp.go#L58)。
- `finishProbe` 在 [wiki_cooldown.go L133](file://internal/cmd/wiki_cooldown.go#L133) 判断 `!probe`。该分支执行 `return`，见 [wiki_cooldown.go L134](file://internal/cmd/wiki_cooldown.go#L134)。
- `readEvidence` 在 [wiki_mcp.go L62](file://internal/cmd/wiki_mcp.go#L62) 判断 `err != nil`。该分支执行 `return nil, false`，见 [wiki_mcp.go L63](file://internal/cmd/wiki_mcp.go#L63)。
- `readEvidence` 在 [wiki_mcp.go L67](file://internal/cmd/wiki_mcp.go#L67) 判断 `err != nil || len(result.Contents) != 1`。该分支执行 `return nil, false`，见 [wiki_mcp.go L68](file://internal/cmd/wiki_mcp.go#L68)。


**章节来源** [wiki_mcp.go L21](file://internal/cmd/wiki_mcp.go#L21)、[peer.go L20](file://internal/wikiexport/peer.go#L20)、[wiki_cooldown.go L42](file://internal/cmd/wiki_cooldown.go#L42)

## 依赖分析

实际读到 16 个不同的 Go 导入路径。以下每项列出一处导入文件，最多展示十二项。

- `context` — [wiki_cooldown.go](file://internal/cmd/wiki_cooldown.go)
- `encoding/json` — [wiki_mcp.go](file://internal/cmd/wiki_mcp.go)
- `errors` — [wiki_mcp.go](file://internal/cmd/wiki_mcp.go)
- `fmt` — [wiki_cooldown_test.go](file://internal/cmd/wiki_cooldown_test.go)
- `github.com/modelcontextprotocol/go-sdk/mcp` — [wiki_mcp.go](file://internal/cmd/wiki_mcp.go)
- `io` — [wiki_cooldown_test.go](file://internal/cmd/wiki_cooldown_test.go)
- `net/http` — [wiki_cooldown.go](file://internal/cmd/wiki_cooldown.go)
- `net/http/httptest` — [wiki_cooldown_test.go](file://internal/cmd/wiki_cooldown_test.go)
- `repo-wiki/internal/model` — [wiki_mode_test.go](file://internal/cmd/wiki_mode_test.go)
- `repo-wiki/internal/storage` — [wiki_mode_test.go](file://internal/cmd/wiki_mode_test.go)
- `repo-wiki/internal/wikiexport` — [wiki_mcp.go](file://internal/cmd/wiki_mcp.go)
- `strconv` — [wiki_cooldown.go](file://internal/cmd/wiki_cooldown.go)

### 来自其他分组的调用

- I1 · `record` 在 [wiki_ai.go L52](file://internal/cmd/wiki_ai.go#L52) 调用 `releaseSlot`，目标定义见 [wiki_window.go L22](file://internal/cmd/wiki_window.go#L22)。
- I2 · `record` 在 [wiki_ai.go L53](file://internal/cmd/wiki_ai.go#L53) 调用 `finishProbe`，目标定义见 [wiki_cooldown.go L132](file://internal/cmd/wiki_cooldown.go#L132)。
- I3 · `dispatch` 在 [wiki_ai.go L98](file://internal/cmd/wiki_ai.go#L98) 调用 `readEvidence`，目标定义见 [wiki_mcp.go L48](file://internal/cmd/wiki_mcp.go#L48)。
- I4 · `chat` 在 [wiki_ai.go L132](file://internal/cmd/wiki_ai.go#L132) 调用 `attempt`，目标定义见 [wiki_cooldown.go L144](file://internal/cmd/wiki_cooldown.go#L144)。
- I5 · `chat` 在 [wiki_ai.go L146](file://internal/cmd/wiki_ai.go#L146) 调用 `attempt`，目标定义见 [wiki_cooldown.go L144](file://internal/cmd/wiki_cooldown.go#L144)。
- I6 · `completeDraft` 在 [wiki_ai.go L215](file://internal/cmd/wiki_ai.go#L215) 调用 `throttle`，目标定义见 [wiki_cooldown.go L32](file://internal/cmd/wiki_cooldown.go#L32)。


**章节来源** [wiki_cooldown.go](file://internal/cmd/wiki_cooldown.go)、[wiki_mcp.go](file://internal/cmd/wiki_mcp.go)、[wiki_cooldown_test.go](file://internal/cmd/wiki_cooldown_test.go)

## 性能考虑

在本范围发出的调用边中，`enter` 被指向 10 次，定义见 [wiki_cooldown.go L68](file://internal/cmd/wiki_cooldown.go#L68)。这个数字表示静态引用规模，不代表执行频次或耗时。若要调整该实现，先复核这些调用点，再用实际输入测量延迟与分配量。

**章节来源** [wiki_cooldown.go L68](file://internal/cmd/wiki_cooldown.go#L68)

## 结论

[本节为通用指导/总结性内容]

变更前按节点 ID 分别检查调用方和被调方。图中的调用仅表示静态分析的候选关系，同名目标可能有多个。每条边需要独立的调用点，间接路径不能作为直接调用的证明。修改后重新生成并校验文档，再用测试核对关键分支的输入和输出。

**章节来源** [wiki_cooldown.go](file://internal/cmd/wiki_cooldown.go)、[wiki_cooldown_test.go](file://internal/cmd/wiki_cooldown_test.go)、[wiki_mcp.go](file://internal/cmd/wiki_mcp.go)
