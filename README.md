# Repo Wiki

> 别名：**wiki** / **wiki 知识图谱**
> 本地 MCP 服务器：为代码仓库生成并维护「随代码生长」的知识库，供 AI 编码代理检索。
> 灵感来源：Quest 知识引擎（独立实现，非商业化产品）。

## 项目简介

Repo Wiki 是一个运行在**本地**的 MCP 服务器。它扫描代码仓库，生成并持续维护一份知识库：

- **Repo Wiki 页面** —— 按主题组织的结构化技术文档（架构、模块、设计）
- **知识卡片** —— 从代码提炼的高密度知识单元，带 `source_files` 溯源，与源码双向关联
- **长期记忆** —— 项目级约定（PROJECT.md）与用户级偏好（GLOBAL.md）跨会话沉淀
- **知识图谱** —— 模块/类/函数之间的 import、extends、implements、uses 关系图
- **混合检索** —— 词袋（TF-IDF/BM25/RRF）+ 语义向量，本地推理，无外部服务依赖

核心思路：**图谱是索引，源码是事实**。检索告诉你「去看哪里」，行号必须用 grep/read 回填确认。

## 核心能力

| 能力 | 说明 |
|------|------|
| 变更检测 | 快照比对源码变更，返回 `changed/added/removed` 及**受影响的知识产物**（反向映射） |
| 知识漂移检测 | 内置到 `kb_search`/`kb_prepare`：四种状态（未初始化/无基线/过期/有缺口）各给可执行动作 |
| 上下文分级 | 知识库够小就全量注入，否则走检索（阈值 = 上游窗口 × 30%，可配） |
| 增量更新 | 只更新受影响卡片/页面，不整库重建 |
| 长期记忆 | 分层读取；写入靠依据文件证据，不靠语义相似 |
| 知识图谱 | 多语言实体抽取（js/go/java/php/python），支持邻居展开 |
| 人工编辑保护 | `<!-- human-edited: start id="x" -->` … `<!-- human-edited: end -->` 区块在重新生成时保留 |

AI 的上下文有限，而项目知识分布在几百个文件里——全塞会超限，靠模型记忆会编造。
Repo Wiki 在中间提供一层可检索的索引，并**主动提示知识漂移**（代码改了、知识库过期了）。

## 快速开始

### 环境要求

- **Node.js >= 23.4**（使用内建 `node:sqlite`，该版本起无需 `--experimental-sqlite` 标志）
  - 22.5–23.3 也能跑，但要自己加 `--experimental-sqlite`；本项目未在 22.x 上验证过，不保证
  - **本项目实际验证过的只有 v24 / v26**，推荐直接用 Node 24 LTS 或更新版本
  - 说明：`package.json` 的 `engines` 写的是 `>=22`，那是「语法上能跑」的下限，
    与上面「已验证」不是一回事——低于 23.4 请按需自行加标志并自测
- Git >= 2.30

### 安装

```bash
git clone git@gitee.com:yiqirq/wiki-knowledge-graph.git
cd wiki-knowledge-graph
npm install          # 必须：node_modules 不入库
```

**语义模型不进仓库**（91MB，超过代码托管平台的单文件限制）。两种方式按需选：

```bash
npm run fetch-model   # 可选：预下载语义模型（约 91MB，走 hf-mirror 镜像）
```

- **不下载也能跑**：检索自动降级为纯词袋（TF-IDF/BM25），主流程不报错，只是同义词搜不到
- **下载了更准**：多一路语义通道，评测里 MRR 从 0.6 档提升到 0.767
- **不跑这条命令也会自动下载**：首次检索时 transformers.js 自己会拉（走镜像）。
  `fetch-model` 的价值是把下载提前到安装阶段——离线部署、CI、或想一次装好时用
- 模型缓存在 `.cache/hf`，可用 `WIKI_EMBED_CACHE` 改位置；离线部署时把这个目录一起拷过去
- **完全断网也能跑**：下载失败只打一行日志，检索降级为纯词袋，不抛错不中断

### 跑起来

```bash
# 方式一：stdio 模式，供 MCP 客户端直接拉起
node server.mjs

# 方式二：HTTP 模式（MCP JSON-RPC over HTTP）
WIKI_MCP_PORT=9112 node server.mjs
```

> 注意：本服务是 **MCP 服务器**，9112 端口说的是 MCP JSON-RPC 协议。
> Web UI 在 HTTP 模式下默认与 MCP 共用该端口（`GET /` 返回页面）；不需要时设 `WIKI_DISABLE_WEB=1` 关闭，也可用 `wiki web` 单独启动。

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

远程 HTTP 连接用 `http://127.0.0.1:9112/mcp`。

### DeepSeek Harness (DSH) 集成

本项目是**通用 MCP stdio 服务器**，不绑定任何客户端。DSH 通过官方桥接插件
`@deepseek-ai/dsh-mcp-client` 接入——它负责 spawn 子进程、走 stdio 讲 MCP 协议，
再把工具注册成 `mcp__<serverName>__<工具名>`。若用 bundle 方式分发，对应配置写在
bundle 的 `cordis.patch.yml` 的 `insert` 列表里：

```yaml
- insert:
    - id: wiki-knowledge-mcp
      name: "@deepseek-ai/dsh-mcp-client"
      config:
        serverName: wiki          # 工具名前缀 → mcp__wiki__kb_stats
        transport: stdio
        command: node
        args: [server.mjs]
        cwd: /root/wiki-knowledge-graph   # 必须：改成你自己的仓库根绝对路径
        failOnStartupError: false # 仓库缺失时不拖垮 DSH 启动
        reconnect:
          enabled: true
          initialDelayMs: 500
          maxDelayMs: 30000
          maxAttempts: 10
```

关键取值理由：

| 配置项 | 取值 | 理由 |
|--------|------|------|
| `failOnStartupError` | `false` | 仓库路径由用户自填，填错时只应让这个 server 不可用，不应导致整个 DSH profile 启动失败 |
| `cwd` | 仓库根**绝对路径** | `server.mjs` 依赖相对路径定位 `wiki/` 与 `.cache/`，cwd 落在别处会读错知识库 |
| `serverName` | `wiki` | 与上面「MCP 客户端配置」里的 `"wiki"` 键名保持一致，工具名统一为 `mcp__wiki__*` |

**验证是否接通**：安装后工具列表里应出现 19 个形如 `mcp__wiki__kb_stats` 的工具名。
调用一次 `mcp__wiki__kb_stats`，看到真实的库规模数字（页面数 / 卡片数 / 索引块数 / 覆盖率）
即为接通；返回报错或工具列表为空说明 `command` / `args` / `cwd` 有问题。

### 环境变量

| 变量 | 默认值 | 说明 |
|------|--------|------|
| `WIKI_MCP_PORT` | — | 设置后启用 HTTP 模式并监听该端口 |
| `WIKI_DISABLE_WEB` | — | 设为 `1` 关闭 Web UI（`wiki service install` 生成的常驻单元会带上） |
| `WIKI_WEB_PORT` / `WIKI_WEB_TARGET` | 未设置 / 启动目录 | Web UI 独立端口（不设则与 MCP 共用端口；`wiki web` 默认用 9113）与展示的仓库根 |
| `WIKI_MEMORY_DIR` | `/root/wiki-memory` | 用户级记忆（GLOBAL.md）目录 |
| `WIKI_CTX_LIMIT` | `120000` | 上游上下文窗口，决定全量注入阈值（×30%） |
| `WIKI_EMBED_HOST` / `_CACHE` / `_DIM` | `hf-mirror.com` / `.cache/hf` / `512` | 模型下载镜像、缓存目录、维度兜底（注意：transformers.js 不认 `HF_ENDPOINT`） |
| `WIKI_EMBED_MODEL` / `_API_KEY` / `_API_URL` / `_API_MODEL` | — | 可选通道：OpenAI 兼容 API；onnxruntime 本地模型分支目前是骨架（需自行接 tokenizer，否则 `embed()` 直接抛错） |
| `WIKI_WEB_ONLY` | — | 设为 `1` 时本进程只挂 Web UI（`wiki web` 检测到 MCP 端口被占时自动设置） |

语义通道全部不可用时**自动降级为纯词袋**，主流程不报错。

## 命令行（CLI）

`npm link` 后可全局调用 `wiki`：

| 命令 | 说明 |
|------|------|
| `wiki check [--json]` | 漂移检测。退出码：0=干净，1=有漂移，2=执行失败 |
| `wiki index [--incremental]` | 索引刷新。`--incremental` 只重建变更文件；变更数超过清单上限（50/类）时自动退回全量，并在 stderr 说明原因 |
| `wiki sync` | 检测→刷新索引→推进变更基线（git hook 调这个）。变更文件向 git 要，8ms；不是 git 仓库时退回 mtime 比对 |
| `wiki hook install\|uninstall\|status` | 安装/卸载 git hook（post-commit、post-merge）。**通常不用手动跑**：`kb_init` 与 `wiki sync`/`wiki index` 会自动装上 |
| `wiki web [--port N] [--web-port N] [--target 路径] [--open-port]` | 前台启动 Web UI。默认**只检查**防火墙并提示放行命令；`--open-port` 才用 sudo 自动放行 |
| `wiki service install\|uninstall\|status` | systemd 开机自启管理 |

**为什么需要 CLI**：MCP 是「客户端问了才答」的被动通道，无法主动发现代码变更。
代码变更的可靠信号源是 git，而 git hook 能调 CLI，不能发起 MCP 会话。

git hook 三条约束：不阻塞 git（失败只警告，退出码恒 0）、可卸载（带标记段落）、幂等（重复安装不叠加）。

## MCP 工具清单

19 个工具，按四个业务域拆分。

| 工具 | 说明 |
|------|------|
| `kb_stats` | 统计视图：知识库规模/索引状态/源码覆盖率 |
| `kb_init` | 初始化：检测状态，未建则提示生成流程 |
| `kb_scan_project` | 扫描源码结构树，供规划模块划分 |
| `kb_check_changes` | 检测变更，返回 `changed/added/removed` + `affected` |
| `kb_prepare` | **上下文供给主入口**：按任务返回产物路径 + 选中理由 + 缺口报告 |
| `kb_search` | 混合检索知识库与源码（只读索引，不自动刷新） |
| `kb_read_knowledge` | 读取某页/某卡完整内容 |
| `kb_index` | 构建/重建索引与图谱（写入类工具会自动增量刷新） |
| `kb_graph_query` | 图谱查询：统计 / 节点邻居展开 |
| `kb_write_wiki` | 写页面（质量校验：cite/mermaid/章节/字数） |
| `kb_write_card` | 写知识卡片（front matter + 密度校验） |
| `kb_write_module_yaml` / `kb_write_index_yaml` | 写模块元数据与模块树索引 |
| `kb_memory_read` | 分层读记忆：无 query→目录；query→命中；query+topic→正文 |
| `kb_memory_write` | 写记忆：`edits` 精确改行 / `topic+conclusion` 简单写（依据文件判过期） |
| `kb_memory_conflicts` | 列出疑似冲突的记忆，供裁决（只报告不改） |
| `kb_memory_merge` | 合并同主题多条记忆 |
| `kb_cleanup` | 清理引用已失效的空壳产物（dryRun 或归档） |
| `kb_rollback` | 回滚：列出/恢复 `.bak` 备份 |

## 使用流程

### 首次初始化

```mermaid
flowchart TD
    A[kb_scan_project 扫描] --> B[理解架构，规划模块树]
    B --> C[kb_write_index_yaml + _module.yaml]
    C --> D[kb_write_card / kb_write_wiki 生成产物]
    D --> E[沉淀长期记忆]
    E --> F[kb_index 建索引]
```

### 增量更新

```mermaid
flowchart LR
    A[代码变更] --> B[kb_check_changes]
    B --> C[affected 定位受影响产物]
    C --> D[仅更新对应卡片/页面]
    D --> E[保护人工编辑区块]
```

## 目录结构

```
<repo>/
├── server.mjs            # MCP 入口（工具注册与分派）
├── bin/                  # CLI：wiki.mjs + cli-commands / git-hook / net-utils
├── lib/                  # 可导入模块
│   ├── tools/            #   19 个工具，按 project/memory/search/admin 四域
│   ├── prepare/          #   kb_prepare 编排（候选发现/精炼/预算/gap/漂移）
│   ├── graph/            #   图谱抽取（多语言 extract/）
│   ├── vector-*.mjs      #   索引、检索、语义融合
│   └── paths.mjs         #   路径布局单一来源
├── vector.js / graph.js  # 检索与图谱的门面
├── embedding.js          # 语义 embedding 三通道探测
├── pipeline.js           # 索引维护编排（懒刷新/限频）
├── .cache/hf/            # 语义模型缓存（npm run fetch-model 下载，不入库）
└── wiki/                 # 生成的知识库
    ├── zh/content/       #   Repo Wiki 页面
    ├── knowledge/        #   知识卡片 + 模块索引
    ├── memory/           #   项目记忆（+ domains/ 域分片）
    ├── index/            #   向量索引 / 图谱库（派生物，不入库）
    └── .meta/            #   变更检测快照
```

## 质量验证

```bash
npm test        # 326 项
```

检索质量有量化基准（`test/retrieval-eval.test.mjs` + `test/fixtures/eval-queries.json`）：
12 条真实查询，两个指标——**hitRate**（召回）与 **MRR**（排序质量）。

当前实测：**hitRate 90.0%、MRR 0.767**（基线 0.9 / 0.7）。断言采用「不得低于基线」而非「必须全中」，
避免后人为通过测试而放宽基准。

> MRR 曾从 0.767 掉到 0.658 而没人发现：当时只盯着 hitRate 达标。根因是项目记忆权重
> 取 3.0，PROJECT.md 一长大就把知识卡片与源码顶到后面。现已降到 2.0 并加了单测钉住
> 「记忆仍优先于源码」。

> 评测文件自身（`test/fixtures/`）必须排除在索引之外。它含全部查询原文，
> 一旦入库就会「查什么它都排第一」，让指标假性升高或降低——指标失真比没有指标更危险。

## 已知局限

- **语义区分度有限**：bge-small 的余弦整体偏低（实测两两余弦中位数约 0.32、最高约 0.67），区分能力弱
- **块级索引已验证为负收益**（hitRate 80%→60%），已回退，不要重试除非先换更强模型
- **无文件 watcher**：服务不知道要盯哪些项目，主动更新只能靠 git hook 或客户端调用
- **图谱 calls 边未实现**：函数之间的调用关系（谁调谁）没有建，只有「文件定义了哪些函数」。
  需要跨文件追调用链时仍得用 grep
- **本项目自身覆盖率 81.8%**（分母已排除 `test/`）：未覆盖的主要是仓库根文档（README/AGENTS/IMPROVEMENTS）、
  `docs/` 下的历史审计报告、一次性迁移脚本、以及技能文档。这些多为「说明性文档」而非待建卡的知识缺口
- **覆盖率分母口径**：测试目录不计入分母。`check-kb-sync.sh` 本就不要求测试建卡，
  早先分母把测试算进去，「测试没建卡」被显示成「知识库缺 40%」，掩盖了真实缺口

## 输出格式示例

### Repo Wiki 页面（cite 必须是 `- file://` 或 `[名](file://)` 格式）

```markdown
# 页面标题

<cite>
- file://src/config.js
- file://src/loader.js
</cite>

## 简介
## 核心组件（需含至少 1 个 mermaid 图）
## 结论
```

### 知识卡片与长期记忆

```markdown
---
kind: card
name: 配置系统
category: 核心架构
scope: ["src/config/**"]
source_files: ["src/config.js"]
---
## 结论
...

## 配置系统          ← 记忆条目
- **结论**：本项目使用 YAML 配置，位于 src/config/
- **依据**：src/config/loader.js
```

## 灵感来源

- [Quest 知识引擎](https://docs.qoder.cn/user-guide/repo-wiki) —— 最初受其知识中心概念启发，实现完全独立。

## 仓库地址

- Gitee（主）：<https://gitee.com/yiqirq/wiki-knowledge-graph>
- GitHub（镜像）：<https://github.com/yiqi3/wiki-knowledge-graph>

两边内容一致。Gitee 为主仓，GitHub 是同步镜像。

## 维护者

- YQ（Gitee: [yiqirq](https://gitee.com/yiqirq) / GitHub: [yiqi3](https://github.com/yiqi3)）

## 开源协议

本项目采用 **GNU Affero 通用公共许可证 v3.0（AGPL-3.0-only）**，全文见 [LICENSE](LICENSE)。

选它的原因：这是一个**服务端软件**，而 AGPL 补上了 GPL 的漏洞——「把程序跑起来、让人通过网络用」也算分发。
如果只挂 GPL，别人可以直接把它部署成在线服务而不必公开任何修改；AGPL 要求这类服务同样开放源码。

对使用者的实际影响：

- **自己用、自己改、内部部署**：随便用，不需要公开
- **改了之后对外提供服务**（哪怕只是公司内网给别人用）：必须公开修改后的源码
- **在别的项目里引用本项目的代码**：那个项目也要按 AGPL 开源

不想要这些约束的话，可以联系维护者谈商业授权。

> 说明：`package.json` 里的 `private: true` 只控制「能否发布到 npm 公共仓库」，与授权无关，
> 保持原值不变。
