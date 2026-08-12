# Wiki Knowledge Graph MCP Server

> Quest 知识引擎开源替代 — 免费的 Qoder 格式知识中心生成系统

[![License: MIT](https://img.shields.io/badge/License-MIT-yellow.svg)](https://opensource.org/licenses/MIT)
[![Node.js](https://img.shields.io/badge/Node.js-18+-green.svg)](https://nodejs.org/)
[![MCP](https://img.shields.io/badge/MCP-Supported-blue.svg)](https://modelcontextprotocol.io/)

## 📋 项目简介

本项目是 [Quest 知识引擎](https://quest.ai/) 的开源替代方案，提供完整的 **Repo Wiki 自动生成**、**知识卡片管理**、**长期记忆沉淀** 能力。输出目录与 Qoder 完全兼容，可直接被 Qoder 识别和共享。

### ✨ 核心功能

| 功能 | 说明 |
|------|------|
| **Wiki 页面生成** | 自动扫描源码，生成结构化技术文档（项目概述、架构设计、数据库设计等） |
| **知识卡片管理** | 从代码提炼高密度知识单元，支持分类检索和图谱关联 |
| **变更检测** | 基于哈希/mtime 快照比对，精准检测代码变更，只更新受影响页面 |
| **向量检索** | 混合检索知识库与源码，支持语义搜索 |
| **知识图谱** | 构建模块依赖关系图，可视化架构拓扑 |
| **长期记忆** | 自动沉淀项目级和用户级约定，跨会话保持上下文 |

### 🎯 适用场景

- **项目开发期**：自动生成技术文档，保持文档与代码同步
- **团队协作**：新人快速上手，降低沟通成本
- **知识沉淀**：架构决策、踩坑经验自动归档
- **网站生成**：一键生成项目官网，支持自定义主题

---

## 🚀 快速开始

### 环境要求

- Node.js >= 18
- Git >= 2.30
- MCP 客户端（ZCode、Cursor、Windsurf 等）

### 安装

```bash
# 克隆仓库
git clone https://gitee.com/yiqirq/wiki-knowledge-graph.git
cd wiki-knowledge-graph

# 安装依赖
npm install

# 启动 MCP 服务器
node index.js
```

### ZCode 配置

在 ZCode 的 MCP 配置中添加：

```json
{
  "mcpServers": {
    "wiki": {
      "command": "node",
      "args": ["/path/to/wiki-knowledge-graph/index.js"]
    }
  }
}
```

---

## 📁 目录结构

```
wiki-knowledge-graph/
├── index.js              # MCP 服务器主入口（28KB）
├── graph.js              # 知识图谱构建与查询（14KB）
├── vector.js             # 向量检索引擎（6.5KB）
├── pipeline.js           # 数据处理管道（1.2KB）
├── package.json          # 依赖配置
├── start.sh              # 启动脚本
├── README.md             # 本文件
├── SKILL.md              # MCP 内置 Skill 配置
└── skills/
    └── qoder-knowledge/
        └── SKILL.md      # ZCode Skill 完整配置（287行）
```

### 核心模块说明

| 文件 | 大小 | 功能 |
|------|------|------|
| `index.js` | 28KB | MCP 服务器主逻辑，工具注册、请求处理、质量校验 |
| `graph.js` | 14KB | 知识图谱构建、存储、查询（SQLite + 内存索引） |
| `vector.js` | 6.5KB | TF-IDF + 哈希向量检索，支持 CJK 二元组 |
| `pipeline.js` | 1.2KB | 增量更新管道，变更检测与页面刷新 |
| `skills/qoder-knowledge/SKILL.md` | 9.8KB | 完整的知识库生成流程指导 |

---

## 🔧 MCP 工具列表

### 1. kb_scan_project

扫描项目源码结构树，返回文件列表，用于规划 Wiki 分类与模块划分。

**参数：**
- `targetPath` (required): 仓库根绝对路径
- `include` (optional): 包含的 glob 模式，默认 `**/*`
- `exclude` (optional): 额外排除的 glob 模式

**示例：**
```json
{
  "targetPath": "/path/to/your/project",
  "include": ["src/**/*", "docs/**/*"],
  "exclude": ["**/*.test.js", "**/node_modules/**"]
}
```

### 2. kb_check_changes

检测代码自上次生成知识库以来的变更，返回 changed/added/removed 文件列表。

**参数：**
- `targetPath` (required): 仓库根绝对路径
- `scope` (optional): 限定检测范围，默认全仓库

**返回值：**
```json
{
  "first": true,
  "changed": ["src/foo.js"],
  "added": ["src/bar.js"],
  "removed": ["src/baz.js"]
}
```

### 3. kb_write_wiki

写入 Repo Wiki 页面，支持质量校验（字数≥800、cite≥3、mermaid≥1、章节≥2）。

**参数：**
- `targetPath` (required): 仓库根绝对路径
- `pagePath` (required): 相对路径，如 `zh/content/架构设计/架构设计.md`
- `content` (required): Qoder 格式 markdown（含 `<cite>` 与 `file://` 引用）
- `language` (optional): 语言代码，默认 `zh`
- `strict` (optional): 是否强制质量校验，默认 `true`

**质量校验规则：**
- ✅ 字数 ≥ 800
- ✅ 引用文件 ≥ 3 个（支持 markdown 链接和列表格式）
- ✅ Mermaid 图表 ≥ 1 个
- ✅ 必要章节 ≥ 2 个（简介/核心/依赖/结论）

### 4. kb_write_card

写入知识卡片，带 YAML front matter（kind/name/category/scope/source_files）。

**参数：**
- `targetPath` (required): 仓库根绝对路径
- `cardPath` (required): 相对路径，如 `zh/核心架构/领地模型.md`
- `content` (required): 含 front matter 的完整 markdown

### 5. kb_write_module_yaml

写入模块元数据文件 `_module.yaml`。

**参数：**
- `targetPath` (required): 仓库根绝对路径
- `modulePath` (required): 相对路径，如 `核心架构`
- `data` (required): 模块元数据对象

### 6. kb_write_index_yaml

写入模块树索引文件 `_index.yaml`。

**参数：**
- `targetPath` (required): 仓库根绝对路径
- `modules` (required): 模块树对象
- `branch` (optional): git 分支名

### 7. kb_memory_write

写入长期记忆，自动去重合并。

**参数：**
- `targetPath` (required): 仓库根绝对路径
- `topic` (required): 主题标题
- `conclusion` (required): 一句话可复用结论
- `scope` (optional): project（项目级）或 global（用户级），默认 project
- `basis` (optional): 依据说明

### 8. kb_memory_read

读取长期记忆（PROJECT.md + GLOBAL.md）。

**参数：**
- `targetPath` (required): 仓库根绝对路径
- `scope` (optional): all/project/global，默认 all

### 9. kb_read_knowledge

读取知识库中的知识卡片或 Wiki 页面。

**参数：**
- `targetPath` (required): 仓库根绝对路径
- `relPath` (required): 相对路径，如 `zh/content/架构设计/架构设计.md`

---

## 📖 使用流程

### 首次初始化

```mermaid
flowchart TD
    A[用户请求生成知识库] --> B[kb_scan_project 扫描项目]
    B --> C[kb_check_changes 建立基线]
    C --> D{first?}
    D -->|是| E[理解架构，规划模块树]
    D -->|否| F[仅更新变更文件]
    E --> G[生成知识卡片]
    G --> H[生成 Repo Wiki 页面]
    H --> I[沉淀长期记忆]
    I --> J[完成]
```

### 增量更新

```mermaid
flowchart LR
    A[代码变更] --> B[kb_check_changes]
    B --> C{有变更?}
    C -->|否| D[跳过]
    C -->|是| E[定位受影响模块]
    E --> F[仅更新对应页面]
    F --> G[保护人工编辑区块]
```

### 质量校验流程

```mermaid
flowchart TD
    A[写入内容] --> B{字数 ≥ 800?}
    B -->|否| C[打回补充深度分析]
    B -->|是| D{cite ≥ 3?}
    D -->|否| E[打回添加引用]
    D -->|是| F{mermaid ≥ 1?}
    F -->|否| G[打回添加图表]
    F -->|是| H{章节 ≥ 2?}
    H -->|否| I[打回补充章节]
    H -->|是| J[写入成功]
```

---

## 🎨 输出格式规范

### Wiki 页面格式

```markdown
# 页面标题

<cite>
**本文引用的文件**
- [文件名.js](file://相对路径)
- [配置文件.toml](file://相对路径)
</cite>

## 目录
1. [简介](#简介)
2. [核心组件](#核心组件)
3. [架构总览](#架构总览)
4. [详细分析](#详细分析)
5. [性能考虑](#性能考虑)
6. [故障排查指南](#故障排查指南)
7. [结论](#结论)

## 简介
{内容}

## 核心组件
{内容}

```mermaid
graph TB
    A[模块A] --> B[模块B]
```

**图表来源**
- [module_a.js](file://module_a.js)
- [module_b.js](file://module_b.js)

## 依赖分析
{内容}

**章节来源**
- [dependency.js](file://dependency.js)

## 结论
{总结性内容}
```

### 知识卡片格式

```markdown
---
kind: configuration_system
name: 配置系统
category: 核心架构
scope:
  - src/config/
source_files:
  - config.js
  - settings.py
---

# 配置系统

## 概述
{内容}

## 关键配置项
| 配置项 | 类型 | 默认值 | 说明 |
|--------|------|--------|------|
| ... | ... | ... | ... |

## 变更日志
- 2024-01-01: 初始版本
```

---

## 🔒 人工编辑保护

系统自动保护人工编辑的区块，不会被整体覆盖：

```markdown
<!-- human-edited: start id="section-1" -->
## 人工维护的章节
这里的内容会被保留，即使重新生成知识库。
<!-- human-edited: end -->
```

---

## 📊 与 Quest 对比

| 功能 | Quest（付费） | 本项目（免费） |
|------|--------------|---------------|
| Wiki 生成 | ✅ | ✅ |
| 知识卡片 | ✅ | ✅ |
| 变更检测 | ✅ | ✅ |
| 向量检索 | ✅ | ✅ |
| 知识图谱 | ✅ | ✅ |
| 长期记忆 | ✅ | ✅ |
| 价格 | 💰 付费 | 🆓 免费 |

---

## 🤝 贡献指南

欢迎提交 Issue 和 Pull Request！

### 开发环境

```bash
# 克隆仓库
git clone https://gitee.com/yiqirq/wiki-knowledge-graph.git
cd wiki-knowledge-graph

# 安装依赖
npm install

# 运行测试
npm test

# 启动开发服务器
npm start
```

### 提交规范

```
feat: 添加新功能
fix: 修复 bug
docs: 更新文档
refactor: 重构代码
test: 添加测试
chore: 构建/工具变更
```

---

## 📄 许可证

MIT License - 详见 [LICENSE](LICENSE) 文件

---

## 🔗 相关链接

- [MCP 官方文档](https://modelcontextprotocol.io/)
- [Qoder 知识中心](https://qoder.com/)
- [Mermaid 图表](https://mermaid.js.org/)
- [YAML 规范](https://yaml.org/spec/)

---

## 📞 联系方式

- Gitee: [yiqirq/wiki-knowledge-graph](https://gitee.com/yiqirq/wiki-knowledge-graph)
- 问题反馈: [Issues](https://gitee.com/yiqirq/wiki-knowledge-graph/issues)
