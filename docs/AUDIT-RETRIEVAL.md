# 检索系统专项审计报告

> **状态标记（2026-12-12 文档清点）**：本文是 2026-12-01 的历史审计留档。核心结论「全仓库零处调用 `.embed()`、语义不参与打分」**已被后续实现取代**：`embedding.js` 现支持 onnxruntime / transformers.js / OpenAI 兼容 API 三条通道，`lib/vector-semantic.mjs` 已接入检索重排（`vector.js` 调 `mixSemantic`）。其余缺陷的修复状态见 `docs/README.md`。仍被 `lib/vector-bm25.mjs` 引用 §4.3，**路径不要改**。

> 对应任务书「第三章 3.1 首先审计真实实现」12 问 + §6.3，以及委派说明中要求的附加审计项。
> 审计日期：2026-12-01　　审计对象：`vector.js` 及其 `lib/vector-*` 依赖链
> 数据来源：本机 `/root/yiqi-panel`（207 chunk / 54 卡片 / 11 页面）与 `/root/wiki-knowledge-graph` 实测
> 所有临时探针脚本已删除；文中每个数字都可在「复现方法」列指出的入口重跑。

### 关于审计期间的代码变更（必读）

本报告的证据采集跨越了**两个代码状态**，因为审计过程中有并发修复落地。凡涉及状态差异的结论都已标注：

| 状态 | 基线 | 说明 |
|---|---|---|
| **S1（审计起点）** | `d4af8ba` | `candidates-levels.mjs` 里 L3-c/L4 因路径前缀错配**恒失效**；`_module.yaml` 进索引；`dedupeByTopic` 跨模块淘汰 |
| **S2（审计中）** | `9006616` | 修复 L3-c/L4 前缀（`candidates-levels.mjs` +27 行 + `test/prepare-vector-path.test.mjs`）；`dedupeByTopic` **仍未修** |
| **S3（审计末）** | `c56269f` | 追加：把 `_index.yaml`/`_module.yaml` 排除出检索语料（`lib/vector-collect.mjs` +10 行）；**索引未重建**，故 §4.7 的实测数字仍取自 S1 的索引 |

- **P0-1**（L3-c/L4 失效）的证据取自 S1，**已在 `9006616` 修复**，修复后数据一并给出。
- **P0-2**（元数据污染）的证据取自 S1，**已在 `c56269f` 修复代码**；但 `yiqi-panel` 的索引未重建
  （沙箱只允许写本仓库），所以本报告的 11.7% 等数字仍是修复前实测值，**修复后的召回率需重建索引后复测**。
- **P0-4**（dedupe 跨模块淘汰）**在 S1/S2/S3 三个状态都存在，仍未修**，
  且正是它在 S2 吃掉了 P0-1 修复带来的收益。
- 其余缺陷（P0-3、P1-*、P2-*）在所有状态下均成立。
- 报告中的 `kb_search` 召回数字（46.2%/53.8%）取自 S1 的索引——**它不依赖 P1 的代码**，
  且在 S2/S3 用同一份索引复测结果完全一致。
- `lib/vector-rank.mjs` + `lib/vector-bm25.mjs`（BM25/RRF）在审计期间落地，属新增能力，
  §6.4 的三算法对照即基于它实测。

---

## 1. 执行摘要

**当前不是向量检索。** 索引里存的是每个文件的**分词 JSON 数组**（`chunks.tokens`），
检索走的是**稀疏词袋 TF-IDF + 余弦**；全仓库**零处**调用 `embedder.embed()`，
`embedding.js` 的 `embed()` 自身就是 `throw`（`embedding.js:78-82`），
它只被用于往返回值里塞一个 `embedding.enabled=false` 状态字段（`vector.js:52-62/115`）。
「向量」这个词在 `README.md:15`、`lib/tools/schema-search.mjs:37`、`vector.js:1` 里都被用作营销词，与实现不符。

**`kb_search` 的召回率 53.8%（宽松口径）/ 46.2%（严格口径），天花板由三件事钉死，不是靠调参能救的：**
① 一个文件 = 一个 chunk（`vector.js:89` 全文件 `tokenize`，实测 207 行 chunk 对应 207 个唯一 path）；
② 余弦相似度天然偏好短文档——实测 `corr(查询词项占比, 余弦分数) = 0.899`（n=186），
于是 50 token 的 `_module.yaml` 稳定压过 588 token 的正文；
③ 词袋零同义能力——`第三方登录.md` 全文 **0 次**出现「认证」，用「认证」查它排第 35。

**本轮抓到一个此前无人发现的 P0：P1 的 L3-c/L4 两条向量检索通道 100% 静默失效。**
根因是路径前缀错配：chunk 的 path 是 `wiki/knowledge/zh/...`，Unit 的 path 是 `knowledge/zh/...`，
`units.find(x => x.path === h.path)` 恒为 `undefined`，候选被 `continue` 丢弃且 `try/catch` 吞掉一切。
实测：7 个查询、共 343 个 wiki chunk 命中，能映射到 Unit 的 **0 个**。
**审计过程中该缺陷已由主代理在工作区修复**（`candidates-levels.mjs` 新增 `normalizeHitPath`/`lookupUnit`，
+27 行，配 `test/prepare-vector-path.test.mjs`），本报告保留"修复前/后"两组数据并明确标注状态。

**修复 L3-c 之后，端到端召回反而从 11/13 掉到 10/13——由此暴露了第二个 P0：`dedupeByTopic` 的跨模块同名淘汰。
更值得记的是：即使关掉 dedupe，接通 L3-c 也只是回到 11/13，净收益 0——说明这 4 个查询的 GT 文档本来就全被确定性通道找到了。**
`lib/prepare/index.mjs:20-36` 只按 **basename** 去重，于是 12 个模块各自的 `概述.md`/`架构设计.md`/`技术栈.md`/`编码规范.md`
只留 1 篇：**66 个 Unit 里 45 个（68.2%）永久不可见**，且淘汰依据是"token 更小"而非相关性。
实测「文件上传 安全」里，`文件管理/概述.md`（552t，L2，score 0.8）被 `游戏环境安装/概述.md`（501t，L3，score 0.5）挤掉——
**低分候选淘汰了高分候选**。这与 P1-DESIGN §4.2 的 D3（"卡片与页面讲同一主题时留卡片"）语义完全不同，
且 D3 要求的 `superseded_by` 双向可追溯字段**在实现里根本不存在**（实测 `gap.items` 中 superseded 条目 0 条）。

**embedding 结论：本机不值得接，也不建议在本阶段接。**
本地路线需要 `onnxruntime-node`（解包 **307,626,018 字节 ≈ 293 MB**，且 `@huggingface/transformers@4.3.2`
会连带 `sharp` + `onnxruntime-web` + `onnxruntime-node`）与 `bge-small-zh-v1.5`（`model.safetensors` **95,827,648 字节 ≈ 91 MB**），
而当前 chunk 有 **62.3% 超过 512 token**、最大 32,254 token，接 embedding 前**必须先重切块**（估算 207 → 922 块，放大 4.5 倍）。
API 路线每次检索都要把查询与全库重算/外发，违背本仓库「零外部依赖 + 本地」定位。
收益侧：`kb_prepare` 当前召回 **11/13 = 84.6%**（L3-c 修复前）或 **10/13**（修复后、dedupe 未修）；
缺的 2 条经查**都不是语义问题**——一条超 `maxItemTokens` 被整篇排除，一条已被召回但被配额挤掉（见 §6.5），
embedding 对它们毫无帮助。投入产出比不成立。

**最该做的三件事都不是 embedding**：修 `dedupeByTopic` 的跨模块淘汰（P0-4）、
把 `_module.yaml/_index.yaml` 从检索语料里剔除（P0-2）、
把「一个文件一个 chunk」改成按 `##`/函数切块并返回片段行号（P1-1）。

---

## 2. 真实技术实现

### 2.1 调用链（含代码位置）

```
【索引写入】kb_index / autoRefresh
  lib/tools/search.mjs:44-52  kb_index → vectorEnsureFresh(targetPath, { force: true })   ← 全量
  lib/tools/context.mjs:27-33 autoRefresh → pipeline.refresh（返回 {synced, skipped}）
  pipeline.js:14              refresh → vector.ensureFresh(targetPath, { force })
        │
        ▼
  vector.js:66  ensureFresh(targetPath, { force })
    ├─ vector.js:68   embeddingStatus() → getEmbedder()      ← 只取状态，不参与写入
    ├─ vector.js:71   openDbForWrite(dbPath)                 → lib/vector-db.mjs:21
    │                   ├─ CREATE TABLE chunks(id,path,kind,mtime,tokens)   :24-33
    │                   ├─ DELETE 重复 path                                  :35
    │                   └─ CREATE UNIQUE INDEX idx_chunks_path_uniq          :36
    ├─ vector.js:72   collectFiles(targetPath)               → lib/vector-collect.mjs:36
    │                   ├─ wiki/**（排除 memory/index/.meta + _index.yaml/_module.yaml） :77-80
    │                   ├─ wiki/memory/**                     :82
    │                   ├─ ~/wiki-memory/**（全局记忆）        :84
    │                   └─ ./**（源码）                        :85
    ├─ vector.js:86   mtime 差 < 1s → 跳过（增量粗筛）
    ├─ vector.js:89   tokens = tokenize(text.slice(0, 60000))  ← 一文件一 chunk，硬截断
    ├─ vector.js:90   batch.push([rel, kind, mtime, JSON.stringify(tokens)])
    ├─ vector.js:93-95 磁盘已消失的 path → DELETE
    └─ vector.js:96-98 BEGIN → INSERT OR REPLACE × N → COMMIT

【检索】kb_search / L3-c / L4
  lib/tools/search.mjs:25-40  kb_search → vectorSearch(targetPath, query, {topN, kind})
        │                     scope→kind 映射见 :28-31（knowledge 也走 wiki）
        ▼
  vector.js:114 search(..., { algorithm = "tfidf" })
    ├─ vector.js:115  embeddingStatus() → getEmbedder()      ← 只取状态，不参与打分
    ├─ vector.js:116  openDbReadOnly(indexPath)              → lib/vector-db.mjs:44
    │                   ├─ statSync / accessSync 前置判存在与可读  :47-56
    │                   ├─ new DatabaseSync(path,{readOnly:true}) :63（驼峰，小写静默失效）
    │                   └─ schemaMismatch(PRAGMA table_info)      :85-94
    ├─ vector.js:122-124 SELECT path,kind,tokens FROM chunks [WHERE kind=?]
    ├─ vector.js:132  rankRows(rows, query, algorithm, memWeight) → lib/vector-rank.mjs:102
    │                   ├─ lib/vector-rank.mjs:32   termFreq(tokenize(query))  → lib/vector-text.mjs:18/32
    │                   ├─ lib/vector-rank.mjs:40-52 全库遍历：df / avgdl / 候选预筛
    │                   ├─ lib/vector-rank.mjs:62  idf(t) = ln((N+1)/(df+1)) + 1
    │                   ├─ lib/vector-rank.mjs:70-81 候选余弦：dot/(‖d‖·‖q‖) × memWeight
    │                   ├─ lib/vector-rank.mjs:88-90  bm25 分支 → lib/vector-bm25.mjs:31
    │                   └─ lib/vector-rank.mjs:95-99  hybrid 分支 → RRF → lib/vector-bm25.mjs:59
    └─ vector.js:134-135 slice(0,topN) → [{path, kind, score}]  ← 无行号、无片段、无正文
```

> 审计期间 `vector.js` 从 184 行瘦到 136 行：打分逻辑整体迁到 `lib/vector-rank.mjs`（109 行）
> 与 `lib/vector-bm25.mjs`（74 行），`vector.js` 只保留索引维护与检索编排。
> 默认 `algorithm="tfidf"`，打分语义与审计起点逐位一致。

### 2.2 关键事实与证据

| 事实 | 证据 |
|---|---|
| `chunks` 存的是 token JSON 数组，不是向量 | 实测 schema `CREATE TABLE chunks(id,path,kind,mtime,tokens TEXT)`；样本 `["面","板","面板","核","心框","框架",…]` |
| 一文件一 chunk | 实测 207 行 chunk ↔ 207 个唯一 path，`COUNT(*) = COUNT(DISTINCT path)` |
| 切块 = 全文件 + 硬截断 | `vector.js:89` `tokenize(text.slice(0, 60000))` |
| 打分 = 稀疏 TF-IDF 余弦 | `lib/vector-rank.mjs:62/70-81` |
| 分词 = CJK 单字+二元组 + ASCII 词 | `lib/vector-text.mjs:18-29` |
| 索引里**没有**向量列、没有模型名、没有维度 | `PRAGMA table_info(chunks)` 只有 5 列；`sqlite_master` 只有 2 个 path 索引 |
| embedding 从不参与打分 | 全仓库 grep `\.embed(` → **0 处调用**；`embedding.js:78-82` `embed()` 直接 throw |
| embedding 只做状态上报 | `vector.js:52-62` 返回 `{enabled, provider, name, dim}`；`:67` 与 `:163` 只把它塞进返回值 |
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
- `embedding.js:172-185` 的 `getEmbedder()` 只有 `vector.js:54` 一个调用者，而它的返回值在 `vector.js:57`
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

**没有向量可持久化。** 持久化的是 `JSON.stringify(tokens)`（`vector.js:90`），即词项列表：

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

- `lib/vector-rank.mjs:32` 查询侧：`termFreq(tokenize(query))` → `Map<词项, 词频>`
- `lib/vector-rank.mjs:42-43` 文档侧：`JSON.parse(r.tokens)` → `termFreq` → `Map<词项, 词频>`
- `lib/vector-rank.mjs:70-81` 余弦：`dot / (sqrt(dNorm2) * qNorm)`，权重 `tf * idf`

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

- 都在 `kind=wiki`：`collectFiles` 的 `add(path.join("wiki"), "wiki", …)`（`vector-collect.mjs:77`）同时收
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
// vector.js:89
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
// 实测 kb_search 返回（vector.js:134）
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
- `total` 字段的语义是「与查询共享≥1 词项的候选数」（`vector.js:135` 的 `scored.length`），
  不是「库里有多少文档」。151 这个数字容易被误读成「命中了 151 篇」。

### Q12 embedding 模型升级后如何重新生成索引？

**当前不存在这个问题，因为不存在 embedding；而且索引层也**没有**任何版本/迁移机制。**

- 目录版本号 `v5` 是**硬编码常量**（`vector.js:23-24`），没有版本协商、没有迁移代码。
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

**验证「`kb_search` 的 53.8% 是不是 `kb_prepare` 的天花板」——不是。**

`kb_search` 与 `kb_prepare` 是两条不同的链路（`kb_search` 直接返回 topN 路径；`kb_prepare` 走 L1~L5 + 预算分配）。
同一份 GT、同一天实测：

| 链路 | 召回 @默认预算 | 说明 |
|---|---|---|
| `kb_search` top5 | 6/13 = 46.2%（严格）/ 7/13 = 53.8%（宽松） | 纯词法 |
| `kb_prepare`（L3-c 修复**前**） | **11/13 = 84.6%** | 全部来自 L1/L2 |
| `kb_prepare`（L3-c 修复**后**，当前工作区） | **10/13 = 76.9%** | 见 P0-4：新候选被 dedupe 挤掉 GT |

**关键结论：`kb_prepare` 的召回与 `kb_search` 的词法质量基本无关**——
它靠的是确定性通道（source_files / scope / 模块名 / 标题）。
这反过来说明：**在这个语料上，"检索"的正确形态是确定性导航，不是相似度排序。**
这也是 §6 设计建议的出发点。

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

**P0-1　P1 的 L3-c / L4 两条向量检索通道 100% 静默失效（路径前缀错配）——审计中已修复**

> **状态：已由主代理在审计过程中修复**（`lib/prepare/candidates-levels.mjs` 新增
> `normalizeHitPath` / `unitIndex` / `lookupUnit`，+27 行；配 `test/prepare-vector-path.test.mjs` 2 个用例；
> `npm test` 169 项全绿）。以下保留**修复前**的完整取证，因为这是本轮最重要的发现，
> 且它证明了一件事：**一个 100% 失效的通道可以静默存在一整个阶段而无人察觉。**

- 位置（修复前）：`lib/prepare/candidates-levels.mjs:32` 与 `:51` 的 `units.find((x) => x.path === h.path)`
- 事实：chunk path 形如 `wiki/knowledge/zh/配置系统/概述.md`（`vector-collect.mjs:65` `rel = path.join(dir, f)`，dir=`"wiki"`）；
  Unit path 形如 `knowledge/zh/配置系统/概述.md`（`units.mjs:107` `"knowledge/" + language + "/" + rel`，无 `wiki/` 前缀）。
  `find` 恒 `undefined` → `continue` → 候选被丢弃，`try/catch` 也吞掉了所有异常。
- 实测（修复前）：7 个查询、共 343 个 wiki chunk 命中，**能映射到 Unit 的 0 个**。
  对照：把 `wiki/` 前缀补上后，同批查询 top10 里可映射 8~10 个。
- 影响：`kb_prepare` 的 `levelTrace` 里 L3-c/L4 的 `added` 恒为 0（实测 `[{"L3",0},{"L4",0}]`）。
  **P1 的召回全部来自 L1/L2 的确定性通道；向量检索在 P1 里贡献为零，而且没人发现。**
- 反证：用「标题绝不命中」的关键词单独跑 `runL3`，有索引与无索引两次结果**完全一致**（4/2/1 条），
  差值恒为 0 → L3-c 贡献为 0，那几条全部来自 L3-a 的标题匹配。
- 修复后实测：同样 4 组关键词，L3 从 `0/0/0/0` 变成 `0/9/10/10`，L4 从 `0/0/0/0` 变成 `0/14/20/20`
  （第一组是「标题绝不可能命中」的对照，仍为 0，符合预期）。
- **为什么测试没抓到**：`test/prepare-recall.test.mjs` 测的是"过度召回"（scope 降档），
  `test/prepare-integration.test.mjs` 的用例走的是 L1/L2 确定性通道。
  **没有任何用例断言"词法通道必须有命中"**——这正是新测试 `test/prepare-vector-path.test.mjs`
  补上的空白（`assert.ok(lexical > 0, ...)`）。

**P0-2　`kb_search` 的检索语料包含非知识内容（`_module.yaml`/`_index.yaml`），且它们稳定排前——审计中已修复代码**

> **状态：已在 `c56269f` 修复**（`lib/vector-collect.mjs` 的 wiki 扫描 ignore 列表加
> `**/_index.yaml`、`**/_module.yaml`，+10 行）。**但 `yiqi-panel` 的索引未重建**
> （DSH 沙箱只允许写 `/root/wiki-knowledge-graph`，写 `/root/yiqi-panel` 报
> `attempt to write a readonly database`），所以下列数字仍是**修复前**的实测值。
> 复测命令：`node -e "import('./pipeline.js').then(m => m.refresh('/root/yiqi-panel', { force: true }))"`。

- 位置：`lib/vector-collect.mjs:13-16`（`TEXT_EXT` 含 yaml）+ `:71`（整个 `wiki/**` 入索引）
- 实测（修复前）：12 查询 top5 里 yaml 占 7/60 名额（11.7%）；3 个查询的 **top1 就是 `_module.yaml`**。
- 影响：agent 读到模块元数据会误以为拿到了知识；同时挤掉真正的正文。
- 修复后需验证的两件事：① yaml 不再出现在 `kb_search` 结果里；
  ② 空出来的名额**是否真的让位给正文**（也可能让位给源码）。这一点必须复测，不能假设。

**P0-4　`dedupeByTopic` 按 basename 跨模块淘汰，导致 68.2% 的 Unit 永久不可见（仍未修）**

> **状态：`d4af8ba` / `9006616` / `c56269f` 三个提交均未触及此函数。这是本报告成稿时仍存在的最高优先级缺陷。**

- 位置：`lib/prepare/index.mjs:20-36`（`dedupeByTopic`），调用点 `:118`。
- 事实：去重键只有 `u.path.split("/").pop()`（basename），**不含模块段**。
  于是 12 个模块各自的 `概述.md` / `架构设计.md` / `技术栈.md` / `编码规范.md` 各只留 1 篇。
- 实测：66 个 Unit → 保留 21（31.8%），**丢弃 45（68.2%）**。
  按模块统计：配置系统丢 3 篇、文件管理丢 4 篇、定时任务丢 4 篇、核心框架与HTTP层丢 4 篇……
  若改成「模块 + basename」去重，则保留 66 / 丢弃 0。
- **更严重的是淘汰依据**：`index.mjs:31` 是 `u.tokens < prev.tokens`，即"同 rank 时保留 token 更小的"。
  实测「文件上传 安全」的候选里三个 `概述.md`：
  ```
  552t  level=L2  score=0.8  knowledge/zh/文件管理/概述.md      ← GT，被淘汰
  562t  level=L3  score=0.5  knowledge/zh/内嵌前端/概述.md
  501t  level=L3  score=0.5  knowledge/zh/游戏环境安装/概述.md    ← 胜出
  ```
  **一个 L3 / score 0.5 的 501t 候选，淘汰了 L2 / score 0.8 的 552t 候选**——
  去重逻辑完全不看 `score` 与 `level`，只看文件体积。
- **影响可量化**：修好 P0-1（L3-c 接通）后，端到端召回**反而从 11/13 降到 10/13**：

  | 组合（同一 GT、同一预算 2000） | dedupe 开 | dedupe 关 |
  |---|---|---|
  | **S1**：L3-c/L4 失效（审计起点） | **11/13 = 84.6%** | 11/13 = 84.6% |
  | **S2**：L3-c 接通（审计终点） | **10/13 = 76.9%** | 11/13 = 84.6% |

  两个结论：
  1. **L3-c 接通后，dedupe 把收益吃成了负数**（11 → 10）。多出来的 L3 候选把 L2 命中、体积更大的 GT 挤掉了。
  2. **即使关掉 dedupe，L3-c 接通也只是回到 11/13，净收益为 0**。
     即：在这份 GT 上，**L3-c 的词法召回没有带来任何新的正确结果**——GT 文档本来就已经被 L1/L2 找到了，
     L3-c 只贡献了噪声（它让「登录 鉴权」多出了 `安全设计.md`、`概述.md` 两篇非 GT）。
     这与 §6.1 的判断一致：**知识层语料上，确定性信号已经足够，词法相似度是净负担。**
- **与设计文档不符**：`docs/P1-DESIGN.md` §4.2 的 D3 明确定义为「**卡片与页面讲同一主题**时留卡片」，
  并要求「被 D3 剔除的页面**不能只是消失**，必须出现在 `gap.omitted` 里并带 `superseded_by` 指向卡片」。
  实测：`gap.items` 里 `reason` 含 `superseded` 的条目 **0 条**，`superseded_by` 字段**根本不存在**；
  `test/prepare-gap.test.mjs:89/207` 还专门断言「superseded 不进 items」。
  即：**实现只做了"丢弃"，没做设计要求的"可追溯丢弃"，且丢弃范围被放大到跨模块。**
- 复现：`loadUnits` 66 个 Unit → `dedupeByTopic` → 21 个；`prepare("文件上传 安全")` 的 provided 里无 `文件管理/概述.md`。

**P0-3　stdout 被 `console.log` 污染，违反 MCP stdio 的 JSON-RPC 通道约定**

- 位置：`embedding.js:45/53/68/85/97/104/118/127/132/162` 共 10 处 `console.log`；`vector.js:57` 1 处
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
- `vector.js:89`。实测：32,254 token 的 `诊断规则库.md` 只有 1 条索引；本仓库 `P1-DESIGN.md` 丢 7.7% 内容。
- 后果：无片段定位（Q11）、长文档语义被平均、超长文档尾部永久不可见。

**P1-2　`kb_search` 不刷新索引，与工具描述不符**
- 描述：`lib/tools/schema-search.mjs:52`「写入与搜索会自动增量刷新，一般无需手动调用」
- 实际：`lib/tools/search.mjs:25-40` 的 `kb_search` 分支**不调用任何 refresh**。
  `autoRefresh` 只在写入类工具里被调用（`project.mjs:67/83/94/112/128`、`memory.mjs:36/92/131`、`admin.mjs:37/55`）。
- 实测：向可写副本新增 `docs/FRESH-PROBE.md` 后立即 `search("斑马线")` → **未命中**；
  调 `ensureFresh` 后 → 该文件 **0.473 排第 1**。**搜索本身不会刷新索引。**

**P1-3　`scope` 参数与实现不一致**
- schema 声明 5 个值（`schema-search.mjs:44`：all/wiki/knowledge/memory/source），
  实现把 `knowledge` 与 `wiki` 合并（`lib/tools/search.mjs:28-31`）。实测两者 `total` 与 top1 完全相同。
- 对照：审计期间新增的 `algorithm` 参数（`schema-search.mjs:45`）在 schema 与实现里**是一致的**（三值透传），
  说明这个不一致是历史遗留而非模式问题。

**P1-4　记忆权重乘在余弦之后，破坏分数归一化**
- `lib/vector-rank.mjs:81`：`score = 余弦 × memWeight(path)`。`PROJECT.md` ×3 后分数可达 **0.712**，
  超出余弦的 [0,1] 值域，使分数不再可比较。实测「登录」top1 是 `PROJECT.md` 0.712（原始余弦约 0.237）。
  项目记忆 ×3 是**产品决策**（当前仓库约定优先），但它让 `score` 字段失去"相似度"语义。

**P1-5　`kb_index` 全量重算，浪费掉已具备的增量能力**
- 存储层已完全具备幂等与增量：`INSERT OR REPLACE`（`vector.js:79`）+ path 唯一索引（`vector-db.mjs:36`）
  + 去重（`:35`）+ mtime 粗筛（`vector.js:86`）+ 消失文件清理（`:93-95`）。
- 但入口 `kb_index` 写死 `force: true`（`lib/tools/search.mjs:47`），`pipeline.rebuild` 同样（`pipeline.js:29`）。
- 实测（可写副本）：增量无变更 **33 ms / 0 条写入**，`force=true` **261 ms / 188 条写入**，**7.9 倍**。
  变更文件、新增文件、删除文件三种情形增量全部正确（`updated:1` / `added:1` / `removed:1`）。
- **结论：增量索引的地基已经在存储层，缺的只是「入口只喂变更文件」这一层，实现成本很低。**

**P1-6　`fnv1a` 是死代码，且注释误导**
- `lib/vector-text.mjs:9-16`，全仓库零调用（`git log -S fnv1a` 显示从初始提交起就只有定义）。
- 注释写「保留给哈希向量特征」+ 目录名 `vector/`，会让人以为系统做过哈希向量检索——**从未接入过任何流程**。

### P2 —— 一致性/可维护性

**P2-1　`total` 字段语义误导**：`vector.js:135` 是「与查询共享≥1 词项的候选数」，不是文档总数。

**P2-2　两套分词器互不通用**：`vector-text.mjs:18` 的 `tokenize`（单字+二元组，无停用词）
vs `candidates.mjs:35-52` 的 `extractKeywords`（2~4 字滑窗 + 34 个停用词）。
`candidates.mjs:32-34` 的注释明确说「两套分词，用途不同，不合并」——理由成立，
但结果是：`kb_search` 用无停用词的那套，长问句被虚词淹没（§4.5）。

**P2-3　标识符大小写/下划线不归一**：`LOAD_SERVER_CFG` → `total=0`（`vector-text.mjs:19` 先 lower，
但文档里的 `LoadServerCfg` 没有下划线）。三种常见写法互不通用。

**P2-4　索引无版本/迁移机制**：`v5` 硬编码（`vector.js:23`），`schemaMismatch` 只查列名（`vector-db.mjs:85-94`），
换模型维度不会触发失效。

**P2-5　知识图谱与检索完全解耦**：`kb_search` 从不查 `graph.db`，图谱不参与排序。
（`lib/tools/search.mjs:6` 的 import 只服务 `kb_index/kb_graph_query`；`lib/prepare/*.mjs` 无 graph 引用。）

---

## 6. 混合检索设计建议（只设计，不实现）

### 6.1 现状盘点：P1 的 L1~L5 覆盖了什么

| 级别 | 实现位置（当前工作区） | 信号类型 | 实测有效性 |
|---|---|---|---|
| **L1** 已知文件路径 → `buildSourceMap` | `candidates.mjs:114-142` | **确定性** | 有效。给定正确源码文件时命中 6/13 = 46.2% |
| **L2** 已知模块 → `_index.yaml` 导航 | `candidates.mjs:146-198` | **确定性** | 有效。4 条 N1/N2/N4/N5 通道，模块名精确命中时 4/4 |
| **L3-a** 标题精确/包含匹配 | `candidates-levels.mjs:34-44` | 近确定 | 有效，是 L3 的稳定贡献者 |
| **L3-c** TF-IDF（`kind=wiki`） | `candidates-levels.mjs:50-62` | 概率 | **审计中已修复**（原贡献恒 0，现 9~10 条） |
| **L4** TF-IDF 放宽（top-20） | `candidates-levels.mjs:68-86` | 概率 | **审计中已修复**（原恒 0，现 14~20 条） |
| **L5** 候选领域兜底 | `candidates.mjs:220` → `candidate-domains.mjs` | 无 | 有效（空结果给领域地图） |
| **过滤** 同主题去重 | `index.mjs:20-36` `dedupeByTopic` | 启发式 | **有缺陷**（P0-4：跨模块按 basename 淘汰，68.2% 不可见） |

**关键发现：`kb_prepare` 的端到端召回 11/13 = 84.6%（L3-c 失效时）/ 10/13 = 76.9%（L3-c 接通后）**，
远高于 `kb_search` 的 46.2%~53.8%。而 84.6% 那一次**完全来自 L1/L2/L3-a 的确定性通道**。
这直接证明了：在"知识产物"这个语料上，**确定性信号 > 词法相似度**。

**修好 L3-c 反而掉分（甚至修好 dedupe 也只是打平），是本轮最有价值的教训：**

- 现象：L3-c 接通 → 多出 9~10 个词法候选 → 下游 `dedupeByTopic`（保留 token 更小的）把 L2 的高分 GT 挤掉 → 11 降到 10。
- 关掉 dedupe 后回到 11，但**没有超过 11**——L3-c 带来的候选全是非 GT。
- 结论：**在补确定性通道覆盖率（45.7%）之前，扩词法召回是零和甚至负和。**
  顺序应当是：先修 dedupe（正确性）→ 再补确定性通道（覆盖率）→ 最后才谈词法/语义扩召回。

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

**实测结论：在当前切块下，BM25 与 RRF 混合都比现有 TF-IDF 余弦更差，不要直接换。**

审计期间工作区已落地 `lib/vector-rank.mjs` + `lib/vector-bm25.mjs`（`search()` 新增 `algorithm`
参数，默认仍是 `tfidf`，行为不变）。用同一份 GT、同一份索引实测三种算法：

| 算法 | 严格 @5 | @10 | top5 里 yaml 占位 |
|---|---|---|---|
| `tfidf`（现状/基线） | **6/13 = 46.2%** | 7/13 = 53.8% | 2/20 |
| `bm25`（k1=1.2, b=0.75） | **3/13 = 23.1%** | 5/13 = 38.5% | 0/20 |
| `hybrid`（tfidf+bm25 的 RRF） | **5/13 = 38.5%** | 6/13 = 46.2% | 1/20 |

逐查询看，BM25 的失效是系统性的：

- 「配置加载」：tfidf 1/4 → bm25 **0/4**，top5 变成 `cmd/panel/main.go`、`instance_ops.js`、`checkers_system.go` 等源码大文件。
- 「登录 鉴权」：tfidf 2/3 → bm25 **0/3**，top5 全是源码与编码规范。
- 唯一亮点：**BM25 把 yaml 元数据彻底挤出 top5**（2/20 → 0/20）——长度惩罚确实解决了 P0-2 的一半。

**为什么会这样（机制，不是参数没调好）**：
BM25 的 `b=0.75` 按**词项数**归一，而这里文档长度差异是 50 vs 32,254（645 倍）。
标准参数区间（0.5~0.9）下，长度惩罚只对"同量级"文档有区分力；
一旦文档长度差两个数量级，长文档被惩罚到几乎没有分数，**知识卡片（300~600t）反而输给了源码（3000~10000t 的 `sched.go` 仍能靠绝对词频胜出）**。
即：BM25 把偏置方向反过来了，但仍然是偏置。

**`hybrid` 为什么也不如 tfidf**：RRF 只用排名，而 BM25 这一路的排名本身就差（23.1%），
融合后相当于把 46.2% 的列表与 23.1% 的列表平均——**只能落在两者之间（实测 38.5%）**。
RRF 是"免疫量纲差异"的工具，不是"修复差排名"的工具。

**建议：默认保持 `tfidf`，把 `bm25`/`hybrid` 留作可切换的实验通道，但不要设为默认。**

理由（全部来自上表）：
- `bm25` 在**未切块**的语料上是净损失（46.2% → 23.1%），设成默认会让检索变差。
- `hybrid` 也只能到 38.5%，同样低于基线。
- 二者唯一可用的副产品是"把 yaml 挤出 top5"，但这用一行语料过滤就能做到（已在 `c56269f` 做了），不需要换排序函数。

**真正该先做的三件事**（成本远低于换算法）：
1. **语料剔除**：`_module.yaml`/`_index.yaml` 不入 `kind=wiki` 检索（或单独 `kind=meta`）。
   实测 tfidf 下这一步能消掉 2/20 的 top5 名额与全部 top1 污染。
2. **长度归一的目标要重新定**：不是"惩罚长文档"，而是"奖励**知识产物**、区分元数据"。
   BM25 的失败证明：单纯按长度惩罚会把知识卡片一起罚掉。可行方向是
   **按 kind/产物类型给先验权重**（知识 > 源码 > 元数据），而不是按长度。
3. **不要用 BM25 的 `b` 做"长度归一"**——实测它会把知识卡片一起罚掉（见上表）。
   长度不是判据，**产物类型**才是。

**BM25 真正值得重测的时机是切块之后**——当 chunk 长度收敛到 200~800 token 时，
`b` 才有意义（此时 645 倍的极端分布消失）。**所以顺序是：先切块，再重测 BM25。**
本轮已经把 `bm25`/`hybrid` 实现好了（`lib/vector-bm25.mjs` + `lib/vector-rank.mjs`），
切块后可直接用同一份 GT 复测，无需再写代码。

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

**（d）收益侧：缺的那 2 条到底是什么**

`kb_prepare`（L3-c 修复前）做到 11/13，缺 2 条，逐条查过：

| 缺的 GT | 直接原因 | embedding 能解决吗 |
|---|---|---|
| `zh/content/核心功能模块/第三方登录.md`（1392t） | 超 `maxItemTokens:1200`，**被整篇排除**（`notes` 明确写出） | ❌ 与语义无关，是预算上限 |
| `knowledge/zh/横切主题/错误处理与日志.md`（454t，scope `**`） | 在「登录 鉴权」的候选里，但被 HIGH 层配额与预算挤掉 | ❌ 它**已经是候选**了，问题在排序/配额 |

**两条都不是"检索不到"，而是"检索到了但没给"。** embedding 对这两条毫无帮助。

真正需要语义的只有「认证 ↔ 登录」这一类（实测 `第三方登录.md` 全文 0 次出现「认证」）。
但这类查询在代码场景里的占比远低于「搜函数名 / 路径 / 配置项」，而后者当前**完全不可用**（Q8：路径查询排 98 位）。
**先补确定性检索的缺口，再谈语义——这个顺序不能反。**

**结论：本机可以跑 embedding，但在当前 chunk 形态下收益不抵成本。
建议顺序：修 P0-4（dedupe）→ 复测 P0-2（语料分层）→ 切块 → 补确定性检索 → 重测 GT
→ 若同义召回仍是瓶颈，再评估 embedding。**

### 6.6 结果合并与重排

**不要用绝对分数做判据**（`BRIEFING-for-GPT.md` §4.3 已用受控实验证明分数随语料规模单调漂移：
N 从 10 涨到 800，同一相关文档 0.8169 → 0.6906）。建议：

1. **分层合并（主）**：`确定性 > 词法`。确定性通道有命中就不让词法层插队，
   这与 P1 `candidates.mjs:12-13` 的「候选集是追加式累加不是逐级替换」一致，可直接复用。
2. **层内用 RRF（Reciprocal Rank Fusion）而非分数相加**：`score = Σ 1/(k + rank_i)`，`k=60`。
   RRF 只用**排名**不用分数，天然免疫规模漂移与量纲差异（记忆 ×3、余弦 [0,1]、BM25 无界）。
   这一点对当前代码尤其重要：`lib/vector-rank.mjs:81` 的 ×3 权重已经让分数超出 [0,1]。
   实现已就绪：`lib/vector-bm25.mjs:59` `rrfFuse`。
3. **预算填充（替代阈值）**：按分数从高到低填，填到 token 预算为止。P1 的 `budget.mjs` 已实现这套，
   `kb_search` 可以复用它，而不是返回固定 topN。

**但注意 §6.4 的教训**：RRF 是"免疫量纲差异"的工具，**不是"修复差排名"的工具**。
把 46.2% 的列表与 23.1% 的列表 RRF 融合，结果只会落在两者之间（实测 38.5%）。
**RRF 必须建立在两路都还不错的前提下。**

### 6.7 P1 的 L1~L5 已覆盖 / 仍缺（汇总）

| 能力 | P1 现状（当前工作区） | 缺口 |
|---|---|---|
| 已知文件路径 → 知识 | ✅ L1（`candidates.mjs:114`） | 覆盖率仅 45.7%（`mapping_missing` 高频） |
| 已知模块 → 知识 | ✅ L2（`candidates.mjs:146`） | 隐式模块无 scope，只能靠目录名 |
| 关键词 → 标题 | ✅ L3-a（`candidates-levels.mjs:34-44`） | 只匹配 name/path，不匹配正文小节标题 |
| 关键词 → 正文相似度 | ✅ L3-c（`candidates-levels.mjs:50-62`，审计中已修复） | 接通后会被 P0-4 的 dedupe 吃掉收益 |
| 自然语言 → 模糊候选 | ✅ L4（`candidates-levels.mjs:68-86`，审计中已修复） | 同上；且 L4 无分数阈值，噪声大 |
| 空结果 → 领域地图 | ✅ L5 | 无 |
| **候选去重的正确性** | ❌ P0-4：跨模块按 basename 淘汰，68.2% 不可见 | 改为「模块 + basename」，并按 score/level 而非 token 数淘汰 |
| **丢弃的可追溯性** | ❌ 设计要求的 `superseded_by` 字段不存在 | 实测 `gap.items` 中 superseded 条目 0 条 |
| **符号 / 函数名 / 配置项精确检索** | ❌ | 需新建符号索引通道（可复用 `lib/graph` 的 nodes） |
| **片段级返回（行号+摘要）** | ❌ | 需切块 + 改返回契约 |
| **索引新鲜度自愈** | ❌ `kb_search` 不刷新 | 需在 search 前挂 `pipeline.refresh`（限频已在 `pipeline.js:8`） |
| **语料分层（元数据不入检索）** | ✅ P1 的 `loadUnits` 只读 `.md`（66 个 Unit 里 0 个 yaml）；`kb_search` 侧已在 `c56269f` 补上 | 需重建索引后复测 |
| **同义/近义** | ❌ | 唯一真正需要 embedding 的缺口 |

---

## 7. 技术选型结论与理由

### 7.1 当前是不是真的向量检索？

**不是。**

- 索引存的是 **token JSON 数组**（`vector.js:90`），不是向量。
- 检索是 **稀疏词袋 TF-IDF + 余弦**（`lib/vector-rank.mjs:62/70-81`）。
- **零处**调用 `embed()`；`embedding.js:78-82` 的 `embed()` 是 `throw` 骨架。
- `embedding.js` 唯一的消费方式是往返回值里塞状态字段（`vector.js:57`），**不参与任何打分**。

数学形式是余弦，语义来源是**字面匹配**。称其为「向量检索」在技术上不成立，
称其为「混合检索」（`schema-search.mjs:37`）也不成立——**只有一路检索器**。

> 注：审计期间落地的 `algorithm` 参数（`tfidf`/`bm25`/`hybrid`）确实让「两路融合」成为可能，
> 但它**默认关闭**（`tfidf`），且 `hybrid` 实测 38.5% 低于基线。所以"混合检索"目前仍是名称而非事实。

### 7.2 建议保留 / 放弃 / 新建

| 决策 | 对象 | 理由 |
|---|---|---|
| **保留** | 现有 TF-IDF 余弦作为**词法基线** | 零依赖、173~200 ms、46.2% 召回；作为基线可验证后续改动的真实增益 |
| **保留** | P1 的 L1/L2/L3-a/L5 | 实测贡献了 84.6% 召回的**全部**；确定性信号在知识层语料上优于词法 |
| **保留** | 存储层增量能力 | `INSERT OR REPLACE` + 唯一索引 + mtime 粗筛已具备，实测 33 ms vs 261 ms |
| **放弃** | 裸余弦的分数排序（改用分层 + RRF） | `corr(占比,分数)=0.899`，短文档偏置是结构性的 |
| **放弃** | 元数据文件进知识层检索 | 11.7% 名额浪费 + 3 次 top1 污染（代码已修，见 P0-2） |
| **放弃** | `fnv1a` 与「哈希向量」措辞 | 死代码 + 误导；要么删，要么接进真实流程 |
| **新建** | 确定性检索层（路径/符号/精确文本） | Q8 实测：路径查询排 98 位、`LOAD_SERVER_CFG` 零命中 |
| **新建** | 片段级返回（行号 + heading + snippet） | 一次 top5 全读 4,500~7,500 token，且随文件增长 |
| **暂缓** | BM25 设为默认 | 当前切块下实测 23.1% < 46.2%；`hybrid` 38.5% 也低于基线。实现已就绪（`lib/vector-bm25.mjs`），切块后重测再定 |
| **暂缓** | 本地 embedding | +293 MB 原生依赖 + 91 MB 模型，且 62.3% chunk 超 512 token 需先重切块 |
| **暂缓** | API embedding | 违背本地定位，且断网降级要维护两套 |
| **不动** | 知识图谱 | 与检索解耦，既没帮忙也没拖累（`lib/prepare/*` 零引用） |

### 7.3 建议的实施顺序（本阶段不实施）

1. **修 P0-4**（`dedupeByTopic` 跨模块淘汰）——**必须排第一**。实测：不修它，接通 L3-c 反而掉 1 条召回
   （11/13 → 10/13），且 68.2% 的 Unit 永久不可见。改法：去重键从 basename 改成「模块段 + basename」，
   同 rank 时按 `score` 降序而非 `tokens` 升序；同时补上设计要求的 `superseded_by` 字段。
   **验证标准**：`dedupeByTopic` 后保留数应从 21 回到 66（只保留真正的卡片/页面同主题对）。
2. **复测 P0-2**（元数据剔除，代码已在 `c56269f`）——重建 `yiqi-panel` 索引后跑同一份 GT，
   确认 yaml 不再出现，且**空出的名额让位给正文而不是源码**。
3. **修 P0-3**（`console.log` → `console.error`）——11 处，纯机械改动，但影响 stdio 模式的协议正确性。
4. **挂索引新鲜度**（P1-2）——在 `kb_search` 前调 `pipeline.refresh`（限频逻辑已有）。
5. **切块 + 片段返回**（P1-1）——本阶段只评估，源码切块属 P2。
6. **确定性检索层**（路径/符号/精确文本）——新建，与 P1 的 L1/L2 同层。
7. **重排改造**（分层 + RRF + 预算）——必须在 1~6 之后，否则测不出真实效果。
8. **重新评估 BM25 与 embedding**——用同一份 GT 做 A/B，**不允许凭直觉选型**。

### 7.4 三条必须写进规范的约束

> **① 任何检索改动都必须用 §4.1 的 GT 做前后 A/B，并把数字写进提交说明。**
> 本轮实测已经证伪了四个"看起来显然有效"的改动：
> 切块（46.2% → 46.2%）、top-K 重排（53.8% → 53.8%）、
> **接通 L3-c（84.6% → 76.9%，反而变差）**、**接通 L3-c + 关 dedupe（84.6% → 84.6%，零收益）**。
> **凭直觉调检索参数，在本项目已经失败过四次。**
>
> **② 修召回通道之前，先修下游淘汰规则。**
> P0-4 的教训：召回变宽 ≠ 最终结果变好，因为下游 `dedupeByTopic` 会按体积淘汰。
> 任何"多召回一些"的改动，都必须同时验证「最终 provided 的召回」，不能只看 `levelTrace.added`。
>
> **③ 静默降级必须可观测。**
> P0-1 能存活一整个阶段，是因为 `catch (e) { /* 静默跳过 */ }` + `if (!u) continue` 双重吞错。
> 检索通道的降级应当计入返回值的 `trace`（如 `trace.channels: {L3c: {ok, hits, mapped, dropped}}`），
> 让"通道接通了但映射不上"这种半失效状态可见。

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
审计过程中已修复（`normalizeHitPath`/`lookupUnit` + `test/prepare-vector-path.test.mjs`）。

### A3b 修复 L3-c 反而降低端到端召回（详见 P0-4）

这是本轮的**第二重要发现**，也是"改检索必须做端到端 A/B"最有力的证据。

**2×2 实测矩阵（同一 GT、同一预算 2000）：**

|  | dedupe 开 | dedupe 关 |
|---|---|---|
| **S1**：L3-c/L4 失效（审计起点） | 11/13 = 84.6% | 11/13 = 84.6% |
| **S2**：L3-c 接通（审计终点） | **10/13 = 76.9%** | 11/13 = 84.6% |

**两个都是坏消息：**
1. 接通 L3-c 后，dedupe 把收益变成负数（11 → 10）。
2. 修好 dedupe 后，接通 L3-c 也只是回到 11/13，**净收益 0**。

**所以本轮最反直觉的结论是：把 L3-c 修通，对这份 GT 没有正向收益。**
原因是这 4 个查询的 GT 文档全部已经被 L1/L2 的确定性通道找到，
L3-c 只能贡献额外的非 GT 候选（实测「登录 鉴权」多了 `安全设计.md`、`概述.md`）。

> **这不代表 L3-c 不该修**——它修的是"通道完全不通"这个正确性问题，
> 且对 L1/L2 覆盖不到的任务（没有 files、模块名也不匹配）是唯一出路。
> 但它证明了：**在知识层语料上，投入词法/语义召回之前，应该先把确定性通道的覆盖率（45.7%）补上。**

### A3c 设计文档与实现的两处不一致

1. **D3 语义被放大**：P1-DESIGN §4.2 的 D3 是「卡片与页面讲**同一主题**时留卡片」，
   实现 `index.mjs:20-36` 变成「任意两个文件的 basename 相同就留一个」——把"同主题跨形态"放大成"同名跨模块"。
2. **`superseded_by` 字段不存在**：设计 §4.2 要求"被 D3 剔除的页面必须出现在 `gap.omitted` 里并带 `superseded_by`"，
   实测 `gap.items` 里 `reason` 含 `superseded` 的条目 **0 条**（`test/prepare-gap.test.mjs:89/207`
   还断言「superseded 不进 items」）。**这是设计文档与实现的直接冲突，按要求报告而不静默取舍。**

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

### A9 BM25 / RRF 的实测结论（新增，见 §6.4）

审计期间工作区落地了 `lib/vector-rank.mjs` + `lib/vector-bm25.mjs`，使 `search()` 可切换三种算法。
同一份 GT 实测：`tfidf` 46.2% / `bm25` 23.1% / `hybrid` 38.5%。
**默认仍是 `tfidf`，行为未变。** BM25 的唯一正面效果是把 yaml 挤出 top5（2/20 → 0/20），
但那用一行语料过滤就能做到（且已在 `c56269f` 做了）。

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
| §6.4 三算法对照 | `search(T, q, {topN, algorithm: "tfidf"\|"bm25"\|"hybrid"})` |
| P0-1 通道失效 | `loadUnits(T)` 的 path 集合 vs `search(T,q,{kind:"wiki"})` 的 hit.path 集合，求交集大小 |
| P0-4 dedupe 伤害 | `loadUnits(T)` 66 个 Unit → 复刻 `index.mjs:20-36` 的 `dedupeByTopic` → 21 个 |
| A3b 2×2 矩阵 | 复刻 `prepare` 的阶段 2.5/3/4，分别开关「L3-c 候选」与「dedupe」 |
| P0-3 stdout 污染 | `spawn("node",["server.mjs"])`，发 `initialize`+`tools/call`，逐行 `JSON.parse` stdout |
| P1-2 新鲜度 | 写新文件 → `search` → `ensureFresh` → `search` |
| P1-5 增量 vs 全量 | `ensureFresh(T)` vs `ensureFresh(T,{force:true})` 计时与计数 |
| Q12 版本机制 | `PRAGMA table_info(chunks)`；`grep -rn 'migrat\|schema_version' vector.js lib/vector-*.mjs` |

> 本轮所有探针脚本写在 `/tmp` 并已删除，仓库内无残留。
