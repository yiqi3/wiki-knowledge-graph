# 指南 04：执行流程、多 Agent 分工、长期记忆与验证

> 本文件是 `wiki-knowledge` 技能的执行指南。

## 一、执行流程

### 1. 首次生成（用户说「生成 wiki / 知识卡片 / 知识中心」）

```
1. git rev-parse --show-toplevel → 定位仓库根
2. kb_scan_project → 获取文件列表
3. kb_check_changes → 建立基线快照
4. 阅读入口/配置/路由/README → 理解架构（见 guides/01-recon.md）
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

## 二、多 Agent 分工策略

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

## 三、长期记忆生成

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

## 四、验证清单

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

# 5. （可选）可视化抽查：启动 Web UI 确认产物可浏览（前台启动，用完 Ctrl+C 停）
# wiki web          # 在仓库根执行，浏览器开 http://127.0.0.1:9112/
```

---

## 五、人工编辑保护

```markdown
<!-- human-edited: start id="section-1" -->
## 人工维护的章节
这里的内容不会被自动覆盖。
<!-- human-edited: end -->
```