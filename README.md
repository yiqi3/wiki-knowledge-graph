# Repo Wiki

> 别名：**wiki** / **wiki 知识图谱**
> 本地知识中心生成器：自动沉淀项目知识 —— Repo Wiki 文档、知识卡片、长期记忆、混合检索与知识图谱。
> 灵感来源：Quest 知识引擎（独立实现，非商业化产品）。

## 项目简介

Repo Wiki 是一个运行在本地的 MCP 服务器。它扫描你的代码仓库，自动生成并持续维护一份**随代码生长的知识库**：

- **Repo Wiki 页面** —— 按主题组织的结构化技术文档（架构、模块、数据库设计等）
- **知识卡片** —— 从代码提炼的高密度知识单元，带 `source_files` 溯源，与源码双向关联
- **长期记忆** —— 项目级约定（PROJECT.md）与用户级偏好（GLOBAL.md）跨会话沉淀
- **知识图谱** —— 模块/类/函数之间的 import、extends、implements、uses 关系图
- **混合检索** —— 本地向量索引（无外部依赖），检索知识库与源码

核心思路：**图谱是索引，源码是事实**。知识库随代码变更增量更新，定位修改点、只更新受影响的内容。

## 核心能力

| 能力 | 说明 |
|------|------|
| 变更检测 | 快照比对源码变更，返回 `changed/added/removed` 及**受影响的知识产物**（反向映射） |
| 增量更新 | 检测到变更后只更新对应卡片/页面，不整库重建，知识库不发霉 |
| 知识卡片 | 高密度知识单元 + `source_files` 溯源 + 模块树索引 |
| 长期记忆 | 项目级最高权重、用户级兜底权重（检索时 PROJECT ×3 / GLOBAL ×0.2） |
| 知识图谱 | 从源码抽取实体与依赖关系，支持邻居展开查询 |
| 混合检索 | 本地 CJK 分词 + TF-IDF 余弦，无需外部服务 |
| 人工编辑保护 | `<!-- human-edited -->` 区块在重新生成时保留 |

## 快速开始

### 环境要求

- Node.js >= 22（使用内建 `node:sqlite`）
- Git >= 2.30

### 安装

```bash
git clone git@gitee.com:yiqirq/wiki-knowledge-graph.git
cd wiki-knowledge-graph
npm install
node server.mjs        # stdio 模式，供 MCP 客户端连接
```

远程 HTTP 模式（供以 remote URL 连接）：

```bash
WIKI_MCP_PORT=9112 node server.mjs    # 全地址监听 0.0.0.0:9112（本机/局域网均可访问：/mcp 为 MCP endpoint，/ 为可视化 Web UI）
```

### MCP 客户端配置

```json
{
  "mcpServers": {
    "wiki": {
      "command": "node",
      "args": ["/path/to/wiki-knowledge-graph/server.mjs"]
    }
  }
}
```

### 可选环境变量

| 变量 | 默认值 | 说明 |
|------|--------|------|
| `WIKI_MCP_PORT` | — | 设置后启用 HTTP 模式并监听该端口 |
| `WIKI_WEB_TARGET` | 启动目录 | HTTP 模式下 `GET /` 可视化页面展示的仓库根（图谱/统计/文件列表） |
| `WIKI_MEMORY_DIR` | `~` 下 `wiki-memory` | 用户级记忆（GLOBAL.md）存放目录 |
| `WIKI_EMBED_MODEL` / `WIKI_EMBED_API_KEY` / `WIKI_EMBED_API_URL` / `WIKI_EMBED_API_MODEL` | — | 语义 embedding 接入（onnxruntime-node 模型路径 / OpenAI 兼容 API），缺省降级为哈希向量检索 |

## 命令行（CLI）

注册全局命令（在项目根执行一次）：

```bash
npm link
```

| 命令 | 说明 |
|------|------|
| `wiki web [--port <端口>] [--target <仓库根>]` | 前台启动 Web UI（全地址监听 `0.0.0.0`，缺省端口 9112）；启动前检查目标目录是否存在 `wiki/`，没有则拒绝并提示先 `kb_init` 生成知识库 |
| `wiki service install [--port <端口>] [--target <仓库根>]` | 注册 systemd 开机自启服务并立即启动（指向当前/指定项目，`Restart=always`，全地址监听）；`--target` 缺省为当前目录 |
| `wiki service uninstall` | 停止并移除开机自启服务 |
| `wiki service status` | 查看服务运行状态与日志位置 |

示例（在某个已生成知识库的项目目录里）：

```bash
wiki web                 # 前台启动，浏览器打开 http://127.0.0.1:9112/
wiki service install     # 注册开机自启（该项目），局域网 http://<本机IP>:9112/ 可访问
```

## MCP 工具清单

| 工具 | 说明 |
|------|------|
| `kb_stats` | 统计视图：知识库规模/索引状态/源码覆盖率 |
| `kb_init` | 一键初始化：检测知识库状态，不存在则提示生成流程，已存在则返回统计 |
| `kb_cleanup` | 知识清理：识别「引用源码已不存在」的空壳卡片/页面；dryRun 清单或归档到 `.meta/trash/` |
| `kb_scan_project` | 扫描源码结构树，供规划模块划分 |
| `kb_check_changes` | 检测源码变更，返回 `changed/added/removed` + `affected`（变更源码 → 受影响卡片/页面） |
| `kb_write_wiki` | 写入 Repo Wiki 页面（质量校验：字数/cite/mermaid/章节） |
| `kb_write_card` | 写入知识卡片（front matter + 密度校验） |
| `kb_write_module_yaml` | 写入模块元数据 `_module.yaml` |
| `kb_write_index_yaml` | 写入模块树索引 `_index.yaml` |
| `kb_memory_write` | 写入长期记忆，两条通道：**`edits` 精确修改**（只动命中的整行，未命中内容逐字节不动；`find` 必须唯一命中否则整批拒绝并返回候选行；原子写 + `.bak`）/ **topic+conclusion 简单写入**（按 `sources` 依据判过期：依据全消失 → 直接替换不留墓碑；依据仍在但已变/未声明哈希 → **拒写并返回 `NEEDS_REVIEW`** 交由调用方裁决；同结论重复写入幂等）。project 级同时写入 `wiki/memory/domains/<domain>.md` 分片 |
| `kb_memory_conflicts` | 列出疑似同类/矛盾的记忆条目（same-topic / similar-conclusion），带日期与依据，供智能体裁决；只报告不改文件 |
| `kb_memory_merge` | 把同主题（含 `drop` 点名的近义主题）多条记忆收成一条，并返回被覆盖的旧结论清单 |
| `kb_memory_read` | **分层**读取长期记忆：无 `query` → 目录（主题/日期/体量/摘要）；`query` → 命中条目；`query`+`topic` → 该节正文。`domain` 只读某域分片 |
| `kb_rollback` | 版本回滚：列出写入自动生成的 `.bak` 备份，或恢复指定文件的上一版 |
| `kb_read_knowledge` | 读取知识库某一页/某张卡的完整内容 |
| `kb_search` | 混合检索知识库与源码（scope 可限定 wiki/knowledge/memory/source；**`knowledge` 是 `wiki` 的别名，两者等价**；检索只读索引，**不会**自动刷新） |
| `kb_index` | 构建/重建向量索引与知识图谱（**写入类工具**自动增量刷新；检索不会刷新，新文件必须先经本工具或写入工具进索引） |
| `kb_graph_query` | 查询知识图谱（统计 / 节点邻居展开，邻居带行号） |

## 使用流程

### 首次初始化

```mermaid
flowchart TD
    A[kb_scan_project 扫描] --> B[kb_check_changes 建基线]
    B --> C{first?}
    C -->|是| D[理解架构，规划模块树]
    C -->|否| E[仅更新受影响产物]
    D --> F[生成知识卡片 / Repo Wiki 页面]
    F --> G[沉淀长期记忆]
    G --> H[kb_index 建索引]
```

### 增量更新

```mermaid
flowchart LR
    A[代码变更] --> B[kb_check_changes]
    B --> C[affected 反向映射定位受影响产物]
    C --> D[仅更新对应卡片/页面]
    D --> E[保护人工编辑区块]
```

## 目录结构

```
<repo>/
├── server.mjs            # MCP 服务入口（工具注册与分派）
├── lib/                  # 可导入模块：paths/ignore/snapshot/products/memory/memory-index/memory-expiry
├── graph.js              # 知识图谱构建与查询
├── vector.js             # 本地混合检索（CJK 分词 + TF-IDF + 记忆权重）
├── pipeline.js           # 索引维护编排（懒刷新/限频/重建）
├── skills/wiki-knowledge/# 技能文档（总纲 + guides/ 5 份）
└── wiki/                 # 生成的知识库
    ├── zh/content/       #   Repo Wiki 页面
    ├── knowledge/        #   知识卡片 + 模块索引
    ├── memory/           #   项目记忆 PROJECT.md（+ domains/ 域分片）
    ├── index/            #   向量索引 / 图谱数据库
    └── .meta/            #   变更检测快照
```

## 输出格式

### Repo Wiki 页面

```markdown
# 页面标题

<cite>
**本文引用的文件**
- [config.js](file://src/config.js)
</cite>

## 简介
...
## 核心组件
```mermaid
graph TB
    A[模块A] --> B[模块B]
```
## 结论
...
```

### 知识卡片

```markdown
---
kind: configuration_system
name: 配置系统
category: 核心架构
source_files:
  - src/config.js
---

# 配置系统
## 概述
...
## 关键位置（函数/行号）
| 函数 | 文件 | 行号 | 说明 |
```

### 长期记忆

```markdown
## 配置系统
- **结论**：本项目使用 YAML 配置，位于 src/config/
- **依据**：src/config/loader.js
```

### 人工编辑保护

```markdown
<!-- human-edited: start id="section-1" -->
## 人工维护的章节（重新生成时保留）
<!-- human-edited: end -->
```

## 灵感来源

- [Quest 知识引擎](https://docs.qoder.cn/user-guide/repo-wiki) —— 本项目最初受其知识中心概念启发，实现完全独立。

## 维护者

- YQ（Gitee: [yiqirq](https://gitee.com/yiqirq)）
