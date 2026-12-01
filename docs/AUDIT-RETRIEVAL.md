# 检索系统专项审计报告

> 对应任务书「第三章 3.1 首先审计真实实现」12 问 + §6.3，以及委派说明中要求的附加审计项。
> 审计日期：2026-12-01　　审计对象：`vector.js` 及其 `lib/vector-*` 依赖链
> 数据来源：本机 `/root/yiqi-panel`（207 chunk / 54 卡片 / 11 页面）与 `/root/wiki-knowledge-graph` 实测
> 所有临时探针脚本已删除；文中每个数字都可在「复现方法」列指出的入口重跑。

---

## 1. 执行摘要

**当前不是向量检索。** 索引里存的是每个文件的**分词 JSON 数组**（`chunks.tokens`），
检索走的是**稀疏词袋 TF-IDF + 余弦**；全仓库**零处**调用 `embedder.embed()`，
`embedding.js` 的 `embed()` 自身就是 `throw`（`embedding.js:78-82`），
它只被用于往返回值里塞一个 `embedding.enabled=false` 状态字段（`vector.js:51-61/163`）。
「向量」这个词在 `README.md:15`、`lib/tools/schema-search.mjs:37`、`vector.js:1` 里都被用作营销词，与实现不符。

**召回率 53.8%（宽松口径）/ 46.2%（严格口径），且天花板由三件事钉死，不是靠调参能救的：**
① 一个文件 = 一个 chunk（`vector.js:88` 全文件 `tokenize`，实测 207 行 chunk 对应 207 个唯一 path）；
② 余弦相似度天然偏好短文档——实测 `corr(查询词项占比, 余弦分数) = 0.899`（n=186），
于是 50 token 的 `_module.yaml` 稳定压过 588 token 的正文；
③ 词袋零同义能力——`第三方登录.md` 全文 **0 次**出现「认证」，用「认证」查它排第 35。

**P1 的 L3-c/L4 两条向量检索通道已经 100% 静默失效**，根因是一个路径前缀错配：
chunk 的 path 是 `wiki/knowledge/zh/...`，Unit 的 path 是 `knowledge/zh/...`，
`units.find(x => x.path === h.path)`（`candidates-levels.mjs:32/51`）恒为 `undefined`，候选被 `continue` 丢弃。
实测：7 个查询、共 343 个 wiki chunk 命中，能映射到 Unit 的 **0 个**；把前缀补上后同批查询可映射 38 个。
P1 的召回能力**不来自向量检索，全部来自 L1/L2 的确定性通道**。

**embedding 结论：本机不值得接，也不建议在本阶段接。**
本地路线需要 `onnxruntime-node`（解包 **307,626,018 字节 ≈ 293 MB**，且 `@huggingface/transformers@4.3.2`
会连带 `sharp` + `onnxruntime-web` + `onnxruntime-node`）与 `bge-small-zh-v1.5`（`model.safetensors` **95,827,648 字节 ≈ 91 MB**），
而当前 chunk 有 **62.3% 超过 512 token**、最大 32,254 token，接 embedding 前**必须先重切块**（估算 207 → 922 块，放大 4.5 倍）。
API 路线每次检索都要把查询与全库重算/外发，违背本仓库「零外部依赖 + 本地」定位。
收益侧：`kb_prepare`（P1）已经用确定性通道把同批 GT 的召回做到 **11/13 = 84.6%**，
embedding 要改善的是这剩下的 2 条，投入产出比不成立。

**最该做的三件事都不是 embedding**：修 L3-c/L4 前缀 bug（一行级）、把 `_module.yaml/_index.yaml` 从检索语料里剔除、
把「一个文件一个 chunk」改成按 `##`/函数切块并返回片段行号。

---

## 2. 真实技术实现

### 2.1 调用链（含代码位置）

```
【索引写入】kb_index / autoRefresh
  lib/tools/search.mjs:42-51  kb_index → vectorEnsureFresh(targetPath, { force: true })   ← 全量
  lib/tools/context.mjs:22-24 autoRefresh → pipeline.refresh
  pipeline.js:14              refresh → vector.ensureFresh(targetPath, { force })
        │
        ▼
  vector.js:65  ensureFresh(targetPath, { force })
    ├─ vector.js:67   embeddingStatus() → getEmbedder()      ← 只取状态，不参与写入
    ├─ vector.js:70   openDbForWrite(dbPath)                 → lib/vector-db.mjs:21
    │                   ├─ CREATE TABLE chunks(id,path,kind,mtime,tokens)   :24-33
    │                   ├─ DELETE 重复 path                                  :35
    │                   └─ CREATE UNIQUE INDEX idx_chunks_path_uniq          :36
    ├─ vector.js:71   collectFiles(targetPath)               → lib/vector-collect.mjs:36
    │                   ├─ wiki/**（排除 memory/index/.meta）  :71
    │                   ├─ wiki/memory/**                     :73
    │                   ├─ ~/wiki-memory/**（全局记忆）        :75
    │                   └─ ./**（源码）                        :76
    ├─ vector.js:85   mtime 差 < 1s → 跳过（增量粗筛）
    ├─ vector.js:88   tokens = tokenize(text.slice(0, 60000))  ← 一文件一 chunk，硬截断
    ├─ vector.js:89   batch.push([rel, kind, mtime, JSON.stringify(tokens)])
    ├─ vector.js:92-94 磁盘已消失的 path → DELETE
    └─ vector.js:95-97 BEGIN → INSERT OR REPLACE × N → COMMIT

【检索】kb_search / L3-c / L4
  lib/tools/search.mjs:25-40  kb_search → vectorSearch(targetPath, query, {topN, kind})
        │                     scope→kind 映射见 :28-31（knowledge 也走 wiki）
        ▼
  vector.js:162 search()
    ├─ vector.js:163  embeddingStatus() → getEmbedder()      ← 只取状态，不参与打分
    ├─ vector.js:164  openDbReadOnly(indexPath)              → lib/vector-db.mjs:44
    │                   ├─ statSync / accessSync 前置判存在与可读  :47-56
    │                   ├─ new DatabaseSync(path,{readOnly:true}) :63（驼峰，小写静默失效）
    │                   └─ schemaMismatch(PRAGMA table_info)      :85-94
    ├─ vector.js:170-172 SELECT path,kind,tokens FROM chunks [WHERE kind=?]
    ├─ vector.js:180  rankRows(rows, query)
    │                   ├─ :111 termFreq(tokenize(query))         → lib/vector-text.mjs:18/32
    │                   ├─ :120-130 全库遍历：统计 df + 只保留「与查询共享≥1词项」的候选
    │                   ├─ :133 idf(t) = ln((N+1)/(df+1)) + 1
    │                   ├─ :135-137 查询向量加权与归一化
    │                   ├─ :142-153 候选余弦：dot/(‖d‖·‖q‖)
    │                   └─ :152 × memWeight(path)  （PROJECT.md ×3 / GLOBAL.md ×0.2）
    └─ vector.js:182-183 slice(0,topN) → [{path, kind, score}]  ← 无行号、无片段、无正文
```

### 2.2 关键事实与证据

| 事实 | 证据 |
|---|---|
| `chunks` 存的是 token JSON 数组，不是向量 | 实测 schema `CREATE TABLE chunks(id,path,kind,mtime,tokens TEXT)`；样本 `["面","板","面板","核","心框","框架",…]` |
| 一文件一 chunk | 实测 207 行 chunk ↔ 207 个唯一 path，`COUNT(*) = COUNT(DISTINCT path)` |
| 切块 = 全文件 + 硬截断 | `vector.js:88` `tokenize(text.slice(0, 60000))` |
| 打分 = 稀疏 TF-IDF 余弦 | `vector.js:133/142-152` |
| 分词 = CJK 单字+二元组 + ASCII 词 | `lib/vector-text.mjs:18-29` |
| 索引里**没有**向量列、没有模型名、没有维度 | `PRAGMA table_info(chunks)` 只有 5 列；`sqlite_master` 只有 2 个 path 索引 |
| embedding 从不参与打分 | 全仓库 grep `\.embed(` → **0 处调用**；`embedding.js:78-82` `embed()` 直接 throw |
| embedding 只做状态上报 | `vector.js:51-61` 返回 `{enabled, provider, name, dim}`；`:67` 与 `:163` 只把它塞进返回值 |
| `fnv1a` 是死代码 | 全仓库 grep `fnv1a` → 仅 `lib/vector-text.mjs:9` 一处**定义**，零调用；`git log -S fnv1a` 显示它从初始提交起就只被搬来搬去 |
| 知识图谱不参与检索 | `lib/tools/search.mjs:6` 只 import `buildGraph/queryGraph` 供 `kb_index/kb_graph_query` 用；`lib/prepare/*.mjs` grep `graph` → 0 命中 |

### 2.3 一次检索的真实数据规模（`/root/yiqi-panel`）

```
chunks: 207  {"wiki":78, "memory":2, "source":127}
索引内 token 总量: 324,487
知识产物: 54 卡片 + 11 页面 + 1 记忆 = 66 个 Unit，合计 30,705 token（最大单篇 1,392）
chunk 长度分布: min 50 / p25 390 / 中位 645 / p75 1333 / p95 4648 / max 32,254
超过 512 token 的 chunk: 129 / 207 = 62.3%   超过 8000: 6
单次 kb_search 延迟: 173~200 ms
```

> 口径说明：`docs/诊断规则库.md` 的 `tokens` 字段 JSON 字符串长度是 **156,602 字符**，
> 但 token **个数**是 **32,254**（去重后 7,469）。此前文档里出现的「156602 tokens」是字符串长度误读，本报告一律用 token 个数。

---

## 3. 任务书 3.1 的 12 个问题逐条回答

### Q1 是否真正调用 embedding 模型？

**没有。**

- 全仓库 `grep -rn '\.embed(' --include=*.js --include=*.mjs`（排除 `async embed` 定义）→ **0 处调用点**。
- `embedding.js:172-185` 的 `getEmbedder()` 只有 `vector.js:53` 一个调用者，而它的返回值在 `vector.js:56`
  只被读 `provider/name/dim` 三个字段，`embed` 方法从未被取出。
- 实测运行：`getEmbedder() → null`，日志四行降级（见任务书提供的实测输出，本轮复现一致）。

### Q2 embedding 在什么位置生成？

**没有任何位置生成 embedding。** 三条候选路径全部停在「探测」阶段：

| 路径 | 代码位置 | 实际状态 |
|---|---|---|
| onnxruntime-node | `embedding.js:41-88` | 无 `WIKI_EMBED_MODEL` → 跳过（`:44-47`）；即使设了，`:78-82` 的 `embed()` 是 `throw` 骨架 |
| @huggingface/transformers | `embedding.js:91-121` | 包未安装 → `ERR_MODULE_NOT_FOUND`（`:96-99`） |
| OpenAI 兼容 API | `embedding.js:124-150` | 无 Key → 跳过（`:125-129`） |

唯一「真能跑」的是第三条（`embed()` 体在 `:137-149` 是真实现），但它需要外部 API Key，且**当前无人调用**。

### Q3 使用的模型是什么？

**没有模型。** 索引里没有任何模型标识字段（`PRAGMA table_info(chunks)` = id/path/kind/mtime/tokens）。
`embedding.js` 里的模型名全部是**未被执行的默认值**：`Xenova/bge-small-zh-v1.5`（`:100`）、`text-embedding-3-small`（`:131`）、
维度兜底 512 / 1536（`:61/108/136`）。它们只出现在 `name` 字符串里，不参与任何计算。

### Q4 向量是否持久化？

**没有向量可持久化。** 持久化的是 `JSON.stringify(tokens)`（`vector.js:89`），即词项列表：

```sql
-- 实测 /root/yiqi-panel/wiki/index/vector/v5/index.db
CREATE TABLE chunks(id INTEGER PRIMARY KEY, path TEXT NOT NULL, kind TEXT NOT NULL,
                    mtime REAL NOT NULL, tokens TEXT NOT NULL)
-- 样本 tokens 前缀
["面","板","面板","核","心","框","架","与","核心","心框","框架","架与",…]
```

没有 `vector`/`embedding`/`dim`/`model` 列。索引库 2.65 MB 里装的是**文本**，不是浮点数组。

### Q5 查询时是否真的进行向量相似度计算？

**做的是余弦，但对象是稀疏词频向量，不是 embedding 向量。**

- `vector.js:111` 查询侧：`termFreq(tokenize(query))` → `Map<词项, 词频>`
- `vector.js:122-123` 文档侧：`JSON.parse(r.tokens)` → `termFreq` → `Map<词项, 词频>`
- `vector.js:142-152` 余弦：`dot / (sqrt(dNorm2) * qNorm)`，权重 `tf * idf`

这是标准的**稀疏词袋余弦**。文档向量长度 = 该文件不同词项数（实测 p95 = 4648，最大 32,254 维），
而不是 embedding 的 512/768/1536 维稠密向量。**数学形式是余弦，语义来源是字面匹配。**

### Q6 是否只是使用 TF-IDF、词袋或余弦相似度，却在名称上称为向量检索？

**是。这是一个确凿的命名与实现不符。**

| 出现位置 | 原文 | 实际 |
|---|---|---|
| `README.md:15` | 「本地向量索引（无外部依赖）」 | 索引是 token 列表 |
| `README.md:28` | 「混合检索 | 本地 CJK 分词 + TF-IDF 余弦」 | 这一行是**准确**的 |
| `lib/tools/schema-search.mjs:37` | 「**混合检索**知识库与源码」 | 只有一路检索器，没有「混合」 |
| `vector.js:1` | 「本地混合检索：CJK 单字/二元组 + ASCII 词，TF-IDF 权重，余弦相似度」 | 这一行是**准确**的 |
| `vector.js:2` | 「索引存放于 …v5/index.db」 | 目录名 `vector` 暗示向量 |
| `lib/vector-text.mjs:8` | 「FNV-1a 哈希：保留给哈希向量特征（当前主流程用 TF-IDF，未参与打分）」 | **从未接入过**，是死代码 |

结论：**文件头注释是诚实的，README 与工具描述是夸大的，`fnv1a` 与目录名 `vector/` 是误导源。**
尤其 `fnv1a` + 「哈希向量」的措辞会让人以为系统曾做过哈希向量检索——**从来没有**。

### Q7 中文语义检索效果如何？

**字面命中尚可，语义（同义/近义）完全失效。** 详见 §4.2 的三组对照实验。核心数据：

| 查询 | 目标文档 | 排名 | 目标文档含该词次数 |
|---|---|---|---|
| 认证 | `核心功能模块/第三方登录.md` | **35 / 140** | **0 次** |
| 认证 | `横切主题/第三方登录接入.md` | **74 / 140** | 0 次 |
| 登录 鉴权 | `横切主题/错误处理与日志.md` | 82 / 140 | 1 次（「录」单字） |
| 移除 | `文件管理/概述.md` | 11 / 186 | — |
| 删除 | `文件管理/概述.md` | **3 / 186** | — |

「删除」排第 3，「移除」排第 11——同一份文档、同一个语义，只因用词不同差 8 位。
「认证」与「登录」零共同字、零共同二元组，在词袋里就是正交向量，**这是模型性质决定的，不是参数问题**。

### Q8 是否支持精确文件名、函数名、符号名和配置项？

**基本不支持，而且精确路径查询是最坏的情况之一。**

| 查询 | 期望 | 实测 |
|---|---|---|
| `internal/filemgr/path.go` | 该文件排第 1 | **排第 98 / 174**，top1 是 `文件管理/_module.yaml`（0.7484） |
| `internal/api/auth.go` | 该文件排第 1 | **排第 120 / 168** |
| `path.go` | 该文件在榜 | **未入榜** |
| `LoadServerCfg` | `internal/config/config.go` 第 1 | 第 4（0.0212），top1 是 `配置系统/概述.md` |
| `pbkdf2SHA256` | `internal/config/config.go` 第 1 | 唯一命中，但分数仅 0.0363 |
| `writeAtomic` | `internal/filemgr/write.go` 第 1 | 第 1（0.113），可用 |
| `LOAD_SERVER_CFG`（全大写+下划线） | 应命中 | **total = 0** |
| `rp_session`（配置项名） | `internal/api/auth.go` 靠前 | top1 是 `memory/PROJECT.md`（0.1293），源码不在 top5 |

根因有两层：
1. **路径被当作普通文本切词**：`internal/filemgr/path.go` 被切成 `internal / filemgr / path / go` 等词，
   而 `_module.yaml` 里 `scope: internal/filemgr/` + `source_files` 把同样这些词密集重复，反而得分最高。
   **元数据文件在「按路径查」这个场景下天然优于正文**，这是结构性的。
2. **大小写与下划线被破坏**：`tokenize` 先 `toLowerCase()`（`vector-text.mjs:19`），
   再按 `[a-z0-9_]{2,}` 取词（`:26`）。`LOAD_SERVER_CFG` 归一后是 `load_server_cfg`，
   而文档里是 `LoadServerCfg`（无下划线），两者不相等 → 零命中。**同一标识符的三种常见写法互不通用。**

### Q9 知识卡片与 Wiki 页面是否都能被检索？

**都能进索引，但两条路径的权重完全不对等，且卡片存在「双份」问题。**

- 都在 `kind=wiki`：`collectFiles` 的 `add(path.join("wiki"), "wiki", …)`（`vector-collect.mjs:71`）同时收
  `wiki/knowledge/**`（卡片）与 `wiki/zh/content/**`（页面）。实测 78 个 wiki chunk。
- `kb_search` 的 `scope` 参数（`lib/tools/search.mjs:28-31`）把 `knowledge` 映射成 `wiki`，
  与 `wiki` **完全等价**（实测两者 `total` 都是 51、top1 都是 `配置系统/_module.yaml`）——
  schema 声明了 5 个 scope（`schema-search.mjs:44`），实际只有 3 种行为（all / wiki≡knowledge / memory / source）。
- 10 个真实查询的 top5 共 50 个 wiki 名额：**卡片 33（66%）、页面 17（34%）**，卡片占优。
- 但 `kb_prepare` 的 `dedupeByTopic`（`lib/prepare/index.mjs:20-36`）会按 basename 去重，
  「安全设计」同时有卡片版与页面版，只留卡片——**这是 P1 的正确处理，`kb_search` 没有**。

### Q10 文档如何切块？

**不切块。一个文件 = 一个 chunk，且超过 60,000 字符直接截断。**

```js
// vector.js:88
const tokens = tokenize(text.slice(0, 60000));
```

实测后果：
- `docs/诊断规则库.md`（54,123 字符 / 32,254 token）→ **1 条索引记录**，无片段、无行号。
- 本仓库 `docs/P1-DESIGN.md`（65,032 字符）→ 被截掉 **7.7%**（3,454 token 永久丢失，检索永远看不到）。
- `yiqi-panel` 有 3 个文件超过 60,000 字符（`诊断规则库.md` 91,377 字节、`SECURITY_DESIGN.md` 84,790、
  `02-核心页面详细设计.md` 74,537），字符数恰好都低于 60,000，本轮**未被截断**——但这是巧合，不是设计。

### Q11 检索结果能否保留来源路径、片段位置和上下文？

**只有路径、kind、score 三个字段，没有片段位置，没有上下文。**

```json
// 实测 kb_search 返回（vector.js:182）
{"ok":true,"total":151,"hits":[
  {"path":"wiki/knowledge/zh/配置系统/概述.md","kind":"wiki","score":0.0811},
  {"path":"wiki/knowledge/zh/配置系统/_module.yaml","kind":"wiki","score":0.0801}
],"embedding":{"enabled":false,"reason":"未检测到可用 embedding，保持哈希向量检索"}}
```

- 无 `line` / `startLine` / `endLine` / `snippet` / `heading` 字段。
- 调用方（agent）拿到 path 后必须 `read` **整个文件**。实测一次 top5 + 全读的代价：
  「配置加载」7,518 token（其中 `internal/config/config.go` 独占 6,415）、
  「定时任务 调度」4,448 token、「登录 鉴权」4,524 token。
  **上下文体量与「命中文件多大」线性相关**，而命中文件大小随项目年龄单调增长。
- `total` 字段的语义是「与查询共享≥1 词项的候选数」（`vector.js:183` 的 `scored.length`），
  不是「库里有多少文档」。151 这个数字容易被误读成「命中了 151 篇」。

### Q12 embedding 模型升级后如何重新生成索引？

**当前不存在这个问题，因为不存在 embedding；而且索引层也**没有**任何版本/迁移机制。**

- 目录版本号 `v5` 是**硬编码常量**（`vector.js:22-23`），没有版本协商、没有迁移代码。
  全仓库 grep `migrat` / `schema_version`（`wiki/index` 相关）→ 0 处。
- 唯一的兼容性检查是 `schemaMismatch`（`lib/vector-db.mjs:85-94`）：
  它只判断 `chunks` 是否存在、5 个必需列是否齐全。**加一列向量、换一个模型维度，它都不会报警**。
- 唯一的「重建」是 `kb_index` 的 `force: true`（`lib/tools/search.mjs:47`），
  或 `pipeline.rebuild`（`pipeline.js:29`），两者都是**全量重算**。
- 若将来接 embedding，需要新增：`model_name`/`dim`/`chunker_version` 落库 + 不匹配即失效 + 后台重嵌入。
  **这些现在一行都没有。**

---

## 4. 召回率实测数据

### 4.1 Ground truth 与两种口径

人工标注（判定标准：该文档主体讲的就是查询所指的事，agent 读到它能回答该问题），只算知识产物：

| 查询 | GT 文档 |
|---|---|
| 配置加载 | 配置系统/概述、配置系统/架构设计、横切主题/安全设计、横切主题/错误处理与日志（4） |
| 登录 鉴权 | 核心功能模块/第三方登录、横切主题/第三方登录接入、横切主题/错误处理与日志（3） |
| 文件上传 安全 | 文件管理/概述、横切主题/安全设计、横切主题/错误处理与日志（3） |
| 定时任务 调度 | 定时任务/概述、定时任务/架构设计、横切主题/错误处理与日志（3） |

**两种口径**（差异只在「文件上传 安全」这一条——安全设计有卡片版与页面版）：

| 口径 | 判定 | @5 | @10 | @20 |
|---|---|---|---|---|
| 严格 | 只认 GT 里点名的那个文件 | **6/13 = 46.2%** | 7/13 = 53.8% | 8/13 = 61.5% |
| 宽松 | 同主题的卡片版或页面版任一命中即算 | **7/13 = 53.8%** | 7/13 = 53.8% | 8/13 = 61.5% |

> 委派说明里的 53.8% 是**宽松口径**；严格口径是 46.2%。两者都在本报告保留，不混用。

### 4.2 漏掉的 6 条，排名与原因

| 查询 | 漏掉的 GT | 全库排名 | 分数 | 直接原因 |
|---|---|---|---|---|
| 配置加载 | 配置系统/架构设计 | 46 / 151 | 0.0266 | 正文用词与查询重叠少，被短文档挤掉 |
| 配置加载 | 横切主题/安全设计 | 44 / 151 | 0.0289 | 只共享「配/置/配置」3 个词项 |
| 配置加载 | 横切主题/错误处理与日志 | 28 / 151 | 0.0346 | 同上 |
| 登录 鉴权 | 横切主题/错误处理与日志 | 82 / 140 | 0.0067 | 只共享「录」1 个单字 |
| 文件上传 安全 | 横切主题/错误处理与日志 | 45 / 184 | 0.0379 | 共享「文/件/传/文件」4 词项但文档长 |
| 定时任务 调度 | 横切主题/错误处理与日志 | 20 / 186 | 0.0767 | 共享 5 词项，排第 20 |

**注意：这 6 条全部「词项有重叠但排名靠后」，不是「零重叠」。**
说明它们不是语义鸿沟问题，而是**排序函数的结构性偏置**——见 §4.3。

### 4.3 决定性根因：余弦对短文档的系统性偏置

同一查询「定时任务 调度」，按查询词项在文档内的占比排序：

| 文档 | token 长度 | 含查询词项占比 | 余弦分数 |
|---|---|---|---|
| `定时任务/_module.yaml` | **50** | **34.0%** | **0.2238**（第 1） |
| `定时任务/概述.md` | 588 | 11.2% | 0.1958 |
| `internal/sched/sched.go` | 3160 | 10.3% | 0.1925 |
| `定时任务/架构设计.md` | 420 | 10.2% | 0.1670 |
| `定时任务/技术栈.md` | 178 | 14.6% | 0.1641 |

对全部 186 个候选算相关系数：

```
corr(查询词项占比, 余弦分数) = 0.899   (n = 186)
```

**余弦分数 90% 由「查询词项占文档长度的比例」决定。**
这解释了全部现象：

- `_module.yaml`（50 token）为什么稳定排第一：它只有模块名 + 路径 + scope，
  查询词「定时任务」「调度」在里面占比 34%，而正文 588 token 只有 11.2%。
- 大文件为什么"对任何查询都有微弱相关度"：长文档里几乎每个常用二元组都出现过，
  但分母（`‖d‖`）也大，所以分数低而不为零，于是稳定占掉第 4~5 名。
- 为什么提高 topN 也救不了：漏掉的 GT 排在 20~82 位，**不是 k 太小，是排序错**。

### 4.4 同义词对照实验

| 查询 | top1 | 说明 |
|---|---|---|
| 登录 | `memory/PROJECT.md` 0.712（×3 记忆权重后） | 字面命中 |
| 认证 | `memory/PROJECT.md` 0.2755；`RCON协议/架构设计` 0.1271 | 「认证」在 RCON 语境指密码校验，与「登录」不是同一件事 |
| 删除 | `internal/filemgr/mutate.go` 0.1992 | 源码命中，可用 |
| 移除 | `cmd/panel/web/assets/views/instance_players.js` 0.1515 | 同一个「删除文件」语义，答案完全不同 |
| 上传 | `internal/filemgr/limits_test.go` 0.1667（**测试文件**） | 正文 `write.go` 排第 3 |
| 文件传输 | `文件管理/概述.md` 0.0681 | 分数被稀释到几乎无效 |

**同义词零命中，是词袋的定义性性质，不是实现 bug。**

### 4.5 查询长度的影响

| 查询 | 长度 | 候选数 | top1 | 分数 |
|---|---|---|---|---|
| 配置 | 2 | 136 | `配置系统/概述.md` | 0.2277 |
| 配置文件加载 | 6 | 188 | `数据存储/本地持久化.md` | 0.1077 |
| 配置文件是怎么加载的 | 10 | 194 | `docs/design/02-核心页面详细设计.md` | 0.0897 |
| 我想知道项目启动的时候配置文件是按什么顺序加载、失败了会怎样 | 30 | 203 | `docs/诊断规则库.md` | 0.1449 |

**规律：查询越长，top1 越可能是大文件，且分数越低。** 原因：
1. 长查询产生大量 CJK 二元组（30 字 → 约 60 个词项），其中大部分是「的是/怎么/什么」这类虚词，
   `tokenize` 没有任何停用词过滤（对比 `lib/prepare/candidates.mjs:26-30` 的 L3/L4 有 34 个停用词，两套词表不通用）。
2. 虚词二元组在**大文件里几乎必然出现**，于是大文件的 `dot` 被虚词撑高。
3. 大文件的分母大，但虚词贡献的 `dot` 增长快于分母，净效果是长文档上浮。

这就是「自然语言问句查不出东西、反而把最大最泛的文件顶到第一」的机制。

### 4.6 为什么 53.8% 是这个实现的天花板

三条硬约束，各自都能独立把召回钉死：

1. **文件级切块**：一个 32,254 token 的文件只有 1 个向量，任何"文件里某一节相关"的查询都会被整篇平均掉。
2. **余弦的短文档偏置**（§4.3，corr=0.899）：只要库里有 50 token 的元数据文件，它就稳定压过正文。
3. **零同义能力**：查询词与知识库用词不一致就彻底失效，与库大小、k 值、阈值全部无关。

**验证「切块能不能救」**：把 65 个知识产物按 `##` 小节切成 212 块、同权重、只取每篇最高分块后取 top5，
召回 **6/13 = 46.2%**，与文件级（46.2%）持平。**光切块不修排序，没有收益。**
这说明第 2、3 条约束才是主因，切块是必要条件但不充分。

**验证「重排能不能救」**：在现有分数上剔除 `.yaml`、同模块限 2 篇、再取 top5 → 召回仍是 **7/13 = 53.8%**。
漏掉的 GT 排在 20~82 位，**任何只重排 top-K 的后处理都救不了它们**。

### 4.7 元数据污染：`_module.yaml` / `_index.yaml`

12 个真实查询 × top5 = 60 个名额，构成：

| 类型 | 名额 | 占比 |
|---|---|---|
| wiki（卡片+页面） | 34 | 56.7% |
| source（源码） | 15 | 25.0% |
| memory | 4 | 6.7% |
| **yaml 元数据（`_module.yaml`/`_index.yaml`）** | **7** | **11.7%** |

实测 `_module.yaml` 拿第一的具体例子：
- 「配置加载」→ `配置系统/_module.yaml` 0.0801（第 2）
- 「定时任务 调度」→ `定时任务/_module.yaml` 0.2238（**第 1**）
- 「internal/filemgr/path.go」→ `文件管理/_module.yaml` 0.7484（**第 1**）

**根因**：`lib/vector-collect.mjs:13-16` 的 `TEXT_EXT` 含 `yaml`/`yml`，`:71` 把整个 `wiki/**` 收进索引，
于是 `wiki/knowledge/zh/*/_module.yaml` 与 `_index.yaml`（共 13 个文件）以 `kind=wiki` 身份混进了知识层。
这些文件的 token 数只有 50~910，且内容就是**模块名 + 路径 + scope + depends_on**——
恰好是查询词最密集的地方。结合 §4.3 的短文档偏置，它们必然排前。

**这不是"排序不好"，是"非知识内容被当成知识"。**
P1 的 `loadUnits`（`lib/prepare/units.mjs:86-177`）只加载 `.md`，实测 66 个 Unit 里 **0 个 yaml**——
**P1 天然免疫这个污染，`kb_search` 没有。**

---

## 5. 已知缺陷清单（按严重程度排序）

### P0 —— 影响正确性，必须修

**P0-1　P1 的 L3-c / L4 两条向量检索通道 100% 静默失效（路径前缀错配）**

- 位置：`lib/prepare/candidates-levels.mjs:32` 与 `:51` 的 `units.find((x) => x.path === h.path)`
- 事实：chunk path 形如 `wiki/knowledge/zh/配置系统/概述.md`（`vector-collect.mjs:65` `rel = path.join(dir, f)`，dir=`"wiki"`）；
  Unit path 形如 `knowledge/zh/配置系统/概述.md`（`units.mjs:107` `"knowledge/" + language + "/" + rel`，无 `wiki/` 前缀）。
  `find` 恒 `undefined` → `continue` → 候选被丢弃，`try/catch` 也吞掉了所有异常。
- 实测：7 个查询、共 343 个 wiki chunk 命中，**能映射到 Unit 的 0 个**。
  对照：把 `wiki/` 前缀补上后，同批查询 top10 里可映射 8~10 个。
- 影响：`kb_prepare` 的 `levelTrace` 里 L3-c/L4 的 `added` 恒为 0（实测 `[{"L3",0},{"L4",0}]`）。
  **P1 的召回全部来自 L1/L2 的确定性通道；向量检索在 P1 里贡献为零，而且没人发现。**
- 反证：用「标题绝不命中」的关键词单独跑 `runL3`，有索引与无索引两次结果**完全一致**（4/2/1 条），
  差值恒为 0 → L3-c 贡献为 0，那几条全部来自 L3-a 的标题匹配。

**P0-2　`kb_search` 的检索语料包含非知识内容（`_module.yaml`/`_index.yaml`），且它们稳定排前**

- 位置：`lib/vector-collect.mjs:13-16`（`TEXT_EXT` 含 yaml）+ `:71`（整个 `wiki/**` 入索引）
- 实测：12 查询 top5 里 yaml 占 7/60 名额（11.7%）；3 个查询的 **top1 就是 `_module.yaml`**。
- 影响：agent 读到模块元数据会误以为拿到了知识；同时挤掉真正的正文。

**P0-3　stdout 被 `console.log` 污染，违反 MCP stdio 的 JSON-RPC 通道约定**

- 位置：`embedding.js:45/53/68/85/97/104/118/127/132/162` 共 10 处 `console.log`；`vector.js:55` 1 处
- 实测（stdio 模式，模拟客户端发 `initialize` + `tools/call kb_search`）：
  ```
  [JSON-RPC]   {"result":{"protocolVersion":...}}
  [非协议污染!] [embedding] 跳过 onnxruntime-node：未设置 WIKI_EMBED_MODEL 模型路径
  [非协议污染!] [embedding] @huggingface/transformers 不可用（未安装）：ERR_MODULE_NOT_FOUND
  [非协议污染!] [embedding] 跳过 API：未设置 OPENAI_API_KEY / WIKI_EMBED_API_KEY
  [非协议污染!] [embedding] 未检测到可用 embedding（本地模型/API 均不可用），保持哈希向量检索
  [JSON-RPC]   {"result":{"content":[...]}}
  ```
- 影响：`server.mjs:105-107` 的 stdio 传输把 stdout 当协议通道，这 4 行是**协议违规**。
  本轮探针客户端容忍了（后续 JSON-RPC 仍能收到），但严格实现会直接报解析错误。
  HTTP 模式下无害（stdout 不是协议通道），所以问题只在 stdio 模式暴露。
  日志本该走 `console.error`（`server.mjs:107` 自己就是这么做的）。

### P1 —— 影响效果，应当修

**P1-1　一文件一 chunk + 60,000 字符硬截断**
- `vector.js:88`。实测：32,254 token 的 `诊断规则库.md` 只有 1 条索引；本仓库 `P1-DESIGN.md` 丢 7.7% 内容。
- 后果：无片段定位（Q11）、长文档语义被平均、超长文档尾部永久不可见。

**P1-2　`kb_search` 不刷新索引，与工具描述不符**
- 描述：`lib/tools/schema-search.mjs:51`「写入与搜索会自动增量刷新，一般无需手动调用」
- 实际：`lib/tools/search.mjs:25-40` 的 `kb_search` 分支**不调用任何 refresh**。
  `autoRefresh` 只在写入类工具里被调用（`project.mjs:67/83/94/112/128`、`memory.mjs:36/92/131`、`admin.mjs:37/55`）。
- 实测：向可写副本新增 `docs/FRESH-PROBE.md` 后立即 `search("斑马线")` → **未命中**；
  调 `ensureFresh` 后 → 该文件 **0.473 排第 1**。**搜索本身不会刷新索引。**

**P1-3　`scope` 参数与实现不一致**
- schema 声明 5 个值（`schema-search.mjs:44`：all/wiki/knowledge/memory/source），
  实现把 `knowledge` 与 `wiki` 合并（`lib/tools/search.mjs:28-31`）。实测两者 `total` 与 top1 完全相同。

**P1-4　记忆权重乘在余弦之后，破坏分数归一化**
- `vector.js:152`：`score = 余弦 × memWeight(path)`。`PROJECT.md` ×3 后分数可达 **0.712**，
  超出余弦的 [0,1] 值域，使分数不再可比较。实测「登录」top1 是 `PROJECT.md` 0.712（原始余弦约 0.237）。
  项目记忆 ×3 是**产品决策**（当前仓库约定优先），但它让 `score` 字段失去"相似度"语义。

**P1-5　`kb_index` 全量重算，浪费掉已具备的增量能力**
- 存储层已完全具备幂等与增量：`INSERT OR REPLACE`（`vector.js:78`）+ path 唯一索引（`vector-db.mjs:36`）
  + 去重（`:35`）+ mtime 粗筛（`vector.js:85`）+ 消失文件清理（`:92-94`）。
- 但入口 `kb_index` 写死 `force: true`（`lib/tools/search.mjs:47`），`pipeline.rebuild` 同样（`pipeline.js:29`）。
- 实测（可写副本）：增量无变更 **33 ms / 0 条写入**，`force=true` **261 ms / 188 条写入**，**7.9 倍**。
  变更文件、新增文件、删除文件三种情形增量全部正确（`updated:1` / `added:1` / `removed:1`）。
- **结论：增量索引的地基已经在存储层，缺的只是「入口只喂变更文件」这一层，实现成本很低。**

**P1-6　`fnv1a` 是死代码，且注释误导**
- `lib/vector-text.mjs:9-16`，全仓库零调用（`git log -S fnv1a` 显示从初始提交起就只有定义）。
- 注释写「保留给哈希向量特征」+ 目录名 `vector/`，会让人以为系统做过哈希向量检索——**从未接入过任何流程**。

### P2 —— 一致性/可维护性

**P2-1　`total` 字段语义误导**：`vector.js:183` 是「与查询共享≥1 词项的候选数」，不是文档总数。

**P2-2　两套分词器互不通用**：`vector-text.mjs:18` 的 `tokenize`（单字+二元组，无停用词）
vs `candidates.mjs:35-52` 的 `extractKeywords`（2~4 字滑窗 + 34 个停用词）。
`candidates.mjs:32-34` 的注释明确说「两套分词，用途不同，不合并」——理由成立，
但结果是：`kb_search` 用无停用词的那套，长问句被虚词淹没（§4.5）。

**P2-3　标识符大小写/下划线不归一**：`LOAD_SERVER_CFG` → `total=0`（`vector-text.mjs:19` 先 lower，
但文档里的 `LoadServerCfg` 没有下划线）。三种常见写法互不通用。

**P2-4　索引无版本/迁移机制**：`v5` 硬编码（`vector.js:22`），`schemaMismatch` 只查列名（`vector-db.mjs:85-94`），
换模型维度不会触发失效。

**P2-5　知识图谱与检索完全解耦**：`kb_search` 从不查 `graph.db`，图谱不参与排序。
（`lib/tools/search.mjs:6` 的 import 只服务 `kb_index/kb_graph_query`；`lib/prepare/*.mjs` 无 graph 引用。）

---

## 6. 混合检索设计建议（只设计，不实现）

### 6.1 现状盘点：P1 的 L1~L5 覆盖了什么

| 级别 | 实现位置 | 信号类型 | 实测有效性 |
|---|---|---|---|
| **L1** 已知文件路径 → `buildSourceMap` | `candidates.mjs:114-142` | **确定性** | 有效。给定正确源码文件时命中 6/13 = 46.2% |
| **L2** 已知模块 → `_index.yaml` 导航 | `candidates.mjs:146-198` | **确定性** | 有效。4 条 N1/N2/N4/N5 通道，模块名精确命中时 4/4 |
| **L3-a** 标题精确/包含匹配 | `candidates-levels.mjs:15-21` | 近确定 | 有效，且是 L3 的唯一实际贡献者 |
| **L3-c** TF-IDF（`kind=wiki`） | `candidates-levels.mjs:27-38` | 概率 | **失效**（P0-1 前缀 bug，贡献恒 0） |
| **L4** TF-IDF 放宽（top-20） | `candidates-levels.mjs:44-61` | 概率 | **失效**（同一 bug） |
| **L5** 候选领域兜底 | `candidates.mjs:220` → `candidate-domains.mjs` | 无 | 有效（空结果给领域地图） |

**关键发现：`kb_prepare` 的端到端召回 11/13 = 84.6%**（实测），远高于 `kb_search` 的 53.8%——
**而这 84.6% 完全来自 L1/L2/L3-a 的确定性通道**。这直接证明了：
在"知识产物"这个语料上，**确定性信号 > 词法相似度**，而 embedding 要竞争的只是剩下 2 条。

### 6.2 缺什么（按缺口大小排序）

| 缺口 | 现状 | 为什么重要 |
|---|---|---|
| **精确文本 / 符号 / 配置项检索** | 无。路径查询排 98 位，`LOAD_SERVER_CFG` 零命中 | 代码场景最常用的是「搜这个函数名」 |
| **片段级定位** | 无。只有 path | 一次 top5 全读 4,500~7,500 token，且随文件增长 |
| **语料分层** | `kb_search` 把 yaml 元数据当知识；scope 参数 5 值实为 3 行为 | 11.7% 名额被元数据占掉 |
| **词法层质量控制** | 无停用词、无长度归一、无字段加权 | §4.3 的 corr=0.899 |
| **同义/近义** | 无 | 「认证」查不到「登录」 |
| **索引新鲜度** | `kb_search` 不刷新（P1-2） | 新建的知识产物搜不到 |
| **索引版本/迁移** | 无 | 换切块器/换模型无法安全失效 |

### 6.3 四层检索设计（不实现，只给结构与理由）

```
                    查询
                      │
        ┌─────────────┴─────────────┐
        │  ① 查询分类（规则，不用模型）  │
        │  含 / 或 .  → 路径类         │
        │  含 _ 或 驼峰 → 符号类        │
        │  含 引号/"精确" → 精确文本类   │
        │  其余 → 自然语言类            │
        └─────────────┬─────────────┘
                      ▼
   ┌──────────────────┴──────────────────┐
   │ ② 确定性检索（并行，各自返回 (path, line?, score, why)）│
   │   D1 路径精确/后缀匹配   ← 直接查 chunks.path 索引，不做分词 │
   │   D2 符号索引           ← 复用 lib/graph 的 nodes(name,file,line) │
   │   D3 source_files 反向映射 ← 已有 buildSourceMap（products.mjs:71）│
   │   D4 scope/模块导航     ← 已有 loadModuleIndex + matchScope       │
   │   D5 标题/文件名匹配     ← 已有 L3-a                             │
   └──────────────────┬──────────────────┘
                      ▼ 确定性命中 ≥ 阈值 → 直接返回，不进词法层
   ┌──────────────────┴──────────────────┐
   │ ③ 词法检索（只在确定性不足时启用）        │
   │   保留现有 TF-IDF 作为基线（零成本）      │
   │   + 字段加权（标题×3 / 路径×2 / 正文×1） │
   │   + 长度归一（见 6.4，替换裸余弦）        │
   │   + 停用词（复用 candidates.mjs:26-30）  │
   └──────────────────┬──────────────────┘
                      ▼
   ┌──────────────────┴──────────────────┐
   │ ④ 合并与重排                          │
   │   不按绝对分数排序，按「来源置信度分层」   │
   │   同层内按分数，跨层按 RRF（见 6.5）      │
   └──────────────────┬──────────────────┘
                      ▼
   返回：path + startLine/endLine + heading + snippet(≤200 token) + why + level
```

### 6.4 词法层：要不要上 BM25？

**实测结论：在当前切块下，BM25 比现有 TF-IDF 余弦更差（23.1% vs 46.2%），不要直接换。**

用同一份 GT、同一份索引数据（`k1=1.2, b=0.75`）对照：

| 方案 | 严格 @5 | 说明 |
|---|---|---|
| 现有 TF-IDF 余弦 | **6/13 = 46.2%** | 短文档偏置严重 |
| BM25（k1=1.2,b=0.75） | **3/13 = 23.1%** | 长文档被 `b` 惩罚后，正文与元数据的区分度更差 |

原因：BM25 的 `b=0.75` 是按**词项数**归一，而这里的文档长度差异是 50 vs 32,254（645 倍），
标准参数区间（0.5~0.9）不足以处理这种极端分布；而且 BM25 没有解决"元数据文件查询词密度高"的问题
（它只是把长度惩罚加进来，方向对但幅度远不够）。

**建议：不换 BM25，改为在现有余弦上加两个约束**（成本更低、可验证）：
1. **语料剔除**：`_module.yaml`/`_index.yaml` 不入 `kind=wiki` 检索（或单独 `kind=meta`）。
   实测这一步就能消掉 11.7% 的名额浪费与 3 次 top1 污染。
2. **长度归一**：把裸余弦改成「查询词项覆盖率 × IDF 加权」或对 `‖d‖` 加长度先验，
   目标是打断 `corr(占比, 分数)=0.899` 这条直线。
   **注意**：必须先用 GT 做 A/B，不能凭直觉调参（本轮已证明"重排 top-K"无效，说明必须动排序函数本身）。

**BM25 真正值得上场的时机是切块之后**——当 chunk 长度收敛到 200~800 token 时，
长度惩罚才有意义。**所以顺序是：先切块，再评估 BM25。**

### 6.5 语义检索：本机能不能跑，成本多少

**能跑，但不建议现在跑。理由全部是可测量的。**

**（a）本地 ONNX 路线**

| 项 | 实测/核实值 |
|---|---|
| `onnxruntime-node@1.31.1` 解包体积 | **307,626,018 字节 ≈ 293 MB** |
| `bge-small-zh-v1.5` `model.safetensors` | **95,827,648 字节 ≈ 91 MB** |
| 模型可获取性 | `huggingface.co` 不可达；`hf-mirror.com` 可达（HTTP 200） |
| 现有 `embed()` 实现 | `embedding.js:78-82` 是 `throw`，需先接 tokenizer |
| 当前 chunk 适配度 | **62.3% 超过 512 token**，最大 32,254 → 必须先切块 |

代价：+293 MB 原生依赖（`onnxruntime-node` 含平台二进制，与本仓库「零外部依赖」定位冲突），
+91 MB 模型，+tokenizer 实现，+重切块（估算 207 → 922 块，放大 4.5 倍），
+索引要加 `vector`/`model`/`dim` 列与迁移机制（当前完全不存在）。

**（b）transformers.js 路线**

`@huggingface/transformers@4.3.2` 解包 9,990,867 字节，但依赖树是
`sharp ^0.35.4` + `onnxruntime-web` + `onnxruntime-node 1.30.0` + `@huggingface/jinja` + `@huggingface/tokenizers`。
**它并不能绕开 onnxruntime-node 的 293 MB**——只是把同一个重依赖藏进了传递依赖里。
`embedding.js:100` 的默认模型名是 `Xenova/bge-small-zh-v1.5`（ONNX 版，仍需下载权重）。

**（c）API 路线**

`embedding.js:124-150` 的实现是完好的，但：
- 每次检索要外发查询文本（本仓库是本地 MCP 服务器，用户明确要求本地）；
- 建库要对 207（切块后 922）个 chunk 逐批调用，一次性成本 + 长期费用；
- 断网即降级，且降级路径要维护两套。

**（d）收益侧**

`kb_prepare` 已经用确定性通道做到 **11/13 = 84.6%**，缺的 2 条是：
「登录 鉴权 → 错误处理与日志」（跨主题，靠 scope 通道本可以命中，是预算/去重问题）
与「登录 鉴权 → 第三方登录.md」（1392 token 超 `maxItemTokens:1200`，被整篇排除）。

**这两条都不是语义问题，embedding 解决不了它们。**
真正需要语义的是「认证 ↔ 登录」这类，但这类查询在代码场景里占比远低于「搜函数名/路径/配置项」。

**结论：本机可以跑 embedding，但在当前 chunk 形态下收益不抵成本。
建议顺序：修 P0 → 切块 → 语料分层 → 重测 GT → 若同义召回仍是瓶颈，再评估 embedding。**

### 6.6 结果合并与重排

**不要用绝对分数做判据**（`BRIEFING-for-GPT.md` §4.3 已用受控实验证明分数随语料规模单调漂移：
N 从 10 涨到 800，同一相关文档 0.8169 → 0.6906）。建议：

1. **分层合并（主）**：`确定性 > 词法`。确定性通道有命中就不让词法层插队，
   这与 P1 `candidates.mjs:12-13` 的「候选集是追加式累加不是逐级替换」一致，可直接复用。
2. **层内用 RRF（Reciprocal Rank Fusion）而非分数相加**：`score = Σ 1/(k + rank_i)`，`k=60`。
   RRF 只用**排名**不用分数，天然免疫规模漂移与量纲差异（记忆 ×3、余弦 [0,1]、BM25 无界）。
   这一点对当前代码尤其重要：`vector.js:152` 的 ×3 权重已经让分数超出 [0,1]。
3. **预算填充（替代阈值）**：按分数从高到低填，填到 token 预算为止。P1 的 `budget.mjs` 已实现这套，
   `kb_search` 可以复用它，而不是返回固定 topN。

### 6.7 P1 的 L1~L5 已覆盖 / 仍缺（汇总）

| 能力 | P1 现状 | 缺口 |
|---|---|---|
| 已知文件路径 → 知识 | ✅ L1（`candidates.mjs:114`） | 覆盖率仅 45.7%（`mapping_missing` 高频） |
| 已知模块 → 知识 | ✅ L2（`candidates.mjs:146`） | 隐式模块无 scope，只能靠目录名 |
| 关键词 → 标题 | ✅ L3-a（`candidates-levels.mjs:15`） | 只匹配 name/path，不匹配正文小节标题 |
| 关键词 → 正文相似度 | ❌ L3-c 失效（P0-1） | 修 bug 后才有 |
| 自然语言 → 模糊候选 | ❌ L4 失效（P0-1） | 修 bug 后才有 |
| 空结果 → 领域地图 | ✅ L5 | 无 |
| **符号 / 函数名 / 配置项精确检索** | ❌ | 需新建符号索引通道 |
| **片段级返回（行号+摘要）** | ❌ | 需切块 + 改返回契约 |
| **索引新鲜度自愈** | ❌ `kb_search` 不刷新 | 需在 search 前挂 `pipeline.refresh`（限频已在 `pipeline.js:8`） |
| **语料分层（元数据不入检索）** | ✅ P1 的 `loadUnits` 只读 `.md` | `kb_search` 侧未对齐 |
| **同义/近义** | ❌ | 唯一真正需要 embedding 的缺口 |

---

## 7. 技术选型结论与理由

### 7.1 当前是不是真的向量检索？

**不是。**

- 索引存的是 **token JSON 数组**（`vector.js:89`），不是向量。
- 检索是 **稀疏词袋 TF-IDF + 余弦**（`vector.js:133/142-152`）。
- **零处**调用 `embed()`；`embedding.js:78-82` 的 `embed()` 是 `throw` 骨架。
- `embedding.js` 唯一的消费方式是往返回值里塞状态字段（`vector.js:56`），**不参与任何打分**。

数学形式是余弦，语义来源是**字面匹配**。称其为「向量检索」在技术上不成立，
称其为「混合检索」（`schema-search.mjs:37`）也不成立——只有一路检索器。

### 7.2 建议保留 / 放弃 / 新建

| 决策 | 对象 | 理由 |
|---|---|---|
| **保留** | 现有 TF-IDF 余弦作为**词法基线** | 零依赖、173~200 ms、46.2% 召回；作为基线可验证后续改动的真实增益 |
| **保留** | P1 的 L1/L2/L3-a/L5 | 实测贡献了 84.6% 召回的**全部**；确定性信号在知识层语料上优于词法 |
| **保留** | 存储层增量能力 | `INSERT OR REPLACE` + 唯一索引 + mtime 粗筛已具备，实测 33 ms vs 261 ms |
| **放弃** | 裸余弦的分数排序（改用分层 + RRF） | `corr(占比,分数)=0.899`，短文档偏置是结构性的 |
| **放弃** | 元数据文件进知识层检索 | 11.7% 名额浪费 + 3 次 top1 污染 |
| **放弃** | `fnv1a` 与「哈希向量」措辞 | 死代码 + 误导；要么删，要么接进真实流程 |
| **新建** | 确定性检索层（路径/符号/精确文本） | Q8 实测：路径查询排 98 位、`LOAD_SERVER_CFG` 零命中 |
| **新建** | 片段级返回（行号 + heading + snippet） | 一次 top5 全读 4,500~7,500 token，且随文件增长 |
| **暂缓** | BM25 | 当前切块下实测 23.1% < 46.2%；切块后重测 |
| **暂缓** | 本地 embedding | +293 MB 原生依赖 + 91 MB 模型，且 62.3% chunk 超 512 token 需先重切块 |
| **暂缓** | API embedding | 违背本地定位，且断网降级要维护两套 |
| **不动** | 知识图谱 | 与检索解耦，既没帮忙也没拖累（`lib/prepare/*` 零引用） |

### 7.3 建议的实施顺序（本阶段不实施）

1. **修 P0-1**（L3-c/L4 前缀 bug）——一行级改动，但会让 P1 的 `levelTrace` 语义从「L3/L4 恒 0」变成真实数字，
   必须先修再做任何调参，否则所有评测都是在测一个残废系统。
2. **修 P0-2**（元数据剔除）——`collectFiles` 或 `search` 侧加过滤，成本极低，实测收益明确（消掉 11.7% 名额浪费）。
3. **修 P0-3**（`console.log` → `console.error`）——11 处，纯机械改动，但影响 stdio 模式的协议正确性。
4. **挂索引新鲜度**（P1-2）——在 `kb_search` 前调 `pipeline.refresh`（限频逻辑已有）。
5. **切块 + 片段返回**（P1-1）——本阶段只评估，源码切块属 P2。
6. **确定性检索层**（路径/符号/精确文本）——新建，与 P1 的 L1/L2 同层。
7. **重排改造**（分层 + RRF + 预算）——必须在 1~6 之后，否则测不出真实效果。
8. **重新评估 BM25 与 embedding**——用同一份 GT 做 A/B，**不允许凭直觉选型**。

### 7.4 一条必须写进规范的约束

> **任何检索改动都必须用 §4.1 的 GT 做前后 A/B，并把数字写进提交说明。**
> 本轮实测已经证伪了两个"看起来显然有效"的改动：
> 切块（46.2% → 46.2%，无变化）与 top-K 重排（53.8% → 53.8%，无变化）。
> **凭直觉调检索参数，在本项目已经失败过两次。**

---

## 8. 附加审计发现（不在 3.1 的 12 问内，但影响结论）

### A1 打分受语料规模单调漂移（已由 `BRIEFING-for-GPT.md` §4.3 的受控实验证实）

同一相关文档，噪音 N 从 10 涨到 800（80 倍），分数 0.8169 → 0.6906（掉 15%）且未收敛；
但相对间隙 `top2/top1` 稳定在 0.574~0.620。
**结论：绝对阈值不可用（用户判断正确），相对判据可用。**
本报告的补充证据：`corr(查询词项占比, 余弦分数) = 0.899`——漂移的**机制**是短文档偏置，
不只是"分母变大"。

### A2 元数据污染（详见 §4.7 / P0-2）

### A3 P1 的向量通道失效（详见 P0-1）

这是本轮**最重要的发现**：一个静默失效了整整一个阶段的检索通道，
`try/catch` + `continue` 把错误完全吞掉，测试也没覆盖到（`test/prepare-recall.test.mjs` 测的是"过度召回"，不是"通道是否接通"）。

### A4 知识图谱与检索完全解耦

`kb_search` 从不查 `graph.db`（`lib/tools/search.mjs:6` 的 import 只服务 `kb_index/kb_graph_query`），
`lib/prepare/*.mjs` 对 graph 零引用。
图谱当前唯一价值是 `kb_graph_query` 的独立查询。**它既没帮忙也没拖累检索。**

### A5 索引新鲜度与工具描述不符（详见 P1-2）

### A6 增量索引地基已在，成本比预期低（详见 P1-5）

这是**好消息**：`INSERT OR REPLACE` + path 唯一索引 + mtime 粗筛 + 消失清理四件套都已实现且正确
（实测 `added/updated/removed` 三种情形全部准确）。
缺的只是入口：`kb_index` 写死 `force: true`（`lib/tools/search.mjs:47`）。
**这意味着"增量索引"不需要重写存储层，只需要新增一个"只喂变更文件"的入口。**

### A7 两套分词器不通用（详见 P2-2）

### A8 文档口径错误纠正

`docs/诊断规则库.md` 的 `chunks.tokens` JSON 字符串长度是 156,602 **字符**，
token **个数**是 32,254（去重 7,469）。此前文档中的「156602 tokens」是误读，
**不影响任何结论**（该文件仍然是 207 个 chunk 里最大的，是第二名的 1.2 倍），但数字应更正。

---

## 9. 复现方法

| 实验 | 入口 |
|---|---|
| §4.1 GT 召回 | `search("/root/yiqi-panel", q, {topN:5})`，GT 见 §4.1 表 |
| §4.3 短文档偏置 | 读 `chunks.tokens` → 自行算 `tf`/`idf`/余弦，统计 `corr(hit/len, score)` |
| §4.4 同义词 | `search(T, "认证")` vs `search(T, "登录")`；`grep -c '认证' 第三方登录.md` → 0 |
| §4.5 查询长度 | 同上，改变查询长度 |
| §4.6 切块模拟 | 按 `^## ` 切 `wiki/knowledge/zh/**` + `wiki/zh/content/**`，重算 TF-IDF |
| §4.6 重排模拟 | 现有分数上剔除 `.yaml` + 同模块限 2 篇 |
| §4.7 元数据污染 | `search(T, q, {topN:5})` 统计 `.yaml` 命中数 |
| P0-1 通道失效 | `loadUnits(T)` 的 path 集合 vs `search(T,q,{kind:"wiki"})` 的 hit.path 集合，求交集大小 |
| P0-3 stdout 污染 | `spawn("node",["server.mjs"])`，发 `initialize`+`tools/call`，逐行 `JSON.parse` stdout |
| P1-2 新鲜度 | 写新文件 → `search` → `ensureFresh` → `search` |
| P1-5 增量 vs 全量 | `ensureFresh(T)` vs `ensureFresh(T,{force:true})` 计时与计数 |
| Q12 版本机制 | `PRAGMA table_info(chunks)`；`grep -rn 'migrat\|schema_version' vector.js lib/vector-*.mjs` |

> 本轮所有探针脚本写在 `/tmp` 并已删除，仓库内无残留。
