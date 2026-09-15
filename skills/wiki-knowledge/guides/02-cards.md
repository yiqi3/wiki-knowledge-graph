# 指南 02：知识卡片生成

> 本文件是 `wiki-knowledge` 技能的执行指南。产物写入 `wiki/knowledge/{lang}/**`。

## 生成顺序

1. **先写 `_index.yaml`**（模块树索引）
2. **再写各 `_module.yaml`**（模块元数据）
3. **然后逐模块写卡片正文**（概述/架构设计/技术栈/编码规范）
4. **最后写横切主题卡**

## 卡片类型（kind 体系）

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

## `_index.yaml` 格式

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

## `_module.yaml` 格式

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

## 模块内卡片正文

每个模块目录下写 4 个标准文件（不需要 front matter，直接写正文）：

**概述.md** — 模板：
```markdown
## {模块名}概述

{1-2 段：这个模块做什么、在系统中扮演什么角色}

### 核心职责
- **职责1**：{描述}
- **职责2**：{描述}

### 关键文件
| 文件 | 职责 | 关键位置（函数/行号） |
|------|------|----------------------|
| `path/to/file.php` | {职责} | {关键函数名 + 行号，如 `login()` @ L40} |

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

## 横切主题卡格式（带 front matter）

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