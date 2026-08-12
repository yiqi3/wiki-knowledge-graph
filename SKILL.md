---
name: qoder-knowledge
description: Quest 知识引擎开源替代。Use when the user asks to 生成/更新 wiki、知识卡片、记忆、知识库、wiki/repowiki，或说「自动更新文档」「不要 Quest 的钱」。自动检测代码变更→更新受影响知识页；自动检索知识库回答；自动沉淀记忆。
---

# Qoder 知识中心（免费引擎）

你拥有 `kb_*` 系列 MCP 工具（qoder-knowledge-mcp），这是 Quest 知识引擎的开源替代。目标是让本仓库具备与 Quest 相同的「自动生成 + 自动更新 + 记忆」能力，输出目录 `wiki/repowiki/` 与 Qoder 完全兼容，可被 Qoder 识别，可随 Git 共享。

## 核心规则

1. **仓库根**：先 `git rev-parse --show-toplevel` 定位仓库根，所有 `targetPath` 用它。
2. **会话开始时**：调用 `kb_memory_read` 加载项目记忆与全局记忆，融入你的上下文。
3. **回答涉及本项目代码的问题时**：先用 `kb_read_knowledge` 读取相关知识页（按需读取，不要整库注入），再回答。
4. **改完代码后**：调用 `kb_check_changes` 检查变更，若有变化，更新受影响的知识页与卡片。
5. **学到长期有价值的结论时**：调用 `kb_memory_write` 沉淀记忆（去重合并，不要重复追加）。

## 一键初始化（kb_init）

用户首次使用或知识库为空时，调用：

```
kb_check_changes targetPath=<仓库根>
```

返回 `first: true` 时，按以下流程生成完整知识库。

## 生成流程（首次或用户要求「生成知识库」）

### 第一步：规划
1. `kb_scan_project` 扫描项目源码树。
2. `kb_check_changes` 建立基线快照。
3. 通读入口文件、config、README、CLAUDE.md，理解整体架构。
4. 按业务域划分模块树（参考已有 `wiki/repowiki/knowledge/{lang}/_index.yaml` 的 modules 结构）。

### 第二步：知识卡片
按模块逐个生成，每个模块目录含：
- `_module.yaml`（用 `kb_write_module_yaml`）
- `概述.md`、`架构设计.md`、`技术栈.md`、`编码规范.md`（用 `kb_write_card`）
横切主题卡（业务术语表、外部依赖、配置系统、日志系统等）直接写 `knowledge/{lang}/*.md`，front matter 带 `kind`（business_term / configuration_system / external_dependency / logging_system / build_system / dependency_management / frontend_style / error_handling）。
最后用 `kb_write_index_yaml` 生成 `_index.yaml` 模块树索引。

### 第三步：Repo Wiki
按主题分类在 `zh/content/` 下建目录树，逐页用 `kb_write_wiki` 写入。每页格式：
- `# 标题` + `<cite>` 区块列出引用的源文件（`file://` 相对路径）
- 必要的 mermaid 图（graph TB / sequenceDiagram / flowchart TD）
- 分析章节末尾标注「章节来源」，图后标注「图表来源」
- 中文，客观陈述实现事实，不编造不存在的文件

### 第四步：记忆
`kb_memory_write` 记录项目级结论（架构决策、约定、踩坑）。

## 更新流程（检测到变更后）

1. `kb_check_changes` 得到 changed/added/removed 文件列表。
2. 判断哪些模块受影响，只更新对应卡片与 wiki 页（用 `kb_write_*` 重新提交），**不要整体重生成覆盖人工修改**。
3. 人工编辑区块 `<!-- human-edited: start id="..." -->` 会被自动保护，不会覆盖。

## 质量要求

- 所有 `.md` 的 `file://` 链接指向仓库内真实存在的相对路径。
- `_index.yaml` 的 `children` 与子模块 key 一一对应，无悬空引用。
- scope 路径指向真实文件/目录。
- 校验器不达标（字数/cite/mermaid/章节）会打回，补齐后重交，不要跳过。
