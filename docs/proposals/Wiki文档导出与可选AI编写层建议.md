# 建议稿：Wiki 文档与知识卡片导出、Qoder 兼容及可选 AI 编写层

> 文档状态：建议稿 v0.1，供后续交给 GPT 核对仓库、完善设计并拆分实施。
> 本文不是已落地功能的说明，也不改变 `docs/architecture/REPO-WIKI-2.0/` 中已确认的设计原则。
> 观察依据：2026-12-20 对 Qoder CN Repo Wiki 一次完整生成（针对本仓库）的监控，以及本仓库 Go 2.0 当前代码与文档。

## 0. 给后续 GPT 的使用说明

这份文档的目的是把「Qoder Repo Wiki 实际产出了什么」「它与本项目的差异」「本项目可以怎样在保持离线、可验证原则的前提下接近这种产物」整理成一份可继续设计的基础材料。

接手时请先做三件事：

1. 阅读 `AGENTS.md`、`README.md`、`docs/architecture/REPO-WIKI-2.0/README.md`，核对当前实现状态；不要只按旧设计文档假设功能已经存在。
2. 核对 `internal/model/model.go`、`internal/storage/store.go`、`internal/lifecycle/`、`internal/security/`、`internal/mcp/` 与 `internal/cmd/` 的实际接口。
3. 对本文第 10 节的待决问题逐项给出结论，再拆成可独立提交、可测试的阶段；实施时遵守 `AGENTS.md` 的文件行数、中文注释、路径安全、证据与生命周期规则。

如果只做一句话概括本文建议：

> **把「生成 Wiki/知识卡片」拆成一个核心离线导出层 + 一个可选 AI 编写层；先让结构、证据、引用和生命周期可验证，再让 AI 负责文笔与归纳，而不是让 AI 成为核心依赖。**

---

## 1. 背景与结论

### 1.1 Qoder CN Repo Wiki 的实际表现

对本仓库运行 Qoder CN 的 Repo Wiki 后，生成结果位于仓库内 `.qoder/repowiki/`，是一次完整成功的结果：

- 54 篇 Wiki Markdown 页面，约 66.8 万字节，包含 391 个 Mermaid 图块、906 个源码/引用块；
- 91 个知识卡片 Markdown 文件，20 个 `_module.yaml`，以及 `knowledge/zh/_index.yaml`；
- `zh/meta/repowiki-metadata.json` 中记录了 54 个目录、54 个页面、35 条 `WIKI_ITEM -> PARENT_CHILD -> WIKI_ITEM` 关系；
- 知识图谱节点覆盖 `repo`、86 个模块节点以及仓库级专题节点（如 `build_system`、`configuration_system`、`dependency_management`、`error_handling`、`logging_system`）；
- 关系包含 `contains`、`related_to`、`version_of`，另外 Qoder 本地 `atlas.db` 中保存了 512 维向量索引；
- 支持可选的 `.qoder/repowiki/wiki_plan.yaml` 规划文件，用于限定范围、模板、文档白名单和提示；
- 支持增量更新、导回导出与锁定卡片等机制。

需要注意：Qoder 的 Repo Wiki 是其客户端功能，生成过程会调用远端模型网关，本地中间内容存在加密存储；`.qoder/repowiki/` 是**可读的导出产物**，不是其内部数据库。上述数量与格式是本次观察样本，不应被当成永远不变的公开协议。

### 1.2 本项目的现状

本仓库 `repo-wiki` 当前是一个 Go 2.0 实现的本地 MCP 代码知识基础设施，已具备：

- 扫描、文件哈希、Git 差异、SQLite/FTS5、中文检索与上下文组织；
- 静态代码图谱（Tree-sitter 抽取符号与 `defines` / `calls` 边）；
- 知识写入的证据、状态、冲突、版本与回滚，`kb_session_close` 的变更影响分析；
- 9 个 MCP 工具、只读 Resources 与 Prompts；
- 多项目隔离、路径安全、STDIO 与需要 `auth_token` 的 HTTP 模式。

但与「Qoder 风格的知识产物」相比，当前缺少的是**产物层**：

| 能力 | 当前状态 | 差距 |
|---|---|---|
| 可导出的 Wiki 页面 | 无生成与导出层 | 不能直接产出目录化 Markdown 页面 |
| 知识卡片目录 | 有卡片数据模型与文档表 | 没有按模块/专题导出成卡片文件的流程 |
| 页面大纲与模板 | 无 | 没有可读的 Wiki 目录规划 |
| Mermaid 图 | 无 | 图谱只在 SQLite 与 MCP 查询结果中 |
| 引用与细粒度证据 | 有 `doc_meta.source_files` 与图谱边证据 | 没有统一的正文行号引用与校验器 |
| AI 长文编写 | 核心原则明确不依赖 AI | 没有可选的「外部 AI 草稿导入」协议 |
| 产出物增量更新 | 知识索引/图谱已有增量基础 | 没有页面/卡片级脏检测与锁定机制 |

### 1.3 核心判断

1. **能接近的是产物形态与工程能力**：目录化 Wiki、模块知识卡片、Mermaid 图、源码引用、元数据、增量更新与计划文件，都可以由本项目补齐。
2. **不能也不应该在核心中复制 Qoder 的云端生成方式**：本项目原则明确要求核心不依赖 AI 模型、不依赖 Embedding、不依赖外部 AI API。离线模式应始终可用。
3. **自然语言质量可以在边界外获得**：把 AI 当作可选的外部「作者」，通过对话上下文包与草稿导入协议接入，而不是让核心直接调用模型。
4. **不要逆向依赖 Qoder 的内部实现**：只考虑可选地兼容其公开导出目录格式；不读写其加密数据库，不把 `.qoder/repowiki/` 当成唯一存储，也不承诺长期二进制级兼容。

---

## 2. 目标、非目标与不可破坏的原则

### 2.1 目标

- **G1 离线产物导出**：仅凭本项目已有的文档、元数据与图谱，就能离线生成结构化的 Wiki 页面、知识卡片、关系元数据和 Mermaid 图。
- **G2 证据可校验**：生成内容中的源码引用能解析到仓库内真实文件和行号；`verified` 知识必须带 `source_files`；不能验证的内容只能是待验证或更保守状态。
- **G3 可选的 Qoder 兼容目标**：提供独立的目标适配器，把规范产物映射为 `.qoder/repowiki` 风格目录；适配器失败或版本变化不影响核心导出。
- **G4 可选的 AI 编写协议**：提供上下文包导出与草稿导入流程，让用户或外部 AI 产出的文字经过校验、生命周期和版本记录后进入知识库。
- **G5 增量与人工编辑保护**：变更文件只重建受影响的页面/卡片；不静默覆盖人工编辑或锁定内容；保留历史版本。
- **G6 规划可控**：支持类似 `wiki_plan.yaml` 的用户规划，包括范围、模板、文档白名单与补充说明；未配置时也能自动推导基础大纲。

### 2.2 非目标

- 不实现或模仿 Qoder Repo Wiki 的客户端 UI 面板。
- 不把 Qoder 的加密数据库、内部协议或 512 维向量索引作为依赖或迁移目标。
- 不在核心包中引入 LLM SDK、Embedding、网络请求或 API Key 依赖。
- 不为了「图谱看起来完整」而生成没有证据的关系边；动态调用、反射、依赖注入仍按现有原则标记为不支持或未知。
- 不自动把 AI 生成的长文标记为 `verified`，不覆盖来自已验证知识的冲突内容。
- 首期不处理图形化编辑器、多语言翻译流水线和 Windows 专项验证。

### 2.3 必须保持的原则

来自 `AGENTS.md` 与已有设计：

1. 核心不依赖 AI/Embedding/外部 AI API；默认离线可构建、可测试。
2. 源码是事实，知识是整理后的事实；没有证据的内容必须显式标记不确定或待验证。
3. 写入知识带证据与状态；`verified` 必须有 `source_files`。
4. 与已验证知识冲突时保留原文并记录冲突，不能静默覆盖。
5. 状态流转、写入和回滚都留下贡献日志与版本，不删除历史文档。
6. 所有路径经过 `internal/security`，对外错误不泄露服务器绝对路径或内部堆栈。
7. 管理侧导出是本地 CLI 能力；HTTP 模式下不接受客户端指定服务器路径。

---

## 3. 产物模型与现有数据的映射

### 3.1 规范产物（canonical bundle）

建议不要一开始就直接把核心绑定到 Qoder 目录。先在内存与磁盘上定义一个本项目自己的、稳定的**规范产物**，再由导出器映射到不同目标。

建议的规范目录：

```text
<out-dir>/
├── manifest.json              # 构建输入、版本、源提交、输出清单与哈希
├── plan.yaml                  # 规范化后的有效规划（只读输入，不覆盖用户原文件）
├── graph.json                 # 节点/边及证据、置信度（非向量）
├── wiki/
│   ├── overview/<slug>.md
│   ├── getting-started/<slug>.md
│   ├── domain/<slug>.md
│   ├── deep-dive/<slug>.md
│   └── developer-guide/<slug>.md
├── knowledge/
│   ├── _index.yaml
│   └── <module-slug>/
│       ├── _module.yaml
│       ├── overview.md
│       ├── architecture.md
│       ├── tech-stack.md
│       ├── conventions.md
│       └── setup-and-commands.md
└── meta/
    └── relations.json
```

规范产物以英文稳定 slug 作为路径标识，以中文/其他语言标题作为显示内容；目标导出器负责本地化与目录命名。这样未来即使 Qoder 调整目录结构，核心产物和检索索引不必跟着改动。

### 3.2 页面与卡片的元数据

每篇 Markdown 使用统一 front matter，字段至少包括：

```yaml
---
id: wiki/deep-dive/architecture-overview
type: deep_dive
title: 架构总览
status: verified            # verified / pending_verification / possibly_stale / deprecated
module: ""                  # 可选，模块页或卡片填写
sources:
  - path: internal/storage/store.go
    lines: "53-146"
symbols: []
version: 3
generator: deterministic    # deterministic / ai_draft_imported
updated_at: "2026-12-20T12:00:00Z"
---
```

约束：

- front matter 中的状态必须与 `doc_meta` 一致，不能由渲染模板自行发明。
- `sources[].path` 必须是仓库内相对路径；渲染时再生成 `file://...` 链接。
- 行号引用使用 `path:start-end` 或 Markdown 链接 `[path:start-end](file://path#Lstart-Lend)`；单行可用 `path:line`。
- `generator` 用于区分确定性拼装与外部 AI 草稿导入，便于审计与后续降级处理。

### 3.3 页面类型与内容来源

离线模式不「编故事」，而是从已有事实中整理：

| 页面类型 | 内容来源 | 离线无内容时的行为 |
|---|---|---|
| `overview` | 仓库级文档、模块元数据、模块列表 | 生成带缺口的骨架，状态 `pending_verification` |
| `getting_started` | README、配置说明、已有命令文档 | 只有证据段落才写入；缺口显式列出 |
| `domain` | 模块树、模块 `scope` / `title` | 按模块范围生成目录页 |
| `deep_dive` | 模块关键文件、符号、相关已验证文档、图谱关系 | 缺失部分写「待补充」，不生成未证实结论 |
| `developer_guide` | 编码规范、测试、构建、安全等已有约定文档 | 只拼装已有条款与来源 |

页面组装的核心是「按标题组织已有段落 + 插入来源引用」，而不是让模板输出空泛描述。没有对应数据时宁可有明确缺口，也不要制造看似完整的说明。

### 3.4 知识卡片映射

建议卡片类型与 Qoder 样本保持可映射但不要硬编码其私有字段：

| 规范卡片类型 | 主要内容 | 主要数据来源 |
|---|---|---|
| `overview` | 模块职责、边界、关键文件 | `module_meta` + `doc_meta` + 模块文档 |
| `architecture` | 结构、调用/依赖关系、数据流边界 | 模块文档 + `graph_edges`（仅静态证据） |
| `tech_stack` | 语言、框架、工具与版本线索 | 文件语言统计、配置/依赖文档 |
| `conventions` | 编码规范与项目约定 | 已有规范类知识文档 |
| `setup` | 构建、运行、测试、特殊配置 | README、配置文档、命令类知识 |
| 仓库级专题卡片 | 构建、配置、依赖、错误处理、日志等横向主题 | 已有专题文档 + 代码图谱证据 |

规则：

- 只有存在足够证据的字段才输出；缺失字段可以省略或标记缺口，不能用占位套话填充成事实。
- 卡片状态采用「组成它的来源中最保守的状态」：只要关键来源不是 `verified`，卡片就不能标 `verified`；若来源文件已变更，应结合增量信息标为 `possibly_stale`。
- `_module.yaml` 至少包含模块标题、slug、scope、key_files、symbols、relations（带证据）和关联页面 ID。
- 章节文字默认从 `docs` / `doc_meta` 中的对应文档整理；若后续接入 AI 编写层，则由草稿导入流程更新，而不是让渲染器直接调用模型。

### 3.5 图谱与关系映射

`graph.json` 和 `meta/relations.json` 只导出已有事实：

- 节点与 `graph_nodes` 对应，保留 ID、kind、name、path、start/end line；
- `defines`、`calls` 边保留 `source_path`、`start_line`、`end_line`、`evidence_type`、`confidence`；
- 模块依赖来自 `module_meta.depends_on` / `depended_by`，必须同时保留来源说明；
- 若文档或模块元数据中明确记录了关联关系，可以导出为带来源的 `related_to`，但不能仅凭主题相似、文件名相近或模型猜测生成；
- 不输出任何 Embedding 向量，也不把缺少证据的动态调用补成 confirmed 边。

Qoder 目标适配器在映射 `related_to` / `version_of` 等关系时应做保守降级：有来源的导出并标注来源；没有来源的关系不导出，或只放在 `graph.json` 的「未确认/不支持」区域，由检查器提示。

---

## 4. 建议的分层架构

```text
现有核心（不变）
  storage / retrieval / context / graph / lifecycle / security
          │
          ▼
规范 Wiki 产物层（离线、确定性）
  internal/wiki
    plan 解析 → outline 推导 → 卡片组装 → 页面组装
    → 引用注入 → 图谱/Mermaid 渲染 → 校验器 → 规范目录
          │                     │
          ▼                     ▼
目标导出器                 外部 AI 编写层（可选、边界外）
  generic markdown          wiki draft export-context
  qoder adapter（实验）     wiki draft import（校验后写回）
                                  │
                                  ▼
                          lifecycle / history / conflict
```

### 4.1 核心包职责建议

建议新建 `internal/wiki`，按 200/240 行限制拆分为若干文件或子包，建议至少包含：

- 规范产物类型：`Page`、`Card`、`Manifest`、`Relation`、`Citation`、`BuildOptions`；
- 规划解析与验证：读取 `wiki_plan.yaml`，校验范围、模板、文档白名单、上限；
- 大纲推导：从规划 + `module_meta` + 既有文档生成稳定目录；
- 页面与卡片组装：只读取 storage 中已有知识，不直接调用模型；
- 确定性渲染：Front matter、Markdown 标题层级、排序、引用格式、Mermaid 图；
- 校验器：路径越界、断链引用、状态与证据一致性、重复 ID、超限、禁止的绝对路径；
- 导出接口：`Exporter` 抽象，先实现 generic，再增加 qoder adapter；
- 增量状态：基于输出文件哈希、输入文件哈希、源提交生成变更清单。

### 4.2 与已有包的复用关系

- `internal/storage`：读取 `docs`、`doc_meta`、`doc_versions`、`module_meta`、`graph_nodes`、`graph_edges`，必要时增加轻量构建状态表；不复制知识数据到第二套真相源。
- `internal/graph`：只消费已有节点/边与证据，不为了出图重新发明语义关系。
- `internal/gitdiff` 与增量索引：提供变更文件集合与源提交，用于脏检测和 `possibly_stale` 标记。
- `internal/lifecycle`：处理草稿写回时的版本、状态流转、冲突检测与贡献日志。
- `internal/security`：所有输出目录、规划文件、被引用文件与目标路径的校验都必须经由其 API，例如 `ResolveInside`、`ResolveForWrite`、`EnsureInside`。
- `internal/config`：如新增配置项，需保持未知字段拒绝与 0600 权限校验；更推荐把 Wiki 生成参数放在独立规划文件与命令参数中，避免把所有细节塞入主配置。

### 4.3 可选 AI 编写层的边界

核心包不得导入任何模型客户端，也不得在构建过程中发起网络请求。建议先实现**零网络依赖**的草稿协议：

1. `wiki draft export-context`：为一个页面或卡片导出上下文包（JSON/Markdown），包含规划、页面目标、允许引用的来源、检索上下文、图谱关系、必须遵守的规则与输出 schema。
2. 用户自行把上下文包交给外部 GPT/Claude/本地模型，得到草稿文件。
3. `wiki draft import`：解析并校验草稿，不通过则拒绝写入并说明原因；通过后经生命周期规则写回，默认状态 `pending_verification`，记录 `generator=ai_draft_imported` 与贡献日志。

后续如有需要，再单独增加可选的 provider 适配器（独立命令或独立包、显式开启、凭据从环境变量读取）；不能因为加了适配器就让核心构建和测试依赖网络。

---

## 5. 接口建议

### 5.1 CLI 子命令

保持现有 `init` / `scan` / `index` / `migrate` / `check` / `sync` / `serve` 不变，新增一组 `wiki` 子命令：

```bash
# 从模块、既有文档与可选规划文件推导大纲；默认只预览，不写用户规划文件
repo-wiki wiki plan -repo /path/to/repo -config config.yaml

# 离线构建规范产物（不调用任何模型）
repo-wiki wiki build -repo /path/to/repo -config config.yaml -out .repo-wiki-export

# 生成 Qoder 风格目录（显式目标，实验能力）
repo-wiki wiki build -repo /path/to/repo -config config.yaml -target qoder -out .qoder/repowiki

# 检查已有产物：引用是否存在、状态是否有证据、路径是否安全、是否有断链
repo-wiki wiki check -repo /path/to/repo -config config.yaml -out .repo-wiki-export

# 可选：导出/导入外部 AI 草稿（先做协议，不内置模型调用）
repo-wiki wiki draft export-context -repo /path/to/repo -config config.yaml --page <id> --out <file>
repo-wiki wiki draft import -repo /path/to/repo -config config.yaml --file <draft.json>
```

参数建议：

- `-out` 必须是仓库内路径或经安全校验的允许目录；默认不同目标使用不同默认目录，避免误覆盖。
- `-target generic|qoder` 默认 `generic`；`qoder` 明确提示为实验性适配。
- `-force` 仅用于显式覆盖发生用户修改的生成文件；默认不覆盖。
- `-repo` 与 `-project` 沿用现有项目识别逻辑，不新增绕过项目隔离的路径。
- 构建失败时返回非零退出码，并输出可机读的检查摘要；错误信息不包含服务器绝对路径。

### 5.2 规划文件 `wiki_plan.yaml`

建议兼容 Qoder 的规划文件作为**输入提示**，放在 `.qoder/repowiki/wiki_plan.yaml`；同时支持项目自己的 `.repo-wiki/wiki_plan.yaml`（具体优先级由实现决定，建议显式参数或先检查标准位置）。建议 schema 至少覆盖：

```yaml
version: 1
scope:
  include:
    - internal/
    - cmd/
  exclude:
    - testdata/
repowiki:
  template: architecture      # architecture | product_requirement | 自定义模板
  notes: "优先说明各模块的职责边界和调用关系"
  documents:
    - title: 项目总览
      goal: 介绍项目目标与整体结构
      parent: ""
      template: overview
      hints:
        - 必须列出核心包
    - title: 存储层
      goal: 说明 SQLite、FTS5 与版本表
      parent: 架构设计
      template: deep_dive
knowledgecard:
  notes: "模块卡片必须引用源码和对应知识文档"
```

实现注意：

- 用户写的规划文件是输入，不应在构建时被覆盖或重写；生成的规范化版本写到输出目录的 `plan.yaml`。
- 解析时只消费已文档化的字段；未知字段的处理策略（严格拒绝还是忽略并警告）由第 10 节待决问题确定，但不得静默改变用户意图。
- `documents` 白名单决定显式页面；没有规划文件时按模块元数据与已有文档推导基础大纲。
- 上限需要有限制（例如页面数、单页字节数、单图节点数），避免配置导致资源失控；具体数值建议在实现前登记到参数文档。

### 5.3 MCP 表面

当前公开工具固定为 9 个，修改工具需要同步 `internal/mcp/inputs.go`、测试与文档。建议：

- **初期不新增公开工具**。构建、导出、草稿导入属于本地管理操作，由 CLI 完成更安全，也符合「HTTP 模式不接受客户端文件系统路径」的原则。
- 如需让 MCP 客户端读取产物，优先增加只读 Resources（例如产物清单、页面索引），而不是把写文件的路径参数暴露给 HTTP 客户端。
- 如果后续必须增加工具动作，优先评估复用 `kb_maintenance` 的 action 是否足够，并重新评估工具数量与文档口径；不要在未更新测试和文档的情况下悄悄加入第 10 个工具。

---

## 6. 离线确定性生成流程

### 6.1 构建步骤

1. **加载输入**：读取项目存储中的 `docs` / `doc_meta` / `module_meta` / 图谱与可选 `wiki_plan.yaml`。
2. **生成大纲**：规划文件中的 `documents` 优先；否则从模块树 + 模块元数据 + 已有文档生成稳定顺序的大纲。所有页面获得稳定 ID 与 slug。
3. **组装卡片**：按模块与卡片类型收集已有文档与模块元数据；只填充有证据的字段，记录缺口。
4. **组装页面**：按模板拼接已整理内容；加入来源引用；不把缺失信息写成确定事实。
5. **生成关系与图**：从有证据的图谱边与模块依赖生成 `graph.json`、关系清单和 Mermaid 图；控制节点数量与深度，避免超大图。
6. **校验**：检查每个引用路径与行号、状态与证据、违规绝对路径、重复 ID、空页面/超限等。
7. **写出**：先写临时目录，再整体校验通过后原子替换目标目录中的生成文件；记录 `manifest.json` 与输出哈希。
8. **增量**：若输入哈希、规划哈希、源提交未变化且输出未被人工修改，则跳过重建；输出变更时仅替换受影响文件并保留历史。

### 6.2 确定性要求

- 相同输入与同一构建版本应产生字节级稳定输出；排序规则固定（模块顺序、标题、ID）。
- 时间戳只来自数据或构建元数据，避免每次无意义刷新全部文件。
- slug 由稳定 ID 生成并清洗，禁止直接把用户标题当作文件路径。
- Mermaid 图由固定模板生成，节点标签做转义，图中边必须能追溯来源；无法表达的动态关系只放在文本说明或缺口列表，不画成实线。

### 6.3 证据与状态规则

- 页面/卡片中的事实性内容都应关联来源；概念性、引导性文字也不能与来源矛盾。
- `verified` 只在本项目生命周期规则允许时出现：必须有 `source_files`，且没有被标记为冲突或过期。
- 生成时若来源文档状态是 `pending_verification` / `possibly_stale` / `deprecated`，导出状态不得升级为 `verified`；`deprecated` 内容默认不进入正文，可在检查报告中列出。
- 源码变更后，如果受影响页面尚未重新确认，应标为 `possibly_stale` 并保留原内容，等待人工或 AI 重新校验流程处理。
- 引用行号因代码变动失效时，`wiki check` 必须能发现并报出文件与原因。

---

## 7. 增量更新、人工编辑与版本

- `manifest.json` 记录每个输出文件的来源页面/卡片 ID、输入哈希、输出哈希和生成器版本。
- 输入变化（文件哈希或 Git 提交差异）映射到模块与页面 ID，只重建受影响项；无法确定归属时扩大范围并报告原因。
- 用户在输出目录手工修改过的文件（输出哈希与 manifest 不一致）视为人工编辑：默认保留，不静默覆盖；如需覆盖必须显式 `-force`，并最好先保留版本或备份。
- 支持类似 Qoder 的「锁定」语义时，锁定状态应存放在本项目存储或 manifest 中，而不是依赖目标目录的私有元数据。
- 所有页面/卡片修改都进入现有文档版本与贡献日志体系；删除只作为导出清单变化处理，不删除来源知识文档与历史版本。
- 人工编辑回流到知识库时，应通过 `kb_knowledge_write` 或等价生命周期接口写入，而不是只改生成目录导致下次构建丢失。

---

## 8. 安全与合规检查

实现任何导出或导入流程前，先把以下检查写入测试：

- **路径安全**：输出目录、规划文件、引用来源、临时文件全部经 `internal/security` 校验；拒绝绝对路径、`..`、符号链接逃逸到仓库外；slug 只允许安全字符集。
- **写入安全**：显式 `-out`/`-target` 才能写入；默认不要覆盖仓库源码或用户规划文件；写入采用临时文件 + 原子替换；限制单文件与总产物大小。
- **信息收敛**：生成文档、manifest、检查报告和错误信息中不出现服务器绝对路径、内部堆栈或密钥；源码引用只写仓库相对路径。
- **HTTP 边界**：HTTP 模式不新增接受客户端文件系统路径的工具或资源参数；导出由本地 CLI 执行。
- **外部 AI 边界**：上下文包导出必须由用户显式触发；只包含所选页面的必要片段，不默认打包整个仓库；不把凭据写入规划文件、产物或日志；导入草稿时把外部内容视为不可信输入，先做 schema 校验和引用校验。
- **内容安全**：不把 `.env`、私钥、令牌等敏感内容自动写入导出产物；扫描忽略规则与安全检查应覆盖导出读取路径。

---

## 9. 测试与验收建议

### 9.1 测试层次

- **单元测试**：规划解析、大纲稳定排序、slug 清洗、front matter 渲染、引用格式化、状态降级、Mermaid 转义、路径校验、哈希幂等。
- **集成测试**：用临时小仓库完成 `init/scan/index` 后构建规范产物，再检查输出结构与 `wiki check` 结果；全程离线，不调用网络。
- **黄金文件测试**：对固定 fixture 的规范产物做快照；固定时间与排序，断言字节稳定。
- **对手工编辑与增量的测试**：修改一个文件只重建对应页面；修改人工输出后默认不被覆盖；加 `-force` 才覆盖并保留历史。
- **安全测试**：标题包含 `../`、绝对路径、控制字符、超长名称；引用指向仓库外或不存在文件；输出目录越界。
- **AI 草稿协议测试**：拒绝缺 schema、越界引用、伪造符号或声明的草稿；合法草稿默认进入 `pending_verification`；与已验证知识冲突时保留原文并记录冲突；不产生任何网络调用。
- **Qoder 适配器测试**：对本地测试 fixture 验证目录映射与元数据；不要把 Qoder 二进制或远端服务作为测试依赖；版本变化时明确失败并提示使用 generic 目标。

### 9.2 验收清单（建议）

- [ ] 离线 `go build` 与 `go test ./...` 不新增外部服务或模型依赖。
- [ ] 无规划文件时能生成基础大纲；有规划文件时遵循白名单、模板与补充说明。
- [ ] 输出包含规范目录、front matter、图谱 JSON、关系清单、卡片与 `_module.yaml`。
- [ ] 所有 `wiki check` 失败原因可定位到页面/引用/路径，且不泄露服务器绝对路径。
- [ ] 所有 `verified` 内容有有效 `source_files`；无证据内容不被标成确定事实。
- [ ] 不产生无证据的图谱关系或 Embedding 依赖。
- [ ] 重复构建字节稳定；源文件变化只影响相关产物；人工编辑不被静默覆盖。
- [ ] 草稿导入不能绕过生命周期、冲突与版本记录。
- [ ] 新增/修改文件通过行数、中文注释、单测要求；文档与 AGENTS 检查清单同步更新。

---

## 10. 需要 GPT 继续决定或验证的问题

下列问题建议由 GPT 在阅读当前代码后逐项给出结论，并把结论回写到本文或正式设计文档；不要在没有验证的情况下假定 Qoder 内部格式稳定。

1. **规范产物是否需要持久化构建状态表？**
   建议：优先生成目录 + `manifest.json`；只有增量锁定、跨进程并发或审计需要时，才在 SQLite 中增加最小状态表，不复制知识正文。
2. **规范目录与 Qoder 兼容目录的默认输出位置。**
   建议：默认 `.repo-wiki-export/`（或用户指定目录），Qoder 目标需显式 `-target qoder -out .qoder/repowiki`；避免默认覆盖用户已有 `.qoder/repowiki`。
3. **`wiki_plan.yaml` 未知字段策略与兼容版本。**
   建议：限定支持版本并记录兼容策略；对未知字段至少给出警告，严格模式可拒绝。需要确认这是否会破坏用户从 Qoder 复制来的规划文件。
4. **无已有文档时，离线页面应生成骨架还是跳过？**
   建议：显式规划要求的页面生成带缺口骨架并标记待验证；自动推导且完全无事实依据的页面跳过或在清单中报告缺口。
5. **卡片类型的最终集合与模板。**
   建议：先按第 3.4 节五类 + 仓库专题实现，模板只定义结构和证据规则；不要为了对齐 Qoder 名称而改变本项目已有知识语义。
6. **大纲自动推导算法与优先级。**
   建议：规划白名单 > 模块元数据 > 已有文档主题；需要确定模块顺序、父子关系来自 `module_meta.scope` 还是文件路径层级。
7. **引用格式与行号漂移处理。**
   建议：统一 Markdown 链接 `file://` + 相对路径 + 行号范围；源码变化后 `check` 报告失效引用并支持重新确认流程；不要猜测新行号。
8. **增量构建的输入映射与锁定模型。**
   建议：manifest 记录输入/输出哈希；用户修改与锁定默认保留，`-force` 显式覆盖；是否有必要提供文件级锁定命令由 GPT 决定。
9. **AI 草稿协议的具体 schema 与写回入口。**
   建议：先做无网络的上下文包导出 + 草稿 JSON 导入；通过 `internal/lifecycle` 写回；默认 `pending_verification`；`verified` 只能经显式验证动作并带 `source_files`。是否允许将 AI 草稿直接作为 `doc` 正式版本写入，需要明确审计字段。
10. **是否以及何时增加内置模型 provider。**
    建议：至少第一阶段不做；由用户把上下文包交给外部客户端，避免核心联网、密钥管理与模型差异问题。
11. **MCP 是否需要暴露 Wiki 产物。**
    建议：先只读 Resources 或完全不暴露；不要轻易新增第 10 个 MCP 工具，若需要修改 `kb_maintenance` 动作必须同步 inputs、测试、文档。
12. **Qoder 适配器的维护策略。**
    建议：标记实验性，按 `target-version` 或能力探测输出；把映射集中在单独包，核心不依赖 Qoder 元数据；如果 Qoder 格式变化，generic 目标仍可用。
13. **多语言与本地化。**
    建议：规范产物以稳定 ID/英文 slug 存储，显示标题和正文按语言生成；首期只需中文，不要引入自动翻译流水线。
14. **是否需要内置 Mermaid 渲染校验。**
    建议：首期只做语法转义与结构约束，不引入重量级渲染依赖；必要时提供可选检查命令，不影响离线核心。

---

## 11. 建议实施阶段

每个阶段独立提交，避免把导出、兼容和 AI 层堆在一次提交里。

| 阶段 | 内容 | 关键产物 | 验收重点 |
|---|---|---|---|
| M1 规范产物 MVP | 规范数据模型、规划解析、大纲/卡片/页面离线组装、引用、`graph.json`、Mermaid、`wiki check` | `internal/wiki`、`wiki plan/build/check` 命令、单测与临时仓库集成测试 | 完全离线；证据与状态正确；确定性与路径安全 |
| M2 增量与编辑保护 | manifest、输出哈希、受影响重建、人工编辑保护、与版本/日志联动 | 增量状态与测试 | 幂等、增量最小化、不静默覆盖 |
| M3 Qoder 目标适配器 | 目录、YAML、元数据映射；兼容性说明；不依赖 Qoder 内部库 | `internal/wiki` 下的独立 adapter 与 fixture 测试 | generic 不受影响；失败可降级 |
| M4 外部 AI 草稿协议 | 上下文包导出、草稿 schema、校验器、生命周期写回、冲突与版本 | `wiki draft export-context/import`、校验测试 | 默认无网络；无证据不能 verified；冲突保留 |
| M5 可选扩展 | 可选只读 Resources/文档浏览器/provider 适配、性能与并发 | 文档与可选适配器 | 不破坏核心原则；不影响现有 9 工具口径 |

建议 M1 先覆盖 `internal/wiki` 所需的最小存储读取接口，不急着增加很多 CLI 旗标；M2 的 manifest 格式要一次设计清楚，因为后续 Qoder 适配器与增量都依赖它。

---

## 12. 参考：本次 Qoder 导出样本结构

以下仅作为形态参考，不代表本项目必须逐字复制：

- `.qoder/repowiki/` 下包含多级 Markdown Wiki 页面、模块知识卡片、`_module.yaml`、`knowledge/zh/_index.yaml` 与 `zh/meta/repowiki-metadata.json`；
- 页面正文包含 H1/H2 标题、Mermaid 图、`file://` 形式源码引用和代码片段块；
- 知识卡片按模块与仓库级专题组织，卡片中引用了源码路径并带有关系信息；
- 规划文件支持 `scope.include/exclude`、模板、备注、文档白名单（`title` / `goal` / `parent` / `hints` / `template`）以及知识卡片备注；
- 增量逻辑围绕提交差异、大纲变更操作（如新增、删除、重规划、更新）和卡片锁定展开。

本项目建议吸收其中与本项目原则相容的部分：**目录化产物、知识卡片组织、源码引用、规划文件、增量与锁定思想**；不吸收其中的云端模型依赖、加密内部库和基于向量的关系推断。

---

## 13. 交接给 GPT 的下一步

建议 GPT 接手后按以下顺序产出：

1. 一份「现状核对表」：逐项标记本文提到的能力在代码中是否存在、接口位置和限制。
2. 一份「决策记录」：回答第 10 节问题，明确规范产物 schema、CLI 参数、`wiki_plan.yaml` 兼容策略、状态与冲突规则。
3. 一份「实施任务拆分」：按 M1–M4 拆成独立提交与测试清单，标明涉及文件与包边界。
4. 按仓库规则实现：Go 离线环境、中文注释、文件行数限制、单测、路径安全、证据与生命周期规则；每阶段同步更新文档状态表与 README（仅在实际落地后更新「已实现」状态）。

在未确认上述设计前，不要直接修改核心存储、MCP 工具清单或添加任何模型/网络依赖。
