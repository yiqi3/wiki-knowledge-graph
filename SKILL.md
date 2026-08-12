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

---

## 📚 详细使用文档

### 常见使用场景

#### 场景 1：新项目知识库初始化

```
用户：为这个项目生成知识库
Agent：
1. kb_scan_project targetPath=/path/to/project
2. kb_check_changes targetPath=/path/to/project
3. 理解架构后调用 kb_write_wiki 生成各页面
4. 调用 kb_write_card 生成知识卡片
5. 调用 kb_write_index_yaml 生成索引
6. 调用 kb_memory_write 沉淀记忆
```

#### 场景 2：代码变更后更新文档

```
用户：更新知识库
Agent：
1. kb_check_changes targetPath=/path/to/project
2. 分析 changed/added/removed 文件
3. 只更新受影响的知识页（不整体覆盖）
4. 保护人工编辑区块
```

#### 场景 3：回答项目相关问题

```
用户：这个项目的权限系统是怎么设计的？
Agent：
1. kb_memory_read scope=all 加载记忆
2. kb_read_knowledge relPath=zh/content/架构设计/权限设计.md
3. 基于知识库内容回答
4. 如需补充，调用 kb_memory_write 沉淀新结论
```

### 质量校验详解

#### cite 格式支持

系统支持两种 cite 格式：

**格式 1：Markdown 链接**
```markdown
<cite>
- [文件名.js](file://相对路径)
- [配置文件.toml](file://相对路径)
</cite>
```

**格式 2：列表格式**
```markdown
<cite>
- file://相对路径/文件名.js
- file://相对路径/配置文件.toml
</cite>
```

#### 质量指标

| 指标 | 要求 | 说明 |
|------|------|------|
| 字数 | ≥ 800 | 确保内容深度 |
| 引用数 | ≥ 3 | 确保溯源完整性 |
| Mermaid 图 | ≥ 1 | 增强可视化 |
| 必要章节 | ≥ 2 | 简介/核心/依赖/结论 |

### 路径规范

#### 相对路径规则

所有 `file://` 链接使用**相对路径**（以仓库根为基准）：

```
✅ 正确：
- [MewGuard.java](file://com/mew/mewguard/MewGuard.java)
- [README.md](file://README.md)

❌ 错误：
- [MewGuard.java](file:///root/MC/模组源码/MewGuard/com/mew/mewguard/MewGuard.java)
- [MewGuard.java](file://./com/mew/mewguard/MewGuard.java)
```

#### 目录结构约定

```
wiki/
├── zh/                          # 中文内容
│   ├── content/                 # Wiki 页面
│   │   ├── 项目概述/
│   │   ├── 架构设计/
│   │   ├── 数据库设计/
│   │   └── ...
│   └── knowledge/               # 知识卡片
│       ├── _index.yaml
│       └── 核心架构/
│           ├── _module.yaml
│           └── 领地模型.md
└── en/                          # 英文内容（可选）
```

### 错误处理

#### 常见错误及解决方案

**错误 1：字数不足**
```
错误：字数过少（450，要求≥800），请补充深度分析
解决：增加详细分析、代码示例、架构图解
```

**错误 2：引用不足**
```
错误：<cite> 仅引用 2 个文件（要求≥3）
解决：添加更多源文件引用，使用 file:// 格式
```

**错误 3：缺少图表**
```
错误：至少需要 1 个 Mermaid 图表
解决：添加架构流程图、时序图、类图等
```

**错误 4：章节不足**
```
错误：必要章节不足（简介/核心/依赖/结论 至少 2 个）
解决：添加简介、核心组件、依赖分析、结论等章节
```

---

## 🔧 高级功能

### 向量检索

```javascript
// 使用 kb_search 进行混合检索
const results = await kb_search({
  targetPath: '/path/to/project',
  query: '权限系统实现',
  scope: 'all',  // all/wiki/knowledge/memory/source
  topN: 5
});
```

### 知识图谱查询

```javascript
// 查询模块依赖关系
const graph = await kb_graph_query({
  targetPath: '/path/to/project',
  node: 'MewGuard.java',
  depth: 2,
  kind: 'class'
});
```

### 增量构建

```javascript
// 只更新变更的文件
const changes = await kb_check_changes({
  targetPath: '/path/to/project',
  scope: ['src/**/*']
});

if (changes.changed.length > 0) {
  // 只更新受影响的知识页
  for (const file of changes.changed) {
    await updateKnowledgePage(file);
  }
}
```

---

## 📈 性能优化

### 缓存策略

- **向量索引**：自动增量刷新，避免全量重建
- **知识图谱**：SQLite 持久化，内存索引加速
- **文件快照**：hash/mtime 双重校验，精准检测变更

### 内存管理

- 每个领地约 1KB 内存占用
- 向量索引按需加载
- 知识图谱分块查询

---

## 🎯 最佳实践

### 1. 定期更新

```bash
# 每次代码变更后运行
kb_check_changes targetPath=/path/to/project
# 根据结果更新受影响的页面
```

### 2. 人工保护

```markdown
<!-- human-edited: start id="unique-id" -->
## 人工维护的章节
这里的内容不会被自动覆盖。
<!-- human-edited: end -->
```

### 3. 质量检查

- 确保所有 `file://` 链接指向真实文件
- 确保 `_index.yaml` 的 children 与实际目录一致
- 确保 scope 路径指向真实文件/目录

---

## 🆘 故障排查

### MCP 服务器无法启动

```bash
# 检查 Node.js 版本
node --version  # 需要 >= 18

# 检查依赖
ls node_modules/@modelcontextprotocol/sdk

# 重新启动
node index.js
```

### 质量校验失败

```bash
# 查看详细错误信息
# 错误会返回完整的 errors 数组
# 逐项修复后重新提交
```

### 引用链接失效

```bash
# 验证文件是否存在
ls -la com/mew/mewguard/MewGuard.java

# 使用相对路径（从仓库根开始）
# ✅ file://com/mew/mewguard/MewGuard.java
# ❌ file:///absolute/path/to/MewGuard.java
```

---

## 🙏 致谢

- [Quest 知识引擎](https://quest.ai/) - 灵感来源
- [Model Context Protocol](https://modelcontextprotocol.io/) - 标准规范
- [Qoder](https://qoder.com/) - 格式参考
- [Mermaid](https://mermaid.js.org/) - 图表渲染

---

## 📝 更新日志

### v1.0.0 (2024-08-12)

- ✅ 初始版本发布
- ✅ 支持 Wiki 页面生成
- ✅ 支持知识卡片管理
- ✅ 支持变更检测
- ✅ 支持向量检索
- ✅ 支持知识图谱
- ✅ 支持长期记忆
- ✅ 修复 cite 验证 bug
- ✅ 修正输出路径（.qoder → wiki）

---

**Made with ❤️ by YQ**
