# `项目概述`

<cite>
**本文引用的文件**

- [platforms.yml](file://.github/workflows/platforms.yml)
- [AGENTS.md](file://AGENTS.md)
- [README.md](file://README.md)
- [main.go](file://cmd/repo-wiki/main.go)
- [REPO-WIKI-2.0.md](file://docs/architecture/REPO-WIKI-2.0.md)
- [00-项目定位与技术选型.md](file://docs/architecture/REPO-WIKI-2.0/00-%E9%A1%B9%E7%9B%AE%E5%AE%9A%E4%BD%8D%E4%B8%8E%E6%8A%80%E6%9C%AF%E9%80%89%E5%9E%8B.md)
- [01-检索系统.md](file://docs/architecture/REPO-WIKI-2.0/01-%E6%A3%80%E7%B4%A2%E7%B3%BB%E7%BB%9F.md)
- [02-任务上下文引擎.md](file://docs/architecture/REPO-WIKI-2.0/02-%E4%BB%BB%E5%8A%A1%E4%B8%8A%E4%B8%8B%E6%96%87%E5%BC%95%E6%93%8E.md)
- [03-知识图谱.md](file://docs/architecture/REPO-WIKI-2.0/03-%E7%9F%A5%E8%AF%86%E5%9B%BE%E8%B0%B1.md)
- [04-知识生命周期与AI协作.md](file://docs/architecture/REPO-WIKI-2.0/04-%E7%9F%A5%E8%AF%86%E7%94%9F%E5%91%BD%E5%91%A8%E6%9C%9F%E4%B8%8EAI%E5%8D%8F%E4%BD%9C.md)
- [05-多仓库隔离.md](file://docs/architecture/REPO-WIKI-2.0/05-%E5%A4%9A%E4%BB%93%E5%BA%93%E9%9A%94%E7%A6%BB.md)
- [06-MCP工具与Skill.md](file://docs/architecture/REPO-WIKI-2.0/06-MCP%E5%B7%A5%E5%85%B7%E4%B8%8ESkill.md)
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

`项目概述` 覆盖 482 个文件，共 53427 行，其中按路径识别的测试文件有 251 个。文件类型分布为 go 412 个、json 34 个、markdown 34 个、yaml 2 个。图谱记录了 1590 个符号定义和 4676 条从本范围发出的静态调用边。

状态为待验证。下文的定义与调用均来自工作区静态快照。先按文件表找到符号，再对照箭头和调用行检查实际分支。表格最多列出十二个文件，完整路径清单见模块索引。

**章节来源** [platforms.yml](file://.github/workflows/platforms.yml)、[AGENTS.md](file://AGENTS.md)、[README.md](file://README.md)

## 核心组件

### 文件自述（首行摘录）

- [AGENTS.md L1](file://AGENTS.md#L1) · `AGENTS.md —— 项目级规则（wiki-knowledge-graph）`
- [README.md L1](file://README.md#L1) · `Repo Wiki 2.0（Go 版）`
- [main.go L1](file://cmd/repo-wiki/main.go#L1) · `repo-wiki 是 Repo Wiki 2.0 单程序入口；main 只做装配，业务在 internal 各包。`
- [REPO-WIKI-2.0.md L1](file://docs/architecture/REPO-WIKI-2.0.md#L1) · `Repo Wiki 2.0`
- [00-项目定位与技术选型.md L1](file://docs/architecture/REPO-WIKI-2.0/00-%E9%A1%B9%E7%9B%AE%E5%AE%9A%E4%BD%8D%E4%B8%8E%E6%8A%80%E6%9C%AF%E9%80%89%E5%9E%8B.md#L1) · `00 · 项目定位与技术选型`
- [01-检索系统.md L1](file://docs/architecture/REPO-WIKI-2.0/01-%E6%A3%80%E7%B4%A2%E7%B3%BB%E7%BB%9F.md#L1) · `01 · 检索系统重新设计`

| 文件 | 语言与行数 | 定义位置（按源码顺序，最多四处） |
|---|---|---|
| [platforms.yml](file://.github/workflows/platforms.yml) | yaml · 44 | 未抽取到符号，按文件查看 |
| [AGENTS.md](file://AGENTS.md) | markdown · 91 | 未抽取到符号，按文件查看 |
| [README.md](file://README.md) | markdown · 239 | 未抽取到符号，按文件查看 |
| [main.go](file://cmd/repo-wiki/main.go) | go · 22 | `main` [main.go L13](file://cmd/repo-wiki/main.go#L13) |
| [REPO-WIKI-2.0.md](file://docs/architecture/REPO-WIKI-2.0.md) | markdown · 1717 | 未抽取到符号，按文件查看 |
| [00-项目定位与技术选型.md](file://docs/architecture/REPO-WIKI-2.0/00-%E9%A1%B9%E7%9B%AE%E5%AE%9A%E4%BD%8D%E4%B8%8E%E6%8A%80%E6%9C%AF%E9%80%89%E5%9E%8B.md) | markdown · 379 | 未抽取到符号，按文件查看 |
| [01-检索系统.md](file://docs/architecture/REPO-WIKI-2.0/01-%E6%A3%80%E7%B4%A2%E7%B3%BB%E7%BB%9F.md) | markdown · 314 | 未抽取到符号，按文件查看 |
| [02-任务上下文引擎.md](file://docs/architecture/REPO-WIKI-2.0/02-%E4%BB%BB%E5%8A%A1%E4%B8%8A%E4%B8%8B%E6%96%87%E5%BC%95%E6%93%8E.md) | markdown · 162 | 未抽取到符号，按文件查看 |
| [03-知识图谱.md](file://docs/architecture/REPO-WIKI-2.0/03-%E7%9F%A5%E8%AF%86%E5%9B%BE%E8%B0%B1.md) | markdown · 40 | 未抽取到符号，按文件查看 |
| [04-知识生命周期与AI协作.md](file://docs/architecture/REPO-WIKI-2.0/04-%E7%9F%A5%E8%AF%86%E7%94%9F%E5%91%BD%E5%91%A8%E6%9C%9F%E4%B8%8EAI%E5%8D%8F%E4%BD%9C.md) | markdown · 147 | 未抽取到符号，按文件查看 |
| [05-多仓库隔离.md](file://docs/architecture/REPO-WIKI-2.0/05-%E5%A4%9A%E4%BB%93%E5%BA%93%E9%9A%94%E7%A6%BB.md) | markdown · 110 | 未抽取到符号，按文件查看 |
| [06-MCP工具与Skill.md](file://docs/architecture/REPO-WIKI-2.0/06-MCP%E5%B7%A5%E5%85%B7%E4%B8%8ESkill.md) | markdown · 238 | 未抽取到符号，按文件查看 |


**章节来源** [AGENTS.md L1](file://AGENTS.md#L1)、[README.md L1](file://README.md#L1)、[main.go L1](file://cmd/repo-wiki/main.go#L1)

## 架构总览

```mermaid
flowchart LR
 N1["main · main.go L13"]
 N2["Run · run.go L15"]
 N1 -->|L18| N2
 N3["lanRequest · access.go L24"]
 N4["hostIP · access.go L42"]
 N3 -->|L25| N4
 N5["rightmostIP · access.go L55"]
 N6["parseForwardedIP · access.go L67"]
 N5 -->|L62| N6
 N7["author · book.go L25"]
 N8["dispatch · wiki_ai.go L92"]
 N7 -->|L28| N8
 N9["runBook · book.go L36"]
 N10["newFlagSet · run.go L64"]
 N9 -->|L37| N10
 N11["publishBook · book.go L90"]
 N12["openRegistry · project.go L14"]
 N11 -->|L91| N12
 N13["planBook · book.go L135"]
 N14["PlanWithOptions · build.go L33"]
 N13 -->|L136| N14
 N15["runCheck · changes.go L11"]
 N16["addCommonFlags · run.go L50"]
 N15 -->|L14| N16
```

**图表来源** [main.go L18](file://cmd/repo-wiki/main.go#L18)、[access.go L25](file://internal/cmd/access.go#L25)、[access.go L62](file://internal/cmd/access.go#L62)、[book.go L28](file://internal/cmd/book.go#L28)、[book.go L37](file://internal/cmd/book.go#L37)、[book.go L91](file://internal/cmd/book.go#L91)、[book.go L136](file://internal/cmd/book.go#L136)、[changes.go L14](file://internal/cmd/changes.go#L14)


**章节来源** [main.go L18](file://cmd/repo-wiki/main.go#L18)、[access.go L25](file://internal/cmd/access.go#L25)、[book.go L28](file://internal/cmd/book.go#L28)

## 详细分析

全库按目录组织，当前记录了 4676 条静态调用边。下表选取调用位置，完整边集及证据类型保存在 graph.json。

### 生产入口与示例

表中的形参需由调用方按声明准备。示例值只演示调用形式，可能触发输入校验。

- `main`（`cmd/repo-wiki`） `func main()` · [main.go L13](file://cmd/repo-wiki/main.go#L13)

本范围缺少适合用简单输入演示的公开函数。请先核对上列声明和调用点，确认参数构造方式与副作用。


### 调用路径与分支

箭头表示静态调用。分支条件、循环是否有元素以及提前返回都会影响实际执行路径。

#### 从 `main` 到 `InspectRepoRoot`

1. `main` [main.go L13](file://cmd/repo-wiki/main.go#L13)。签名 `func()`。调用见 `err := cmd.Run(context.Background(), os.Args[1], os.Args[2:], os.Stdout, os.Stderr)`。
2. `Run` [run.go L15](file://internal/cmd/run.go#L15)。签名 `func(ctx context.Context, name string, args []string, stdout, stderr io.Writer) error`。调用见 `return runWiki(ctx, args, stdout, stderr)`。
3. `runWiki` [wiki.go L12](file://internal/cmd/wiki.go#L12)。签名 `func(ctx context.Context, args []string, out, diag io.Writer) error`。调用见 `_, s, err := storage.OpenWorkspace(cfg.DataDir, p.ProjectID, p.WorkspaceID)`。调用后若 `err != nil` [wiki.go L44](file://internal/cmd/wiki.go#L44)，提前返回 [wiki.go L45](file://internal/cmd/wiki.go#L45)。
4. `OpenWorkspace` [workspace.go L80](file://internal/storage/workspace.go#L80)。签名 `func(dataDir, projectID, id string) (Project, *Store, error)`。调用见 `layout, err := security.InspectRepoRoot(root)`。局部判断 `err != nil` [workspace.go L82](file://internal/storage/workspace.go#L82)，成立时返回 [workspace.go L83](file://internal/storage/workspace.go#L83)。
5. `InspectRepoRoot` [git.go L23](file://internal/security/git.go#L23)。签名 `func(dir string) (GitLayout, error)`。局部判断 `err != nil` [git.go L25](file://internal/security/git.go#L25)，成立时返回 [git.go L26](file://internal/security/git.go#L26)。
- **变更影响** 若调整 `OpenWorkspace`，还需检查 `publishBook` 在 [book.go L103](file://internal/cmd/book.go#L103) 的调用。

```mermaid
flowchart TD
 F0["main · main.go L13"]
 F0 -->|调用 L18| F1["Run · run.go L15"]
 F1 -->|调用 L18| F2["runWiki · wiki.go L12"]
 F2 -->|调用 L43| F3["OpenWorkspace · workspace.go L80"]
 F3 -->|调用 L111| F4["InspectRepoRoot · git.go L23"]
```

**图表来源** [main.go L18](file://cmd/repo-wiki/main.go#L18)、[run.go L18](file://internal/cmd/run.go#L18)、[wiki.go L43](file://internal/cmd/wiki.go#L43)、[workspace.go L111](file://internal/storage/workspace.go#L111)

#### 从 `runBook` 到 `Index`

1. `runBook` [book.go L36](file://internal/cmd/book.go#L36)。签名 `func(ctx context.Context, action string, args []string, out, diag io.Writer) error`。调用见 `return planBook(ctx, flags.repo, o, out)`。局部判断 `err != nil` [book.go L46](file://internal/cmd/book.go#L46)，成立时执行 `return err` [book.go L47](file://internal/cmd/book.go#L47)。
2. `planBook` [book.go L135](file://internal/cmd/book.go#L135)。签名 `func(ctx context.Context, root string, o wiki.Options, out io.Writer) error`。调用见 `result, err := wiki.PlanWithOptions(ctx, root, o)`。调用后若 `err != nil` [book.go L137](file://internal/cmd/book.go#L137)，执行 `return err` [book.go L138](file://internal/cmd/book.go#L138)。
3. `PlanWithOptions` [build.go L33](file://internal/wikiexport/build.go#L33)。签名 `func(ctx context.Context, root string, o Options) (Result, error)`。调用见 `files, _, err := scanner.New(o.Scan).ScanIncremental(ctx, root, nil)`。调用后若 `err != nil` [build.go L38](file://internal/wikiexport/build.go#L38)，提前返回 [build.go L39](file://internal/wikiexport/build.go#L39)。
4. `ScanIncremental` [git.go L22](file://internal/scanner/git.go#L22)。接收者 `*Scanner`。签名 `func(ctx context.Context, root string, previous []model.FileEntry) ([]model.FileEntry, Stats, error)`。调用见 `paths, err := gitdiff.Index(ctx, root)`。局部判断 `err != nil` [git.go L23](file://internal/scanner/git.go#L23)，成立时返回 [git.go L24](file://internal/scanner/git.go#L24)。
5. `Index` [index.go L12](file://internal/gitdiff/index.go#L12)。签名 `func(ctx context.Context, root string) (map[string]string, error)`。局部判断 `err != nil` [index.go L14](file://internal/gitdiff/index.go#L14)，成立时执行 `return nil, err` [index.go L15](file://internal/gitdiff/index.go#L15)。
- **变更影响** 若调整 `planBook`，还需检查 `publishBook` 在 [book.go L101](file://internal/cmd/book.go#L101) 的调用。

```mermaid
flowchart TD
 F0["runBook · book.go L36"]
 F0 -->|调用 L85| F1["planBook · book.go L135"]
 F1 -->|调用 L136| F2["PlanWithOptions · build.go L33"]
 F2 -->|调用 L37| F3["ScanIncremental · git.go L22"]
 F3 -->|调用 L30| F4["Index · index.go L12"]
```

**图表来源** [book.go L85](file://internal/cmd/book.go#L85)、[book.go L136](file://internal/cmd/book.go#L136)、[build.go L37](file://internal/wikiexport/build.go#L37)、[git.go L30](file://internal/scanner/git.go#L30)

- E1 · `main` 在 [main.go L18](file://cmd/repo-wiki/main.go#L18) 调用 `Run`，目标定义见 [run.go L15](file://internal/cmd/run.go#L15)。
- E2 · `lanRequest` 在 [access.go L25](file://internal/cmd/access.go#L25) 调用 `hostIP`，目标定义见 [access.go L42](file://internal/cmd/access.go#L42)。
- E3 · `rightmostIP` 在 [access.go L62](file://internal/cmd/access.go#L62) 调用 `parseForwardedIP`，目标定义见 [access.go L67](file://internal/cmd/access.go#L67)。
- E4 · `author` 在 [book.go L28](file://internal/cmd/book.go#L28) 调用 `dispatch`，目标定义见 [wiki_ai.go L92](file://internal/cmd/wiki_ai.go#L92)。
- E5 · `runBook` 在 [book.go L37](file://internal/cmd/book.go#L37) 调用 `newFlagSet`，目标定义见 [run.go L64](file://internal/cmd/run.go#L64)。
- E6 · `publishBook` 在 [book.go L91](file://internal/cmd/book.go#L91) 调用 `openRegistry`，目标定义见 [project.go L14](file://internal/cmd/project.go#L14)。
- E7 · `planBook` 在 [book.go L136](file://internal/cmd/book.go#L136) 调用 `PlanWithOptions`，目标定义见 [build.go L33](file://internal/wikiexport/build.go#L33)。
- E8 · `runCheck` 在 [changes.go L14](file://internal/cmd/changes.go#L14) 调用 `addCommonFlags`，目标定义见 [run.go L50](file://internal/cmd/run.go#L50)。
- E9 · `runSync` 在 [changes.go L42](file://internal/cmd/changes.go#L42) 调用 `parseFlags`，目标定义见 [run.go L70](file://internal/cmd/run.go#L70)。
- E10 · `runInit` 在 [files.go L27](file://internal/cmd/files.go#L27) 调用 `load`，目标定义见 [run.go L56](file://internal/cmd/run.go#L56)。
- E11 · `scanAndStore` 在 [files.go L54](file://internal/cmd/files.go#L54) 调用 `Close`，目标定义见 [registry.go L64](file://internal/storage/registry.go#L64)。
- E12 · `runScan` 在 [files.go L99](file://internal/cmd/files.go#L99) 调用 `scanAndStore`，目标定义见 [files.go L44](file://internal/cmd/files.go#L44)。

### 条件与返回值

以下为源码中的局部分支。判断是否可达时还需检查外层条件和前面的返回语句。

- `lanRequest` 在 [access.go L26](file://internal/cmd/access.go#L26) 判断 `!ok || !isLAN(peer)`。该分支执行 `return false`，见 [access.go L27](file://internal/cmd/access.go#L27)。
- `author` 在 [book.go L27](file://internal/cmd/book.go#L27) 判断 `p.Overview`。该分支执行 `return d.dispatch(ctx, data, overviewPrompt, p.Review)`，见 [book.go L28](file://internal/cmd/book.go#L28)。
- `runCheck` 在 [changes.go L19](file://internal/cmd/changes.go#L19) 判断 `err != nil`。该分支执行 `return err`，见 [changes.go L20](file://internal/cmd/changes.go#L20)。
- `runInit` 在 [files.go L28](file://internal/cmd/files.go#L28) 判断 `err != nil`。该分支执行 `return err`，见 [files.go L29](file://internal/cmd/files.go#L29)。
- `runIngest` 在 [ingest.go L28](file://internal/cmd/ingest.go#L28) 判断 `err != nil`。该分支执行 `return err`，见 [ingest.go L29](file://internal/cmd/ingest.go#L29)。
- `openRegistry` 在 [project.go L16](file://internal/cmd/project.go#L16) 判断 `err != nil`。该分支执行 `return nil, err`，见 [project.go L17](file://internal/cmd/project.go#L17)。
- `runServe` 在 [serve.go L35](file://internal/cmd/serve.go#L35) 判断 `err != nil`。该分支执行 `return err`，见 [serve.go L36](file://internal/cmd/serve.go#L36)。
- `runUsage` 在 [usage.go L30](file://internal/cmd/usage.go#L30) 判断 `err != nil`。该分支执行 `return err`，见 [usage.go L31](file://internal/cmd/usage.go#L31)。
- `runWiki` 在 [wiki.go L31](file://internal/cmd/wiki.go#L31) 判断 `err != nil`。该分支执行 `return err`，见 [wiki.go L32](file://internal/cmd/wiki.go#L32)。
- `dispatchDraft` 在 [wiki_ai.go L81](file://internal/cmd/wiki_ai.go#L81) 判断 `len(pairs) > 60`。该分支执行 `return "", false`，见 [wiki_ai.go L82](file://internal/cmd/wiki_ai.go#L82)。
- `gatewayFailure` 在 [wiki_budget.go L135](file://internal/cmd/wiki_budget.go#L135) 判断 `code != 400 && code != 422`。该分支执行 `return ""`，见 [wiki_budget.go L136](file://internal/cmd/wiki_budget.go#L136)。
- `retryDelay` 在 [wiki_cooldown.go L21](file://internal/cmd/wiki_cooldown.go#L21) 判断 `sec > 0`。该分支执行 `return time.Duration(min(sec, uint64((1<<63-1)/time.Second))) * time.Second`，见 [wiki_cooldown.go L22](file://internal/cmd/wiki_cooldown.go#L22)。


**章节来源** [main.go L13](file://cmd/repo-wiki/main.go#L13)、[run.go L15](file://internal/cmd/run.go#L15)、[wiki.go L12](file://internal/cmd/wiki.go#L12)

## 依赖分析

实际读到 83 个不同的 Go 导入路径。以下每项列出一处导入文件，最多展示十二项。

- `archive/zip` — [real_source.go](file://test/retrieval/quality/real_source.go)
- `bufio` — [go_imports.go](file://internal/graph/go_imports.go)
- `bytes` — [book_test.go](file://internal/cmd/book_test.go)
- `cmp` — [catalog.go](file://internal/wikiexport/catalog.go)
- `container/list` — [ast_cache.go](file://internal/graph/ast_cache.go)
- `context` — [main.go](file://cmd/repo-wiki/main.go)
- `crypto/rand` — [bootstrap.go](file://internal/config/bootstrap.go)
- `crypto/sha256` — [book.go](file://internal/cmd/book.go)
- `crypto/subtle` — [http.go](file://internal/mcp/http.go)
- `database/sql` — [consistency_test.go](file://internal/incremental/consistency_test.go)
- `encoding/base64` — [bootstrap.go](file://internal/config/bootstrap.go)
- `encoding/csv` — [usage.go](file://internal/storage/usage.go)


**章节来源** [real_source.go](file://test/retrieval/quality/real_source.go)、[go_imports.go](file://internal/graph/go_imports.go)、[book_test.go](file://internal/cmd/book_test.go)

## 性能考虑

在本范围发出的调用边中，`errResult` 被指向 81 次，定义见 [server.go L65](file://internal/mcp/server.go#L65)。这个数字表示静态引用规模，不代表执行频次或耗时。若要调整该实现，先复核这些调用点，再用实际输入测量延迟与分配量。

**章节来源** [server.go L65](file://internal/mcp/server.go#L65)

## 结论

[本节为通用指导/总结性内容]

变更前按节点 ID 分别检查调用方和被调方。图中的调用仅表示静态分析的候选关系，同名目标可能有多个。每条边需要独立的调用点，间接路径不能作为直接调用的证明。修改后重新生成并校验文档，再用测试核对关键分支的输入和输出。

**章节来源** [platforms.yml](file://.github/workflows/platforms.yml)、[AGENTS.md](file://AGENTS.md)、[README.md](file://README.md)
