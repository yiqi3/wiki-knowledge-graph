# `internal/web`

<cite>
**本文引用的文件**

- [api.go](file://internal/web/api.go)
- [auth.go](file://internal/web/auth.go)
- [knowledge.go](file://internal/web/knowledge.go)
- [pages.go](file://internal/web/pages.go)
- [tasks.go](file://internal/web/tasks.go)
- [web.go](file://internal/web/web.go)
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

`internal/web` 覆盖 9 个文件，共 1173 行，其中按路径识别的测试文件有 3 个。文件类型分布为 go 9 个。图谱记录了 52 个符号定义和 206 条从本范围发出的静态调用边。

状态为待验证。下文的定义与调用均来自工作区静态快照。先按文件表找到符号，再对照箭头和调用行检查实际分支。表格最多列出十二个文件，完整路径清单见模块索引。

**章节来源** [api.go](file://internal/web/api.go)、[api_test.go](file://internal/web/api_test.go)、[auth.go](file://internal/web/auth.go)

## 核心组件

### 文件自述（首行摘录）

- [auth.go L1](file://internal/web/auth.go#L1) · `auth 提供内存会话、登录退出与 CSRF 校验。`
- [knowledge.go L1](file://internal/web/knowledge.go#L1) · `knowledge 实现知识列表、筛选与全文搜索接口。`
- [pages.go L1](file://internal/web/pages.go#L1) · `pages 提供内联样式与脚本的中文管理页面，不包含任何凭据或外部资源。`
- [tasks.go L1](file://internal/web/tasks.go#L1) · `tasks 提供按项目互斥的简单任务状态跟踪。`

| 文件 | 语言与行数 | 定义位置（按源码顺序，最多四处） |
|---|---|---|
| [api.go](file://internal/web/api.go) | go · 199 | `openProject` [api.go L33](file://internal/web/api.go#L33)、`projectViewFor` [api.go L41](file://internal/web/api.go#L41)、`handleListProjects` [api.go L54](file://internal/web/api.go#L54)、`handleAddProject` [api.go L75](file://internal/web/api.go#L75) |
| [api_test.go](file://internal/web/api_test.go)（测试） | go · 147 | `TestProjectsAddReuseAndList` [api_test.go L10](file://internal/web/api_test.go#L10)、`TestAddNonGitRepoRejectsWithoutPath` [api_test.go L41](file://internal/web/api_test.go#L41)、`TestScanRebuildAndKnowledge` [api_test.go L58](file://internal/web/api_test.go#L58)、`TestKnowledgeFilterAndSearch` [api_test.go L91](file://internal/web/api_test.go#L91) |
| [auth.go](file://internal/web/auth.go) | go · 151 | `newSessionStore` [auth.go L23](file://internal/web/auth.go#L23)、`create` [auth.go L27](file://internal/web/auth.go#L27)、`valid` [auth.go L45](file://internal/web/auth.go#L45)、`remove` [auth.go L62](file://internal/web/auth.go#L62) |
| [auth_test.go](file://internal/web/auth_test.go)（测试） | go · 112 | `TestNewHandlerRejectsEmptyAdminToken` [auth_test.go L10](file://internal/web/auth_test.go#L10)、`TestUnauthenticatedPageAndAPI` [auth_test.go L22](file://internal/web/auth_test.go#L22)、`TestLoginWrongTokenAndCSRF` [auth_test.go L45](file://internal/web/auth_test.go#L45)、`TestLoginSuccessCookieAndPage` [auth_test.go L71](file://internal/web/auth_test.go#L71) |
| [knowledge.go](file://internal/web/knowledge.go) | go · 75 | `handleKnowledge` [knowledge.go L9](file://internal/web/knowledge.go#L9)、`handleSearch` [knowledge.go L53](file://internal/web/knowledge.go#L53) |
| [pages.go](file://internal/web/pages.go) | go · 118 | 未抽取到符号，按文件查看 |
| [tasks.go](file://internal/web/tasks.go) | go · 56 | `newTaskTracker` [tasks.go L20](file://internal/web/tasks.go#L20)、`status` [tasks.go L24](file://internal/web/tasks.go#L24)、`acquire` [tasks.go L34](file://internal/web/tasks.go#L34) |
| [web.go](file://internal/web/web.go) | go · 198 | `NewHandler` [web.go L35](file://internal/web/web.go#L35)、`ServeHTTP` [web.go L50](file://internal/web/web.go#L50)、`handleAdminPage` [web.go L78](file://internal/web/web.go#L78)、`handleAPI` [web.go L90](file://internal/web/web.go#L90) |
| [web_test.go](file://internal/web/web_test.go)（测试） | go · 117 | `testConfig` [web_test.go L18](file://internal/web/web_test.go#L18)、`newTestHandler` [web_test.go L26](file://internal/web/web_test.go#L26)、`newGitRepo` [web_test.go L35](file://internal/web/web_test.go#L35)、`doReq` [web_test.go L47](file://internal/web/web_test.go#L47) |


**章节来源** [auth.go L1](file://internal/web/auth.go#L1)、[knowledge.go L1](file://internal/web/knowledge.go#L1)、[pages.go L1](file://internal/web/pages.go#L1)

## 架构总览

```mermaid
flowchart LR
 N1["openProject · api.go L33"]
 N2["OpenWorkspace · workspace.go L80"]
 N1 -->|L34| N2
 N3["projectViewFor · api.go L41"]
 N4["status · tasks.go L24"]
 N3 -->|L42| N4
 N5["handleListProjects · api.go L54"]
 N6["OpenRegistry · registry.go L32"]
 N5 -->|L55| N6
 N7["handleAddProject · api.go L75"]
 N8["decodeBody · web.go L150"]
 N7 -->|L79| N8
 N9["scanProject · api.go L108"]
 N10["OpenProjectStore · store.go L30"]
 N9 -->|L109| N10
 N11["rebuildProject · api.go L134"]
 N12["Close · store.go L64"]
 N11 -->|L139| N12
 N13["handleScan · api.go L156"]
 N14["writeJSONError · web.go L181"]
 N13 -->|L159| N14
 N15["handleRebuild · api.go L175"]
 N16["Close · registry.go L64"]
 N15 -->|L181| N16
```

**图表来源** [api.go L34](file://internal/web/api.go#L34)、[api.go L42](file://internal/web/api.go#L42)、[api.go L55](file://internal/web/api.go#L55)、[api.go L79](file://internal/web/api.go#L79)、[api.go L109](file://internal/web/api.go#L109)、[api.go L139](file://internal/web/api.go#L139)、[api.go L159](file://internal/web/api.go#L159)、[api.go L181](file://internal/web/api.go#L181)


**章节来源** [api.go L34](file://internal/web/api.go#L34)

## 详细分析

从本组文件可追踪到 7 个其他分组，另有 1 条来自其他分组的调用边。分组是浏览目录，跨组调用可能发生在同一个语言包内。




### 调用路径与分支

箭头表示静态调用。分支条件、循环是否有元素以及提前返回都会影响实际执行路径。

#### 从 `ServeHTTP` 到 `OpenProjectStore`

1. `ServeHTTP` [web.go L50](file://internal/web/web.go#L50)。接收者 `*server`。签名 `func(w http.ResponseWriter, r *http.Request)`。调用见 `s.handleAPI(w, r)`。
2. `handleAPI` [web.go L90](file://internal/web/web.go#L90)。接收者 `*server`。签名 `func(w http.ResponseWriter, r *http.Request)`。位于 `switch r.Method / case http.MethodGet` 分支 [web.go L102](file://internal/web/web.go#L102)。调用见 `s.handleListProjects(w, r)`。
3. `handleListProjects` [api.go L54](file://internal/web/api.go#L54)。接收者 `*server`。签名 `func(w http.ResponseWriter, r *http.Request)`。遍历 `projects` 时 [api.go L67](file://internal/web/api.go#L67)。调用见 `v := s.projectViewFor(p)`。
4. `projectViewFor` [api.go L41](file://internal/web/api.go#L41)。接收者 `*server`。签名 `func(p storage.Project) projectView`。调用见 `store, err := storage.OpenProjectStore(s.dataDir, p.ProjectID)`。调用后若 `err != nil` [api.go L44](file://internal/web/api.go#L44)，执行 `return v` [api.go L45](file://internal/web/api.go#L45)。
5. `OpenProjectStore` [store.go L30](file://internal/storage/store.go#L30)。目标定义位于本组之外。
- **变更影响** 若调整 `projectViewFor`，还需检查 `handleAddProject` 在 [api.go L103](file://internal/web/api.go#L103) 的调用。

```mermaid
flowchart TD
 F0["ServeHTTP · web.go L50"]
 F0 -->|调用 L72| F1["handleAPI · web.go L90"]
 F1 -->|调用 L103| F2["handleListProjects · api.go L54"]
 F2 -->|调用 L68| F3["projectViewFor · api.go L41"]
 F3 -->|调用 L43| F4["OpenProjectStore · store.go L30"]
```

**图表来源** [web.go L72](file://internal/web/web.go#L72)、[web.go L103](file://internal/web/web.go#L103)、[api.go L68](file://internal/web/api.go#L68)、[api.go L43](file://internal/web/api.go#L43)

- E1 · `openProject` 在 [api.go L34](file://internal/web/api.go#L34) 调用 `OpenWorkspace`，目标定义见 [workspace.go L80](file://internal/storage/workspace.go#L80)。
- E2 · `projectViewFor` 在 [api.go L42](file://internal/web/api.go#L42) 调用 `status`，目标定义见 [tasks.go L24](file://internal/web/tasks.go#L24)。
- E3 · `handleListProjects` 在 [api.go L55](file://internal/web/api.go#L55) 调用 `OpenRegistry`，目标定义见 [registry.go L32](file://internal/storage/registry.go#L32)。
- E4 · `handleAddProject` 在 [api.go L79](file://internal/web/api.go#L79) 调用 `decodeBody`，目标定义见 [web.go L150](file://internal/web/web.go#L150)。
- E5 · `scanProject` 在 [api.go L109](file://internal/web/api.go#L109) 调用 `OpenProjectStore`，目标定义见 [store.go L30](file://internal/storage/store.go#L30)。
- E6 · `rebuildProject` 在 [api.go L139](file://internal/web/api.go#L139) 调用 `Close`，目标定义见 [store.go L64](file://internal/storage/store.go#L64)。
- E7 · `handleScan` 在 [api.go L159](file://internal/web/api.go#L159) 调用 `writeJSONError`，目标定义见 [web.go L181](file://internal/web/web.go#L181)。
- E8 · `handleRebuild` 在 [api.go L181](file://internal/web/api.go#L181) 调用 `Close`，目标定义见 [registry.go L64](file://internal/storage/registry.go#L64)。
- E9 · `currentSession` 在 [auth.go L76](file://internal/web/auth.go#L76) 调用 `valid`，目标定义见 [auth.go L45](file://internal/web/auth.go#L45)。
- E10 · `handleLogin` 在 [auth.go L101](file://internal/web/auth.go#L101) 调用 `methodNotAllowed`，目标定义见 [web.go L146](file://internal/web/web.go#L146)。
- E11 · `handleLogout` 在 [auth.go L141](file://internal/web/auth.go#L141) 调用 `validCSRF`，目标定义见 [auth.go L82](file://internal/web/auth.go#L82)。
- E12 · `handleKnowledge` 在 [knowledge.go L10](file://internal/web/knowledge.go#L10) 调用 `openProject`，目标定义见 [api.go L33](file://internal/web/api.go#L33)。

### 条件与返回值

以下为源码中的局部分支。判断是否可达时还需检查外层条件和前面的返回语句。

- `projectViewFor` 在 [api.go L44](file://internal/web/api.go#L44) 判断 `err != nil`。该分支执行 `return v`，见 [api.go L45](file://internal/web/api.go#L45)。
- `valid` 在 [auth.go L46](file://internal/web/auth.go#L46) 判断 `id == ""`。该分支执行 `return false`，见 [auth.go L47](file://internal/web/auth.go#L47)。
- `scanProject` 在 [api.go L110](file://internal/web/api.go#L110) 判断 `err != nil`。该分支执行 `return err`，见 [api.go L111](file://internal/web/api.go#L111)。
- `valid` 在 [auth.go L52](file://internal/web/auth.go#L52) 判断 `!ok`。该分支执行 `return false`，见 [auth.go L53](file://internal/web/auth.go#L53)。
- `scanProject` 在 [api.go L117](file://internal/web/api.go#L117) 判断 `err != nil`。该分支执行 `return err`，见 [api.go L118](file://internal/web/api.go#L118)。
- `remove` 在 [auth.go L63](file://internal/web/auth.go#L63) 判断 `id == ""`。该分支执行 `return`，见 [auth.go L64](file://internal/web/auth.go#L64)。
- `scanProject` 在 [api.go L123](file://internal/web/api.go#L123) 判断 `err != nil`。该分支执行 `return err`，见 [api.go L124](file://internal/web/api.go#L124)。
- `currentSession` 在 [auth.go L73](file://internal/web/auth.go#L73) 判断 `err != nil`。该分支执行 `return ""`，见 [auth.go L74](file://internal/web/auth.go#L74)。
- `scanProject` 在 [api.go L127](file://internal/web/api.go#L127) 判断 `err != nil`。该分支执行 `return err`，见 [api.go L128](file://internal/web/api.go#L128)。
- `currentSession` 在 [auth.go L76](file://internal/web/auth.go#L76) 判断 `!s.sessions.valid(cookie.Value)`。该分支执行 `return ""`，见 [auth.go L77](file://internal/web/auth.go#L77)。
- `rebuildProject` 在 [api.go L136](file://internal/web/api.go#L136) 判断 `err != nil`。该分支执行 `return err`，见 [api.go L137](file://internal/web/api.go#L137)。
- `validCSRF` 在 [auth.go L83](file://internal/web/auth.go#L83) 判断 `!strings.EqualFold(strings.TrimSpace(r.Header.Get(csrfHeader)), csrfValue)`。该分支执行 `return false`，见 [auth.go L84](file://internal/web/auth.go#L84)。


**章节来源** [web.go L50](file://internal/web/web.go#L50)、[api.go L54](file://internal/web/api.go#L54)、[store.go L30](file://internal/storage/store.go#L30)

## 依赖分析

实际读到 22 个不同的 Go 导入路径。以下每项列出一处导入文件，最多展示十二项。

- `bytes` — [web_test.go](file://internal/web/web_test.go)
- `context` — [api.go](file://internal/web/api.go)
- `crypto/rand` — [auth.go](file://internal/web/auth.go)
- `crypto/sha256` — [auth.go](file://internal/web/auth.go)
- `crypto/subtle` — [auth.go](file://internal/web/auth.go)
- `encoding/hex` — [auth.go](file://internal/web/auth.go)
- `encoding/json` — [api_test.go](file://internal/web/api_test.go)
- `errors` — [tasks.go](file://internal/web/tasks.go)
- `io` — [web_test.go](file://internal/web/web_test.go)
- `mime` — [auth.go](file://internal/web/auth.go)
- `net/http` — [api.go](file://internal/web/api.go)
- `net/http/httptest` — [web_test.go](file://internal/web/web_test.go)

### 来自其他分组的调用

- I1 · `buildHTTPHandler` 在 [serve.go L86](file://internal/cmd/serve.go#L86) 调用 `NewHandler`，目标定义见 [web.go L35](file://internal/web/web.go#L35)。


**章节来源** [web_test.go](file://internal/web/web_test.go)、[api.go](file://internal/web/api.go)、[auth.go](file://internal/web/auth.go)

## 性能考虑

在本范围发出的调用边中，`writeJSONError` 被指向 30 次，定义见 [web.go L181](file://internal/web/web.go#L181)。这个数字表示静态引用规模，不代表执行频次或耗时。若要调整该实现，先复核这些调用点，再用实际输入测量延迟与分配量。

**章节来源** [web.go L181](file://internal/web/web.go#L181)

## 结论

[本节为通用指导/总结性内容]

变更前按节点 ID 分别检查调用方和被调方。图中的调用仅表示静态分析的候选关系，同名目标可能有多个。每条边需要独立的调用点，间接路径不能作为直接调用的证明。修改后重新生成并校验文档，再用测试核对关键分支的输入和输出。

**章节来源** [api.go](file://internal/web/api.go)、[api_test.go](file://internal/web/api_test.go)、[auth.go](file://internal/web/auth.go)
