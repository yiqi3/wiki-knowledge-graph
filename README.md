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

### 第一次跑起来：完整例子

下面从零开始，一条命令接一条命令，直到**真的搜到一条知识**。每个输出都是真机实测
（Node v26.13.0 / Linux）；版本或网络不同时数字会略有出入，但流程一致。

**1. 克隆仓库**

```bash
git clone git@gitee.com:yiqirq/wiki-knowledge-graph.git
cd wiki-knowledge-graph
```

```
Cloning into 'wiki-knowledge-graph'...
done.
```

**2. 安装依赖**（node_modules 不入库，必须装）

```bash
npm install
```

```
added 151 packages, and changed 2 packages in 13s
```

**3.（可选）预下载语义模型** —— 不下载也能跑，检索自动降级为纯词袋

```bash
npm run fetch-model
```

```
[embedding] 跳过 onnxruntime-node：未设置 WIKI_EMBED_MODEL 模型路径
[embedding] 已接入 transformers.js：Xenova/bge-small-zh-v1.5
✓ 语义模型已就绪：transformers:Xenova/bge-small-zh-v1.5（dim=512）
```

**4. 在 MCP 客户端里注册服务**

配置见下文「MCP 客户端配置」。注册成功后，工具列表里应出现 19 个 `mcp__wiki__*` 工具；
看不到就先检查 `command` / `args` / `cwd` 三项（原因见「排错速查表」第一行）。

**5. 调 `kb_stats` 看统计**

刚 clone 下来的仓库，`wiki/` 内容（卡片/页面）随仓库走，但 **`wiki/index/` 是派生产物、不入库**，
所以统计里索引数是 0：

```json
{
  "ok": true,
  "wiki": { "pages": 1, "cards": 28, "memory": { "project": 8, "global": 1 } },
  "index": { "chunks": 0, "graph": { "nodes": 0, "edges": 0 } },
  "source": { "total": 119, "referenced": 99, "coverage": "83.2%" }
}
```

**6. 调 `kb_search` 搜一句话** —— 这一步会失败，而且是**预期内**的：

```text
检索失败[index_unavailable]: 索引不存在，请运行 kb_index 构建
```

原因：仓库里有知识产物，但索引还没建。补一次索引即可（MCP 里调 `kb_index` 并传
`confirm: true` 直接执行；或 `npm link` 后在命令行跑 `wiki index`）：

```json
{
  "vector": { "ok": true, "added": 215, "updated": 0, "removed": 0, "vectorized": 215 },
  "graph": { "nodes": 642 }
}
```

再搜就有结果了：

```json
{
  "ok": true,
  "total": 2,
  "hits": [
    { "path": "skills/wiki-knowledge/SKILL.md", "kind": "source", "score": 0.7356, "semantic": 0.6176 },
    { "path": "wiki/knowledge/zh/prepare/模块表与gap文案.md", "kind": "wiki", "score": 0.6425, "semantic": 0.4042 }
  ],
  "embedding": { "enabled": true, "provider": "local", "name": "transformers:Xenova/bge-small-zh-v1.5", "dim": 512 },
  "semantic": true
}
```

到这里「第一次跑起来」完成。

**最容易卡住的一步**：如果你接的是**从没建过知识库的普通项目**（不是本仓库），
`kb_search` 会返回「索引不存在」并附一句 **【知识库未建立】无任何知识产物**——
这时要记住：**`kb_index` 跑成功 ≠ 库里有内容**（它只索引源码、不产生知识），必须先建库。
先调 `kb_init` 看状态：

```json
{
  "status": "not_initialized",
  "message": "知识库不存在，请调用 kb_scan_project + kb_check_changes 建立基线，然后按 SKILL.md 流程生成。",
  "next_steps": [
    "1. kb_scan_project targetPath=<仓库根>",
    "2. kb_check_changes targetPath=<仓库根> (首次会建立基线快照)",
    "3. 通读 README、config、入口文件理解架构",
    "4. 按模块生成知识卡片 (kb_write_card + kb_write_module_yaml)",
    "5. 生成 Repo Wiki (kb_write_wiki)",
    "6. 生成 _index.yaml (kb_write_index_yaml)"
  ]
}
```

然后按「使用流程 → 首次初始化」一步步来：`kb_scan_project` → 理解架构、规划模块树 →
`kb_write_index_yaml` / `kb_write_module_yaml` → `kb_write_card` / `kb_write_wiki` → `kb_index`。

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

## 交给 AI 使用：操作手册

本仓库的定位就是「给 AI 编码代理供上下文」。要把代码库交给 AI 之前，把下面这段指令原样粘贴给它，
能避免它直接翻源码、反复检索、甚至把检索片段当结论编造：

> 你正在协助维护一个代码仓库，配套知识库由本地 MCP 服务「Repo Wiki」提供（工具前缀 `mcp__wiki__`）。请遵守：
>
> 1. **先 `kb_prepare`，后动手**：接到任务先调 `kb_prepare`（`targetPath` 填仓库根绝对路径，再给 `task` 或 `files`），
>    它按任务返回最相关的知识产物路径、选中理由与缺口报告；返回的产物用 `kb_read_knowledge` 按需读。
>    还需要补充细节时，才用 `kb_search` 补搜。不要一开始就翻源码。
> 2. **同一会话、同一主题只检索一次**：`kb_prepare` / `kb_search` 的结果在本会话内复用；
>    只有换关键词、换文件区域（即换了主题）才重新检索，别反复搜同一件事。
> 3. **检索结果是索引，不是事实**：检索返回的是「去哪看」，不是答案。行号必须用 `grep` / `read`
>    打开源码核对后回填，不要照抄检索片段当结论。
> 4. **未命中按三态处理，不凭空编造**：
>    - 提示「没有可用的知识库」→ 先调 `kb_init` 检测，按它给出的生成流程建库，再继续；
>    - 提示「未找到」或「未被任何知识产物引用」→ 库里有别的知识、只是没建这一条。先用 `grep` 到源码取证，
>      需要沉淀时再用 `kb_write_card` / `kb_write_wiki` 补卡；
>    - 源码里也搜不到 → 直接问使用者要答案，不许猜。
> 5. **写入类工具会改文件，动手前先说明**：`kb_write_*`、`kb_memory_*`、`kb_cleanup`、`kb_rollback`
>    都会改动仓库文件。调用前先用一句话说清要改什么、改哪里，得到确认再执行。

为什么要这么约：AI 的上下文窗口有限，`kb_prepare` 一次只喂最相关的部分（预算可调 `maxTokens` / `maxItems`）；
检索命中不代表结论成立，回填过行号的结论才算数；写卡、写记忆是对仓库的持久化写入，要可追溯、可回滚。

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

## Windows 用户

按真实 Windows 环境反馈适配过，本仓库在 Windows 上可直接使用，但有几个与 Linux/macOS 不同的注意点：

- **别用 `npm.ps1`**：PowerShell 默认禁止执行 `.ps1` 脚本，`npm` 命令在 PowerShell 里
  可能被解析成 `npm.ps1` 而报「无法加载文件」。改用 `npm.cmd`（或先 `Set-ExecutionPolicy`
  放开执行策略）。安装依赖与跑命令都走 `npm.cmd install` / `npm.cmd test`。
- **建符号链接要管理员权限或开发者模式**：Windows 默认不允许普通用户创建符号链接，否则报 `EPERM`。
  仓库只是「被读取」时不需要建链接；需要复现符号链接越界测试（`test/safe-path.test.mjs`）时，
  要么用管理员终端，要么在「设置 → 开发者选项」里打开开发者模式，要么由测试自身走 junction 分支
  （仓库已为 win32 做了免提权兼容，可正常跑）。
- **没有 POSIX 属主概念，属主类自测会跳过**：Windows 没有 `process.getuid`、`fs.chown` 也不生效，
  所以属主相关的自测在 win32 下 **skip 并写明理由**（如「Windows 无 POSIX 属主」）——这是**预期行为**，
  不是失败；在测试输出里看到 6 条 skip 属正常，别当成回归。
- **`npm test` 直接用**：测试命令已改成跨平台写法（`node --test "test/*.test.mjs"`，
  glob 交给 node 自行展开），Windows 下直接 `npm.cmd test` 即可，不会再报 Cannot find module。
- **旧版本注意 `E:\E:\` 路径**：旧版本在 Windows 下取语义模型缓存路径时，
  会把盘符拼成 `E:\E:\...` 导致模型加载失败、语义检索永久降级。此问题已修复；如果日志里出现 `E:\E:\`，
  说明版本过旧，**升级到包含该修复的版本**（改用 `fileURLToPath` 取路径）即可。
- **路径分隔符**：仓库内部统一用 `path.join` 处理路径，Windows 下会得到反斜杠；你在**环境配置**
  （如 `WIKI_MCP_PORT`、`WIKI_EMBED_CACHE` 等涉及路径的变量、MCP 客户端 `cwd`/命令行参数）里写路径时，
  用反斜杠或把整个路径用双引号包住，避免被 Shell 拆词。

## 排错速查表

每条「原因」都在本机验证过，不是猜测；按「现象 → 原因 → 怎么办」三列对照。

| 现象 | 原因 | 怎么办 |
|------|------|--------|
| 工具列表里看不到 `mcp__wiki__*` 工具 | MCP 客户端没连上服务，或服务启动即失败。最常见是三处配置错：`command` 不是 `node`、`args` 里 `server.mjs` 路径不对、**`cwd` 没指向仓库根**（服务靠相对路径找 `wiki/` 与 `.cache/`，cwd 错了会读到错误的知识库甚至报错） | 先对照「MCP 客户端配置」逐项检查；`cwd` 必须是仓库根**绝对路径**。再看客户端日志里有没有 spawn 失败。命令行手动验证服务能起：`cd <仓库根> && node server.mjs`，能看到 `Wiki Knowledge MCP Server running on stdio` 即正常 |
| `kb_search` 返回 `检索失败[index_unavailable]` | 索引文件不存在：**`wiki/index/` 是派生产物、不入库**，clone 或拷仓库时不会带上。仓库里已有知识产物（卡片/页面）但索引没建 | 调用 `kb_index`（传 `confirm: true` 直接执行；或 `wiki index`）。建完再搜。特别注意：**`kb_index` 跑成功 ≠ 库里有内容**，它只建索引不产生知识 |
| `kb_search` 返回 `【知识库未建立】无任何知识产物` | 这个仓库从没建过知识库，连卡片/页面都没有。"先 `kb_index`" 这里不是正确动作——索引建成功也是零命中 | 先调 `kb_init` 看状态（会返回 `not_initialized` 与 `next_steps`），按「使用流程 → 首次初始化」建库：`kb_scan_project` → 规划模块树 → `kb_write_index_yaml` / `kb_write_module_yaml` → `kb_write_card` / `kb_write_wiki` → `kb_index` |
| `kb_search` 返回 `ok:true` 但 `hits:[]` | 有索引但没有任何条目匹配。两种可能：库里本来就没内容（上面「未建立」的情况建了个空索引），或查询词与库内容毫无重叠；本仓库语料量小且是中文分字/二元组，生僻词容易搜空 | 换更常见的词再试；有语义模型时同义词能命中，没有模型就纯字面匹配。仍空就去「使用流程 → 首次初始化」确认库真的建了、有卡片 |
| 端口 9112 起不来 / 报 `EADDRINUSE` | 已有进程占用该端口（可能是另一个 wiki 实例，或别的东西占了 9112） | 先看谁在占：`ss -tlnp | grep 9112`；确认是旧实例就停掉它，或换端口启动：`WIKI_MCP_PORT=9123 node server.mjs`，客户端配置跟着改。**别直接改监听端口为 80**——80 通常属于既有站点（见仓库规则） |
| 语义模型下载失败 / 日志 `fetch failed` | transformers.js 从 `hf-mirror.com` 拉模型失败：网络不可达、被墙、或代理配置不对（注意它**不认** `HF_ENDPOINT`，要设 `WIKI_EMBED_HOST`） | 这是**可降级错误**：检索自动退回纯词袋，主流程不中断，只是同义词搜不到。修复：检查网络；离线部署时先用 `npm run fetch-model` 在有网机器下载，把 `.cache/hf` 一起拷过去（或设 `WIKI_EMBED_CACHE` 指到已有缓存目录） |
| `npm test` 报 `Cannot find module`（或 `Could not find ...test.mjs`） | 常见两种：① 依赖没装全（`node_modules` 缺失）——跑一次 `npm install`；② 老版本测试脚本用 shell glob（`node --test test/*.test.mjs`），Windows 的 cmd 不展开 glob 就报找不到文件 | 先 `npm install` 再跑；确认用的是一行跨平台写法 `node --test "test/*.test.mjs"`（glob 交给 node 展开）。npm 版本旧导致转义/引号行为不同时，升级 npm 或直接用 `node --test` + 引号 |
| 索引文件损坏或状态不一致 | `wiki/index/` 下的 `index.db` / `graph.db` 被手动改过、进程被杀在写库中途、或索引版本与代码不匹配 | 先只读校验：`kb_index` 传 `verify: true`（返回 `consistent` 与 `hint`）。不一致就全量重建：`kb_index` 传 `confirm: true`（或 `wiki index`，变更超上限会自动全量）。索引是派生物，删掉重建没有风险 |
| 日志里出现 `database is locked` | 两个进程同时写同一个 SQLite 库（如同时跑两个 `node server.mjs` 实例、或一个在索引时另一个也在写）；SQLite 单写者，互斥时后到者报 locked | 同一仓库只留一个服务实例：查 `ss -tlnp` 或按进程名找重复实例停掉。索引进行中会短暂持锁，稍后重试即可。真需要多实例就各自指向不同仓库（`cwd` 不同） |

> 有上面没列到的错？先看服务日志（stdio 模式的 stderr、或客户端日志），多数错误自带修复指引
> （索引不存在会提示「运行 `kb_index` 构建」，未建库会提示「按 SKILL.md 流程生成」）。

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
