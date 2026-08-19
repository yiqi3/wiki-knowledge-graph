---
name: qoder-knowledge
description: 用 opencode 自己（不依赖 Qoder/Quest 订阅）为当前代码仓库生成 Qoder 风格的知识中心——Repo Wiki、知识卡片（架构/规约/技术栈）与长期记忆。Use when the user asks to 生成/更新/重建 wiki、知识卡片、记忆、知识中心、wiki，或说「复刻 Qoder 知识库 / 不要花 Quest 的钱 / 免费版知识引擎」。生成的文件结构与 Qoder 的 wiki 完全兼容，可被 Qoder 识别、可随 Git 共享。
---

# Qoder 知识中心生成器（Repo Wiki + 知识卡片 + 记忆）

本 skill 是 Qoder 知识中心（Quest 付费功能）的开源替代。你（AI agent）自己读代码、自己写文档，不消耗任何 Quest Credits。

## 目标产物

在仓库根目录下生成 `wiki/`，包含三大块：

1. **Repo Wiki** — 按主题分类的结构化文档（`wiki/{lang}/content/**/*.md`）
2. **知识卡片** — 从代码提炼的高密度知识单元（`wiki/knowledge/{lang}/**`），含 `_index.yaml` / `_module.yaml` / 卡片正文
3. **长期记忆** — 项目级 + 用户级约定沉淀（`wiki/memory/`），每次会话自动加载

## 前置检查

- 必须能确定仓库根目录（`.git` 所在目录）。若当前工作目录不是根，先 `git rev-parse --show-toplevel` 找到它。本 skill 的所有输出都以**仓库根**为基准。
- 默认语言中文（`zh`）。若用户要求英文，用 `en`；两者可并存。

---

## 〇、项目侦察（必须先做）

在生成任何文档之前，按以下步骤系统性理解项目。**不要跳过任何一步。**

### 步骤 0.1：目录树扫描

```
kb_scan_project targetPath=<仓库根>
```

从返回的文件列表中，识别以下关键目录：
- **入口文件**：`index.php`、`app.js`、`main.py`、`server.go` 等
- **配置**：`config/`、`.env`、`*.toml`、`*.yaml`
- **路由**：`routes/`、`src/Core/routes.php`、`router/`
- **控制器/处理器**：`Controllers/`、`handlers/`、`api/`
- **模型/数据层**：`Models/`、`database/`、`migrations/`、`schema.*`
- **服务/业务逻辑**：`Services/`、`Core/`、`lib/`
- **中间件**：`Middleware/`、`middleware/`
- **模板/视图**：`templates/`、`views/`、`resources/views/`
- **前端资源**：`public/assets/`、`static/`、`src/frontend/`
- **测试**：`tests/`、`__tests__/`、`spec/`
- **文档**：`README.md`、`AGENTS.md`、`CLAUDE.md`、`docs/`

### 步骤 0.2：关键文件阅读（按优先级）

**必须读（理解全貌）**：
1. `README.md` / `AGENTS.md` / `CLAUDE.md` — 项目定位、架构说明
2. 入口文件 — 请求如何进入系统
3. 路由文件 — 所有 URL 端点与对应控制器
4. 配置文件 — 系统行为参数
5. 数据库 schema/migrations — 数据模型

**按需读（深入模块时）**：
6. 控制器方法 — 具体业务逻辑
7. 服务类 — 核心算法/外部服务集成
8. 中间件 — 横切关注点（认证、限流、日志）
9. 模型类 — 数据关系与业务规则

### 步骤 0.3：架构判断

读完上述文件后，回答以下问题（在心里，不需要输出）：
- 这是什么架构模式？（MVC / 分层 / 微服务 / 单体 / Serverless）
- 有几个主要业务域？（用户、订单、支付、内容…）
- 数据怎么存？（关系型 / NoSQL / 文件 / 混合）
- 前后端怎么交互？（SSR / SPA / API + 前端分离）
- 有无插件/扩展系统？

**这些答案决定了你的模块划分和 Wiki 分类。**

---

## 一、模块划分决策树

**不要拍脑袋分模块。** 按以下规则从代码结构推导：

### 规则 1：目录即模块

如果项目有清晰的目录划分（如 `src/Controllers/`、`src/Services/`），直接以目录为单位划分模块。

### 规则 2：文件聚类

如果一个目录下有多个不相关的文件（如 `Controllers/` 下有 AuthController、PaymentController、SkinController），按**业务域**拆分为子模块：
- AuthController → 「用户认证」子模块
- PaymentController → 「支付系统」子模块
- SkinController → 「皮肤管理」子模块

### 规则 3：横切主题单独成卡

不属于某个模块、而是跨越多个模块的主题，用横切知识卡片：
- 配置系统、日志系统、错误处理、缓存策略、安全设计、部署体系

### 规则 4：模块粒度控制

- **太大**：一个模块覆盖 20+ 文件 → 拆成子模块
- **太小**：一个模块只有 1 个文件 → 合并到父模块或相关模块
- **合适**：一个模块覆盖 3-10 个紧密相关的文件

### 模块树示例

```
根模块 ""
├── 核心框架（路由/视图/数据库/辅助函数）    ← src/Core/
├── 用户认证与后台管理                      ← src/Controllers/Auth*, Admin*
├── 皮肤库与纹理渲染                        ← src/Controllers/Skinlib*, Texture* + src/Services/Renderer/
├── 用户侧控制器                            ← src/Controllers/Player*, Closet*, Notification*
├── 共享服务与中间件                        ← src/Services/ + src/Middleware/
└── 管理后台                                ← templates/admin/
```

---

## 二、知识卡片生成

### 生成顺序

1. **先写 `_index.yaml`**（模块树索引）
2. **再写各 `_module.yaml`**（模块元数据）
3. **然后逐模块写卡片正文**（概述/架构设计/技术栈/编码规范）
4. **最后写横切主题卡**

### 卡片类型（kind 体系）

| kind | 用途 | 何时使用 |
|---|---|---|
| `business_term` | 业务术语表 | 项目有特殊概念/别名时 |
| `configuration_system` | 配置系统 | 有多层配置来源时 |
| `dependency_management` | 依赖管理 | 有包管理器时 |
| `build_system` | 构建部署体系 | 有构建脚本/CI 时 |
| `error_handling` | 错误处理体系 | 有统一错误处理时 |
| `logging_system` | 日志系统 | 有日志框架时 |
| `frontend_style` | 前端样式体系 | 有 CSS/主题系统时 |
| `external_dependency` | 外部依赖/服务 | 依赖 Redis/邮件/第三方 API 时 |

### `_index.yaml` 格式

```yaml
schema_version: 1
locale: zh-CN
branch: {git branch}
nodes_managed: true
exported_at: "{ISO8601}"
modules:
    "":
        dir_name: ""
        title: {项目名}
        scope: [{根级文件/目录}]
        source_files: []
        children: [{子模块 key}]
        depends_on: []
        related_to: []
    {模块 key}:
        dir_name: {目录名}
        title: {展示标题}
        scope: [{覆盖的源码路径}]
        source_files: []
        children: []          # 有子模块时填
        depends_on: []        # 依赖的其他模块 key
        related_to: []        # 关联但非依赖的模块 key
```

### `_module.yaml` 格式

```yaml
schema_version: 1
module_path: {模块 key}
title: {模块标题}
scope:
    - {源码路径}
source_files: []
depends_on: []
related_to: []
```

### 模块内卡片正文

每个模块目录下写 4 个标准文件（不需要 front matter，直接写正文）：

**概述.md** — 模板：
```markdown
## {模块名}概述

{1-2 段：这个模块做什么、在系统中扮演什么角色}

### 核心职责
- **职责1**：{描述}
- **职责2**：{描述}

### 关键文件
| 文件 | 职责 | 说明 |
|------|------|------|
| `path/to/file.php` | {职责} | {关键实现细节} |

### 与其他模块的关系
- 依赖 `{模块A}`：{原因}
- 被 `{模块B}` 调用：{场景}
```

**架构设计.md** — 模板：
```markdown
## 架构设计

### 设计模式
{本模块使用了什么设计模式？为什么？}

### 数据流
{请求/数据如何在本模块内流转？}

```mermaid
flowchart TD
    A[入口] --> B{判断}
    B -->|条件1| C[处理1]
    B -->|条件2| D[处理2]
    C --> E[输出]
    D --> E
```

图表来源
- [关键文件](file://path/to/file)

### 关键设计决策
1. **决策1**：{做了什么选择} — {为什么这样选}
2. **决策2**：{做了什么选择} — {为什么这样选}
```

**技术栈.md** — 列出使用的库/框架/语言特性
**编码规范.md** — 列出命名约定/代码风格/注释规范

### 横切主题卡格式（带 front matter）

```markdown
---
kind: {kind 类型}
name: {卡片名称}
category: {kind 类型}
scope:
    - '**'
source_files:
    - {涉及的源文件}
---

## 概述
{精炼描述}

## 核心机制
{详细分析}

## 关键配置/参数
| 项 | 值/类型 | 说明 |
|---|---|---|

## 变更影响
{修改这里会影响什么}
```

---

## 三、Repo Wiki 页面生成

### 目录结构

```
wiki/{lang}/content/
├── 项目概述/          ← 项目介绍、功能、技术栈
├── 架构设计/          ← 整体架构、模块关系、设计模式
├── 数据库设计/        ← 表结构、关系、索引策略
├── API 接口文档/      ← 路由、端点、请求/响应
├── 核心功能模块/      ← 各业务模块详细分析
├── 安全设计/          ← 认证、授权、CSRF、输入校验
├── 性能优化/          ← 缓存、查询优化、懒加载
├── 部署运维/          ← 部署流程、环境要求、监控
├── 开发指南/          ← 开发环境搭建、编码规范
├── 故障排除/          ← 常见错误、调试技巧
└── 插件系统/（可选）  ← 扩展机制
```

### 单页格式（必须严格遵守）

```markdown
# {页面标题}

<cite>
**本文引用的文件**   
- [文件名](file://相对路径)
- [文件名](file://相对路径)
- [文件名](file://相对路径)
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
{2-3 段：这个子系统/功能是什么、解决什么问题、在系统中的位置}

## 核心组件
{逐一分析核心类/函数/文件，说明职责和实现方式}

### 组件 1：{名称}
{分析}

### 组件 2：{名称}
{分析}

## 架构总览

```mermaid
graph TB
    A[模块A] -->|调用| B[模块B]
    B -->|查询| C[(数据库)]
    A -->|缓存| D[(缓存层)]
```

**图表来源**
- [关键文件](file://相对路径)

## 详细分析

### {子主题 1}
{深入分析实现细节}

**章节来源**
- [源文件](file://相对路径)

### {子主题 2}
{深入分析实现细节}

**章节来源**
- [源文件](file://相对路径)

## 依赖分析
{本模块依赖什么、被什么依赖、外部服务依赖}

## 性能考虑
{缓存策略、查询优化、资源管理}

## 结论
{总结性陈述，本页最关键的 3-5 个要点}
```

### 分类型写作指引

不同类型的 Wiki 页面，侧重点不同：

| 页面类型 | 侧重点 | Mermaid 图类型 | cite 文件数 |
|----------|--------|---------------|------------|
| **项目概述** | 功能列表、技术栈、快速上手 | `graph TB` 整体架构 | ≥5 |
| **架构设计** | 分层、模块关系、数据流 | `graph TB` 或 `flowchart TD` | ≥5 |
| **数据库设计** | 表结构、关系、索引、迁移 | `erDiagram` | ≥3（schema + migration） |
| **API 接口** | 端点列表、请求/响应、认证 | `sequenceDiagram` | ≥3（路由 + 控制器） |
| **安全设计** | 认证链、授权模型、防护机制 | `flowchart TD` 认证流程 | ≥4 |
| **核心功能** | 业务逻辑、状态机、算法 | `stateDiagram` 或 `sequenceDiagram` | ≥4 |
| **性能优化** | 缓存层、查询分析、瓶颈 | `graph LR` 数据流 | ≥3 |
| **部署运维** | 环境要求、部署步骤、监控 | `flowchart TD` 部署流程 | ≥3 |

### 数据库设计页特殊模板

```markdown
# 数据库设计

<cite>
**本文引用的文件**
- [schema.sql](file://database/schema.sql)
- [migration文件](file://database/migrations/xxx.sql)
</cite>

## 简介
{数据库类型、表数量、核心实体}

## 表结构总览

| 表名 | 用途 | 核心字段 | 索引 |
|------|------|---------|------|

## 实体关系图

```mermaid
erDiagram
    USERS ||--o{ SKINS : owns
    USERS ||--o{ ORDERS : places
    SKINS }o--|| TEXTURES : uses
```

## 详细表分析
### 表：{表名}
- **用途**：{描述}
- **关键字段**：{列出重要字段及类型}
- **索引策略**：{索引及原因}
- **关联关系**：{外键/逻辑关联}

**章节来源**
- [schema.sql](file://database/schema.sql)
```

### API 接口页特殊模板

```markdown
# API 接口文档

<cite>
**本文引用的文件**
- [routes.php](file://src/Core/routes.php)
- [Controller](file://src/Controllers/XxxController.php)
</cite>

## 简介
{API 风格、认证方式、基础路径}

## 接口总览

| 方法 | 路径 | 控制器 | 中间件 | 说明 |
|------|------|--------|--------|------|

## 认证流程

```mermaid
sequenceDiagram
    participant C as 客户端
    participant M as 中间件
    participant K as 控制器
    participant S as 服务层
    C->>M: 请求 + Token
    M->>M: 验证 Token
    M->>K: 转发请求
    K->>S: 调用业务逻辑
    S-->>K: 返回结果
    K-->>C: JSON 响应
```

## 详细接口说明
### {接口组名}
#### `METHOD /path`
- **功能**：{描述}
- **参数**：{列表}
- **响应**：{示例}
- **错误码**：{列表}
```

---

## 四、多 Agent 分工策略

当项目较大（>50 个源文件）时，单个 agent 上下文可能不够。按以下策略拆分：

### 策略 1：按阶段拆分（推荐）

| 阶段 | 任务 | 预计 token |
|------|------|-----------|
| Agent 1：侦察 | 扫描项目 + 阅读关键文件 + 输出模块树规划 | 20k |
| Agent 2：知识卡片 | 按模块树写 `_index.yaml` + `_module.yaml` + 所有卡片 | 40-80k |
| Agent 3：Wiki 前半 | 写 项目概述 + 架构设计 + 数据库设计 + API 接口 | 40-60k |
| Agent 4：Wiki 后半 | 写 核心功能 + 安全 + 性能 + 部署 + 故障排除 | 40-60k |
| Agent 5：记忆 + 索引 | 写长期记忆 + 重建向量索引 + 最终校验 | 10-20k |

### 策略 2：按模块拆分

每个 agent 负责 1-2 个模块的完整文档（卡片 + Wiki 页面）。需要一个「协调 agent」先输出模块树规划。

### 策略 3：增量更新

代码变更后，不需要全部重写：
1. `kb_check_changes` 获取变更文件列表
2. 根据文件路径判断影响哪些模块
3. 只派 1 个 agent 更新受影响的页面

### 交接规范

Agent 之间通过**文件系统**交接，不依赖内存传递：
- Agent 1 输出 `_index.yaml` → Agent 2 读取它知道模块树
- Agent 2 输出卡片 → Agent 3/4 读取它们知道模块细节
- 每个 agent 完成后用 `kb_memory_write` 记录关键结论

---

## 五、长期记忆生成

```
wiki/memory/
├── PROJECT.md        # 项目级记忆：本项目特有约定、架构事实、踩坑
└── GLOBAL.md         # 用户级记忆：跨项目的个人偏好
```

### 写入规则

记忆不是逐字对话日志，是**去重后的持久结论**。每条记录形如：

```markdown
## {主题}
- **结论**：{一句话可复用的结论}
- **依据**：{代码位置或上下文，可选}
```

写入原则：
- 只在用户要求记住、或本次会话产出对后续有长期价值的结论时写。
- 写入前读现有文件，重复条目合并更新而非追加。
- 项目级放 `PROJECT.md`；用户个人偏好放 `GLOBAL.md`。

### 应该沉淀什么

- 架构决策（为什么选 X 而不是 Y）
- 踩坑经验（某个 API 的隐藏行为）
- 编码约定（命名规范、文件组织规则）
- 部署要点（环境依赖、配置陷阱）
- 性能瓶颈（哪里慢、为什么、怎么优化）

---

## 六、执行流程

### 1. 首次生成（用户说「生成 wiki / 知识卡片 / 知识中心」）

```
1. git rev-parse --show-toplevel → 定位仓库根
2. kb_scan_project → 获取文件列表
3. kb_check_changes → 建立基线快照
4. 阅读入口/配置/路由/README → 理解架构
5. 规划模块树 → kb_write_index_yaml
6. 逐模块 → kb_write_module_yaml + kb_write_card（概述/架构/技术栈/规范）
7. 写横切主题卡 → kb_write_card（带 front matter）
8. 逐分类 → kb_write_wiki（项目概述/架构设计/数据库/API/功能/安全/性能/部署/故障）
9. kb_memory_write → 沉淀项目级结论
10. kb_index → 重建向量索引
11. find 校验结构 → 汇报产物路径 + 页面数量
```

### 2. 增量更新（用户说「更新 wiki」）

```
1. kb_check_changes → 获取 changed/added/removed
2. 判断受影响模块
3. 只重写受影响的页面/卡片（不整体覆盖）
4. 保护人工编辑区块（<!-- human-edited --> 标记）
```

### 3. 只生成某一部分

用户指明「只要知识卡片」「只要 wiki」「添加记忆」时，只做对应部分。

---

## 七、质量规则

### 格式校验（MCP 自动检查）

| 指标 | Wiki 页要求 | 知识卡片要求 |
|------|-----------|------------|
| 字数 | ≥ 800 字符 | ≥ 200 字符 |
| 引用（cite） | ≥ 3 个 `file://` 链接 | front matter 必须有 source_files |
| Mermaid 图 | ≥ 1 个 | 不要求 |
| 必要章节 | ≥ 2 个（简介/核心/依赖/结论） | 不要求 |

### 内容校验（AI 自检）

- [ ] 所有 `file://` 链接指向仓库内**真实存在**的文件
- [ ] `_index.yaml` 的 `children` 与子模块 key 一一对应、无悬空引用
- [ ] `scope` 路径全部指向真实文件/目录
- [ ] 中文文案，客观陈述，无营销词，无编造不存在的文件
- [ ] Mermaid 图语法正确（节点名不含特殊字符、连线格式正确）
- [ ] 每个分析章节有「章节来源」，每个图有「图表来源」
- [ ] 纯总结性段落标注 `[本节为通用指导/总结性内容]`

### 常见错误与修复

| 错误 | 修复 |
|------|------|
| 字数不足 | 增加代码示例、配置表、依赖分析 |
| 引用不足 | 补充相关源文件的 `file://` 链接 |
| 缺少 Mermaid | 添加架构图/流程图/ER 图/时序图 |
| 章节不足 | 补充简介、核心组件、依赖分析、结论 |
| 链接失效 | 确认文件路径存在，用相对路径 |
| Mermaid 语法错 | 节点名用中文需加引号，避免特殊字符 |

---

## 八、验证清单

完成后执行以下检查：

```bash
# 1. 结构完整性
find wiki/ -name "*.md" | wc -l          # Wiki 页面数
find wiki/knowledge/ -name "*.md" | wc -l # 知识卡片数
find wiki/knowledge/ -name "_module.yaml" | wc -l  # 模块数

# 2. 索引一致性
# 检查 _index.yaml 的 children 是否都有对应目录

# 3. 链接有效性
# 抽查 file:// 链接是否指向真实文件

# 4. 汇报
echo "Wiki: X 页, 知识卡片: Y 张, 模块: Z 个"
```

---

## 九、人工编辑保护

```markdown
<!-- human-edited: start id="section-1" -->
## 人工维护的章节
这里的内容不会被自动覆盖。
<!-- human-edited: end -->
```

---

## 十、致谢

- [Quest 知识引擎](https://quest.ai/) - 灵感来源
- [Model Context Protocol](https://modelcontextprotocol.io/) - 标准规范
- [Qoder](https://qoder.com/) - 格式参考
