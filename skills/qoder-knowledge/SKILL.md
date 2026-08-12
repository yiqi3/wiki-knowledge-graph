---
name: qoder-knowledge
description: 用 opencode 自己（不依赖 Qoder/Quest 订阅）为当前代码仓库生成 Qoder 风格的知识中心——Repo Wiki、知识卡片（架构/规约/技术栈）与长期记忆。Use when the user asks to 生成/更新/重建 wiki、知识卡片、记忆、知识中心、wiki，或说「复刻 Qoder 知识库 / 不要花 Quest 的钱 / 免费版知识引擎」。生成的文件结构与 Qoder 的 wiki 完全兼容，可被 Qoder 识别、可随 Git 共享。
---

# Qoder 知识中心生成器（Repo Wiki + 知识卡片 + 记忆）

本 skill 是 Qoder 知识中心（Quest 付费功能）的开源替代。你（opencode agent）自己读代码、自己写文档，不消耗任何 Quest Credits。

## 目标产物

在仓库根目录下生成 `wiki/`，包含三大块：

1. **Repo Wiki** — 按主题分类的结构化文档（`wiki/{lang}/content/**/*.md`）
2. **知识卡片** — 从代码提炼的高密度知识单元（`wiki/knowledge/{lang}/**`），含 `_index.yaml` / `_module.yaml` / 卡片正文
3. **长期记忆** — 项目级 + 用户级约定沉淀（`.qoder/memory/`），每次会话自动加载

## 前置检查

- 必须能确定仓库根目录（`.git` 所在目录）。若当前工作目录不是根，先 `git rev-parse --show-toplevel` 找到它。本 skill 的所有输出都以**仓库根**为基准。
- 默认语言中文（`zh`）。若用户要求英文，用 `en`；两者可并存。

## 一、Repo Wiki 生成

### 目录结构

```
wiki/{lang}/content/
├── 项目概述/
├── 架构设计/
├── 数据库设计/
├── API 接口文档/
├── 安全设计/
├── 性能优化/
├── 部署运维/
├── 开发指南/
├── 故障排除/
├── 核心功能模块/
└── 插件系统/（可选）
```

- 每个目录含 `{页面名}.md`；目录可多级嵌套（如 `性能优化/负载均衡与扩展/水平扩展策略/数据分片策略/`）。
- 顶层分类与页面粒度**不照搬**本项目，而是根据目标仓库的真实代码结构决定：先扫 `src/`、`app/`、`templates/`、`config/`、`routes/`、`database/` 等，按业务域归类。
- 每个分类目录内通常含一个与分类同名的 `{分类}.md` 作为总览，其余为子页面。

### 单页格式（必须严格遵守）

每页 markdown 结构如下（这是 Qoder 页面格式，逐条对齐）：

```markdown
# {页面标题}

<cite>
**本文引用的文件**   
- [相对路径](file://相对路径)
- [相对路径](file://相对路径)
</cite>

## 目录
1. [简介](#简介)
2. [核心组件](#核心组件)
...

## 简介
{内容}

## 核心组件
{内容}

```mermaid
graph TB
...
```

图表来源
- [相对路径](file://相对路径)

章节来源
- [相对路径](file://相对路径)

## 依赖分析
...

## 性能考虑
...

## 故障排查指南
...

## 结论
...
```

**规则：**
- `file://` 链接路径以仓库根为基准，用**相对路径**，不要带绝对路径前缀。
- 每页头部 `<cite>` 列出本页引用的全部源文件。
- 有架构关系/流程时用 mermaid（`graph TB`、`sequenceDiagram`、`flowchart TD` 等），图后用「图表来源」列出对应源文件。
- 每个分析性章节末尾用「章节来源」标注依据的源文件。
- 纯总结性段落（如「性能考虑」通用指导、最终「结论」）可不标来源，加注释 `[本节为通用指导/总结性内容，不直接分析具体文件]`。
- 语气客观，直接陈述实现事实，不写营销词。

## 二、知识卡片生成

### 卡片类型（复用 Qoder 的 kind 体系）

| kind | 用途 |
|---|---|
| `business_term` | 业务术语表：关键概念、定义、别名 |
| `configuration_system` | 配置系统：配置来源、加载链、关键项 |
| `dependency_management` | 依赖管理：Composer/npm 双栈、包管理 |
| `build_system` | 构建与部署体系 |
| `error_handling` | 错误处理体系 |
| `logging_system` | 日志系统 |
| `frontend_style` | 前端样式体系 |
| `external_dependency` | 外部依赖/服务（如 Redis、缓存） |

单模块架构知识按模块拆成卡片；跨模块、横切主题（术语/依赖/缓存/日志）用上述 kind。

### 目录结构与元数据

```
wiki/knowledge/{lang}/
├── _index.yaml                  # 模块树索引
├── {模块名}/
│   ├── _module.yaml             # 模块元数据
│   ├── 概述.md
│   ├── 架构设计.md
│   ├── 技术栈.md
│   ├── 编码规范.md
│   └── {子模块}/                # 嵌套子模块（结构递归）
│       ├── _module.yaml
│       ├── 概述.md
│       └── ...
└── {横切主题卡}.md              # 如 业务术语表.md / 本地缓存服务.md
```

### `_index.yaml` 格式

```yaml
# 知识卡导出索引文件
schema_version: 1
locale: zh-CN
branch: {git 当前分支名或生成的标识}
nodes_managed: true
exported_at: "{ISO8601 时间，如 2026-07-17T07:46:02Z}"
modules:
    "":
        dir_name: {根模块目录名}
        title: {根模块标题}
        scope:
            - {仓库根级文件/目录，如 AGENTS.md、README.md、.github/}
        source_files: []
        children:
            - {子模块 key，如 mc_skin_app}
        depends_on: []
        related_to: []
    {模块 key}:
        dir_name: {模块目录名}
        title: {模块标题}
        scope:
            - {模块覆盖的源码路径}
        source_files: []
        children: []
        depends_on: []
        related_to: []
```

- `modules` 是字典，key 为模块标识（`""` 是根模块）。
- `dir_name` = 该模块在 `knowledge/{lang}/` 下的目录名；`title` 为其展示标题（可含全角括号/斜杠等）。
- `scope` = 该模块覆盖的源码路径（目录以 `/` 结尾，文件直接写相对路径）。
- `children` = 子模块 key 列表。
- 嵌套子模块 key 用 `/` 连接（如 `mc_skin_app/skin_texture_lib`）。

### `_module.yaml` 格式

```yaml
schema_version: 1
module_path: {模块 key，根模块为 ""}
title: {模块标题}
scope:
    - {源码路径}
source_files: []
depends_on: []
related_to: []
```

### 卡片 markdown 格式

单文件横切主题卡（带 front matter）：

```markdown
---
kind: external_dependency
name: 本地缓存服务（皮肤预览图）
slug: redis        # 可选，唯一标识
category: external_dependency
category_hints:     # 可选
    - client_constraint
scope:
    - '**'
source_files:
    - {源文件相对路径}
---

{正文，精炼、结构化，直接用事实陈述}
```

模块内页面（概述/架构设计/技术栈/编码规范）**不需要 front matter**，直接写正文，语言精炼。示例：

```markdown
## 配置系统概述

{段落}

### 1. 静态配置文件（部署期）

- **核心文件**: `config/config.php` — 描述
- 配置项组织方式：
```php
return [
    'site_name' => '...',
    ...
];
```

### 2. 关键设计决策

- {决策1}
- {决策2}
```

## 三、长期记忆生成

```
.qoder/memory/
├── PROJECT.md        # 项目级记忆：本项目特有约定、架构事实、踩坑
└── GLOBAL.md         # 用户级记忆：跨项目的个人偏好
```

### 记忆写入规则

记忆不是逐字对话日志，是**去重后的持久结论**。每条记录形如：

```markdown
## {主题}
- **结论**：{一句话可复用的结论}
- **依据**：{代码位置或上下文，可选}
```

写入原则：
- 只在用户要求记住、或本次会话产出对后续有长期价值的结论时写。
- 写入前读现有文件，重复条目合并更新而非追加。
- 项目级放 `PROJECT.md`；用户个人偏好（如「我喜欢 X 风格」）放 `GLOBAL.md`。
- 写完在回复中告知用户：已记录到 `.qoder/memory/PROJECT.md`（或 GLOBAL.md）。

### 会话自动加载

在仓库根 `opencode.json` 的 `instructions` 数组中加入 `.qoder/memory/PROJECT.md`（和全局配置中加入 GLOBAL.md），使其每次会话自动注入上下文。若用户尚未配置，生成记忆文件后顺带检查并提示。

## 四、执行流程

### 1. 首次生成（用户说「生成 wiki / 知识卡片 / 知识中心」）
1. `git rev-parse --show-toplevel` 定位仓库根，确认有 `.git`（否则提示不满足条件）。
2. 扫描目录树（`src/`、`app/`、`config/`、`templates/`、`routes/`、`database/`、`tests/`、`docs/`），列出关键源文件。
3. 阅读入口文件、配置、README、AGENTS.md，理解整体架构。
4. **先生成知识卡片**：划分模块树 → 写 `_index.yaml` 与各 `_module.yaml` → 逐模块写 4 个标准页面 → 写横切主题卡。
5. **再生成 Repo Wiki**：按主题分类建目录树，逐页按「单页格式」写。
6. 生成 `.qoder/memory/PROJECT.md` 记录项目级结论。
7. 完成后用 `find` 校验结构，并汇报产物路径 + 页面数量。

### 2. 更新（用户说「更新 wiki」）
1. 先看现有 `wiki/`，只重写受影响的页面/卡片，不要整体重生成覆盖人工修改。
2. 用 `git diff` 找出变更文件，判断影响哪些模块，只更新对应卡片与 Wiki 页。
3. 保持已有文件风格一致。

### 3. 只生成某一部分
用户指明「只要知识卡片」「只要 wiki」「添加记忆」时，只做对应部分，其余不动。

## 五、验证清单

- [ ] 所有 `.md` 的 `file://` 链接均指向仓库内真实存在的相对路径
- [ ] `knowledge/{lang}/` 下有 `_index.yaml`，且每个模块目录都有 `_module.yaml`
- [ ] `_index.yaml` 的 `children` 与子模块 key 一一对应、无悬空引用
- [ ] `scope` 路径全部指向真实文件/目录
- [ ] 中文文案，无营销腔，无编造不存在的文件
- [ ] `wiki/` 位于仓库根（与 `AGENTS.md` 同级）
- [ ] 不破坏已有手工编辑的页面内容
