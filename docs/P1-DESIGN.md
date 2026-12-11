# P1 设计书：三级上下文供给架构（`kb_prepare`）

> **状态标记（2026-12-12 文档清点）**：设计**仍有效**（`kb_prepare` 已按本文落地并在用），但正文有两处已与代码不符，**以代码为准**：① §1 的阶段 1~6 未包含后来落地的全量注入（`lib/prepare/full-inject.mjs`）与漂移检测（`lib/prepare/drift.mjs`）；② §2.5「本阶段没有真正的语义能力」只对 L3/L4 成立（两者显式 `semantic:false`），而 `kb_search` 已接入语义重排（`lib/vector-semantic.mjs`）。本文被 4 个模块注释引用，**路径不要改**。另：本文正文引用的 `docs/READONLY-AUDIT-R2.md` 与 `docs/P0-DELIVERY.md` 已移到 `docs/archive/2026-12-01-*.md`（内容未改）。

> 状态：**仅设计，未写任何实现代码。** 本文不含任何 `.mjs` 业务模块。
> 日期：2026-12-01
> 依据材料：`docs/ARCH-REVIEW.md`（第一轮核对）、`docs/READONLY-AUDIT-R2.md`（第二轮只读核查）、`docs/P0-DELIVERY.md`（P0 交付）、`AGENTS.md`（项目级规则）
> 目标读者：后续实施本设计的 AI。**本文的每个设计决定都附带理由与实测依据，照着写代码时不要只抄结论。**

---

## 〇、本文的定位与阅读顺序

### 0.1 要解决的问题（一句话）

`kb_search` 是**无结构词袋 top-k**：它不理解 `_index.yaml` 的模块树、不理解卡片 `scope`、不理解 `source_files` 的确定性映射，
所以「知识供给」退化为「猜关键词」。P1 要做的不是重写检索，而是**把已经写进知识库但从未被读取的结构化信号接进供给链路**，
并给这次供给一个**可解释的预算与缺口报告**。

### 0.2 为什么必须有 `gap`

> 引用 `docs/ARCH-REVIEW.md` §三修正 2：**`gap` 不是「没搜到」，而是「知道有但没给」。**

这条是整套设计的底线。没有 `gap`，agent 无法区分三种完全不同的处境：

| 处境 | agent 应有的反应 | 如果没有 gap 会怎样 |
|---|---|---|
| 知识存在，但预算不够 | 提高预算或单独 `kb_read_knowledge` | 以为知识库就这么多，凭印象改代码 |
| 系统根本没建立映射 | 直接读源码取证 | **以为项目没有这方面知识** |
| 知识可能过期 | 回源码核实后再用 | 拿过期结论当事实 |

第二种是最危险的，而它恰恰是**最高频**的（覆盖率 45.7%，见 §1.3）。

### 0.3 术语表（全文统一，勿混用）

| 术语 | 含义 | 数据来源 |
|---|---|---|
| **知识单元 / unit** | 一次供给的最小完整单位 = 一个完整文件（一张卡片 或 一个 wiki 页面 或 一段记忆） | `wiki/knowledge/**/*.md`、`wiki/{zh,en}/content/**/*.md`、`wiki/memory/*.md` |
| **产物 / product** | 同上，沿用现有代码里的叫法（`lib/products.mjs` 的 `product` 字段） | 同上 |
| **tier** | 优先级层级，由 `category` 映射而来：`HIGH` / `NORMAL` / `LOW` | §4.1 |
| **候选 / candidate** | 某一级检索命中的单元，尚未经过预算筛选 | §2 |
| **required** | 知识维护者**显式标记**的必读单元（未来字段 `required: true`） | §7 |
| **advisory** | 高风险类知识（`HIGH` 层）未完整供给时的**警示**，不是阻断 | §7.1 |
| **mapping_missing** | 有源码文件、但 `buildSourceMap` 查不到任何产物 | §6.2 |

**`required` 与 `advisory` 是两个不同概念，不能合并**——理由见 §7.1。

---

## 一、数据流

### 1.1 总体链路

```
kb_prepare(task, budget, files?, lang?, verify?)
  │
  ├─[阶段 0] 参数归一化与预算解析 ............... §5.2
  │    输入: task: string, budget: {max_tokens, max_items, max_item_tokens}, files?: string[]
  │    输出: ctx = { targetPath, task, files, budget, lang, verify }
  │
  ├─[阶段 1] 知识库可用性探测 ................... §9
  │    输入: ctx.targetPath
  │    输出: kbState = { ok, langResolved, indexYaml?, moduleYamls?, snapshot?, errors[] }
  │    失败即降级（不是失败）：index_unavailable / index_permission_denied / ...
  │
  ├─[阶段 2] 分级检索，产出候选集 ................ §2
  │    输入: ctx + kbState
  │    输出: candidates: Unit[]（带 why / tier / score / source）
  │    五级依次执行，任一级「已足够」即停止（判据见 §2.6）
  │
  ├─[阶段 3] 去重与过滤 ......................... §4.2 / §4.3
  │    输入: candidates
  │    输出: deduped: Unit[]（同主题 zh/en 只留一份；明显不相关已剔除）
  │
  ├─[阶段 4] 预算分配 ........................... §5.4
  │    输入: deduped + ctx.budget
  │    输出: { provided: Unit[], omitted: Unit[], tierStatus, used }
  │
  ├─[阶段 5] gap 组装 + required/advisory 判定 ... §6 / §7
  │    输入: 阶段 1~4 的全部中间结果
  │    输出: gap: Gap
  │
  └─[阶段 6] 渲染返回 ........................... §6.4
       输出: PrepareResult（JSON，见 §6.4 完整示例）
```

### 1.2 每个阶段的输入输出（实施时按此签名写函数）

| 阶段 | 建议函数名 | 输入 | 输出 | 是否可失败 |
|---|---|---|---|---|
| 0 | `normalizeBudget(raw)` | 原始参数 | `{max_tokens, max_items, max_item_tokens, _clamped: string[]}` | 否，永远给合法值 |
| 1 | `probeKnowledgeBase(ctx)` | ctx | `kbState` | 否，失败写进 `kbState.errors` |
| 2 | `collectCandidates(ctx, kbState)` | ctx + kbState | `{candidates, levels: LevelTrace[]}` | 否 |
| 3 | `dedupeAndFilter(candidates, ctx)` | candidates | `{kept, dropped}` | 否 |
| 4 | `allocate(kept, budget)` | kept + budget | `{provided, omitted, tierStatus, used}` | 否 |
| 5 | `buildGap(...)` | 全部中间结果 | `Gap` | 否 |
| 6 | `render(...)` | 全部 | `PrepareResult` | 否 |

**设计决定：整条链路不抛异常。** 理由：`kb_prepare` 是 agent 的**第一个动作**，它失败等于 agent 无从下手。
所有可预期的失败（索引不存在、`_index.yaml` 缺失、某张卡 front matter 损坏）都必须降级为 `gap` 或 `warnings`，
让 agent 拿到「部分知识 + 明确缺口」继续工作，而不是拿到一个异常后被迫裸奔。
**唯一的例外是参数非法**（如 `targetPath` 为空），那属于调用方错误，应当明确报错。

### 1.3 关键输入：为什么 `mapping_missing` 会是最高频 gap

> 引用 `docs/READONLY-AUDIT-R2.md` §核查 1：**映射准确率 100%，覆盖率 45.7%**（62 条映射全部有效，138 个源码只覆盖 63 个）。

本次设计复核了这条数据，并进一步拆开了「一个文件命中 12 个产物」的构成（实测见 §3.4）：

| 命中来源 | 条数 | 合计 tokens |
|---|---|---|
| 卡片 `source_files` 直接命中 | 6 | 2599 |
| 卡片 `scope: "**"` 全域命中 | 2 | 903 |
| 卡片 `scope` 目录前缀命中 | 1 | 442 |
| wiki 页面 `<cite>` 命中 | 6 | 6278 |
| **合计** | **15** | **10222** |

**这意味着：给定 `internal/config/config.go`，理论可命中 15 个产物共 10222 tokens，而默认预算是 2000。**
「不截断正文」原则下最多只能给 1~2 篇。所以「找到但给不了」不是异常，是**常态**——
`gap` 是主路径，不是错误分支。这一点决定了 §5、§6 的全部设计取向。

### 1.4 与现有 `kb_search` 的关系（不是替代，是分工）

| 工具 | 输入 | 何时用 | 是否查知识库结构 |
|---|---|---|---|
| `kb_prepare` | task 文本 + 可选 files | **任务开始时**，一次 | ✅ `_index.yaml` / `scope` / `source_files` / `category` |
| `kb_search` | query 关键词 | 任务中途补查、或 `kb_prepare` 报 gap 后取证 | ❌ 纯词袋 |
| `kb_read_knowledge` | relPath | 读 `kb_prepare` 列在 `gap` 里的具体文档 | ❌ |

**保留 `kb_search` 的理由**：`kb_prepare` 解决「任务开始时给什么」，但任务执行中 agent 会冒出新问题（「这个错误码在哪定义的」），
这时它需要的是一次快速词袋检索，而不是重跑整套供给链路。**两者不重叠，不要试图合并。**

---

## 二、检索顺序（分级降级）

### 2.1 总原则

> 顺序即置信度：**确定性信号优先，概率性信号兜底**。上一级命中足够就不进下一级，避免「语义兜底污染确定性结果」。

五级顺序（任务书已确认）：

```
L1 已知文件路径  →  buildSourceMap 确定性映射        （置信度：确定）
L2 已知模块      →  _index.yaml 模块导航             （置信度：确定）
L3 明确关键词    →  精确匹配 / BM25 / 现有 TF-IDF    （置信度：高）
L4 自然语言模糊  →  语义辅助（当前 = TF-IDF 放宽）    （置信度：低）
L5 无法确定      →  返回候选领域，不假装完整召回      （置信度：无）
```

### 2.2 L1：已知文件路径 → `buildSourceMap`

**触发条件**：`files` 参数非空，**或** `task` 文本里能抽出形似路径的 token（见 §3.1 抽取规则）。

**做什么**：

```
srcMap = await buildSourceMap(targetPath)          // 复用，lib/products.mjs:44
for f of files:
    products = srcMap.get(f) ?? 后缀匹配兜底        // 复用 mapAffected 的匹配语义
    for p of products:
        candidates.push({ path: p, why: "source_files 命中 " + f, level: "L1", score: 1.0 })
```

**命中但为空（`products` 为空）时的关键动作**：

> ⚠ **这正是 `mapping_missing` 的判定点，绝不能当成「没找到」处理。**

```
if (!srcMap.has(f)) gap.mapping_missing.push({ file: f, hint: "该源码未被任何知识产物引用（覆盖率 45.7%）" })
```

**何时跳过 L1**：`files` 为空且 `task` 中抽不出路径 → 直接进 L2。**不猜测路径**（猜错会引入假确定性，比没有更糟）。

**为什么 L1 排第一**：`docs/ARCH-REVIEW.md` §1.2 实测「给定一个源码文件，直接列出相关知识产物，不需要猜」，
`docs/READONLY-AUDIT-R2.md` §核查 1 实测 62 条映射 100% 有效。**确定性信号的准确率是 100%，任何概率信号都不该排在它前面。**

### 2.3 L2：已知模块 → `_index.yaml` 模块导航

**触发条件**：L1 无命中（或 L1 命中数 < 下限），**且** `_index.yaml` 可读。

**做什么**（详见 §3）：`task` 文本 + L1 已命中的产物路径 → 反推候选模块 → 取该模块 `scope` 覆盖的卡片 + `depends_on` 1 跳。

**何时跳过 L2**：`_index.yaml` 不存在或解析失败 → 记 `gap.index_unavailable`，进 L3。
**不因为 L2 失败就整体失败**——这是 `docs/READONLY-AUDIT-R2.md` §核查 6 指出的现状缺陷（「现在 `openDb` 抛错就是抛错」），P1 必须改成降级。

### 2.4 L3：明确关键词 → 精确匹配 / BM25 / 现有 TF-IDF

**触发条件**：L1+L2 合并后候选数 < `max_items`（还有空位），**且** `task` 能抽出关键词。

**三级内部顺序**（同一级里的三档，由严到宽）：

| 档 | 实现 | 何时用 | 说明 |
|---|---|---|---|
| L3-a 精确匹配 | 对单元标题（卡片 `name` / 页面首行 `# ` 标题 / 记忆 `## 主题`）做**全等或包含**匹配 | 任务里出现 `internal/config`、`config.go`、`安全设计` 这类明确标识符 | 零误报，优先 |
| L3-b BM25 | **本阶段不实现**，见 §12.1 | — | 推迟 |
| L3-c 现有 TF-IDF | 直接调 `vector.search(targetPath, query, {topN, kind:"wiki"})`（`vector.js:162`） | 前两档都没命中 | **必须显式 `kind:"wiki"`，把源码排除**，见下 |

> ⚠ **必须排除 `kind="source"`**：`docs/BRIEFING-for-GPT.md` §附录 A.1 实测「每次检索 5 个名额里，有 3~5 个被源码占走，知识产物几乎没机会出现」。
> P0 已把检索只读化，但**没有分离知识层与源码层**。P1 的 L3 必须强制 `kind="wiki"`，源码层由 L5 的「候选领域」或 agent 自己 `grep` 承担。

**关键词抽取规则**（L3 的唯一输入来源）：

```
tokens = [
  ...task.match(/[a-zA-Z0-9_./-]{3,}/g),        // 英文标识符 / 路径 / 文件名
  ...task.match(/[\u4e00-\u9fff]{2,6}/g),        // 中文词组（2~6 字，过长切分）
]
// 停用词表：本项目固定一份（"如何/怎么/为什么/是否/请/帮我/需要/修改/实现"…）
```

**为什么不复用 `vector.js` 的 `tokenize`**：`tokenize` 产出中文**单字 + 二元组**（`lib/vector-text.mjs:18`），
用于 TF-IDF 打分是对的，但用于「L3-a 精确匹配标题」会把「配置」切成「配/置/配置」，
产生大量伪命中。**两套分词，用途不同，不要合并。**

### 2.5 L4：自然语言模糊描述 → 语义辅助（兜底）

**触发条件**：L1~L3 合并后仍 < `max_items`，**且** `task` 长度 ≥ 8 字（太短的 query 进 L4 只会噪声）。

**做什么**：本阶段**没有真正的语义能力**（embedding 探测实测全部失败，见 `docs/BRIEFING-for-GPT.md` §2.3）。
L4 的实质是：**把 L3-c 的 TF-IDF 结果放宽门槛**——不做分数阈值过滤（绝对阈值会随语料规模失效，
`docs/BRIEFING-for-GPT.md` §4.3 已用受控实验证实），而是取 top-20，交给 §3.2 的 `scope` 校验去伪。

**设计决定：L4 的候选一律标记 `confidence: "low"`，并在返回里写明「以下为模糊匹配，需自行核实」。**
理由：`AGENTS.md` §2.6 要求「不得假装掌握被省略的知识」，反向同理——**也不得假装模糊匹配是确定的**。

**何时跳过 L4**：`task` 已被 L1/L2 完全满足（候选数 ≥ `max_items`）→ 跳过。**不做「多给一点总没错」**，那正是上下文膨胀的来源。

### 2.6 L5：无法确定 → 返回候选领域，不假装完整召回

**触发条件**：L1~L4 全部跑完后 `provided.length === 0`。

**做什么**：返回**领域列表**（`_index.yaml` 的模块 `title` + 每模块的卡片数），而不是空数组。

```json
{
  "provided": [],
  "gap": {
    "reason": "not_found",
    "hint": "未能从任务描述中定位知识。项目知识库覆盖 13 个领域，可用 kb_prepare 带 files 或更具体的 task 重试",
    "candidate_domains": [
      { "module": "配置系统", "title": "配置系统与参数词典", "cards": 4, "tokens": 1077 },
      { "module": "核心框架与HTTP层", "title": "核心框架与 HTTP 层", "cards": 4, "tokens": 1421 }
    ]
  }
}
```

**为什么这不是「失败」**：空结果 + 领域列表 = 「我不知道你指哪个，但这是我能提供的地图」。
空结果 + 空 gap = 「项目没有这方面知识」——后者是**谎言**，因为系统根本不知道有没有。
这是 `docs/ARCH-REVIEW.md` §三修正 2 的直接推论。

### 2.7 级与级之间如何传递候选

**设计决定：候选集是「追加式累加」，不是「逐级替换」。** 理由：L1 的确定性命中不该被 L3 的词袋结果冲掉。
但如果累加后不去重，同一篇文档会被 L1 和 L3 各加一次——所以每级追加时**按 `path` 去重，保留最早（置信度最高）的来源**。

```
levelTrace = []          // 每一级的命中数，最终进返回值的 trace 字段（可解释性）
seen = new Map()         // path -> candidate（首次写入者胜）
function push(cand, level) {
  if (seen.has(cand.path)) return           // 保留高置信来源，不覆盖
  seen.set(cand.path, { ...cand, level })
}
```

**停止判据（三选一，先到先停）**：

1. `seen.size >= budget.max_items * 3` —— 候选足够多了，再扩也进不了预算（`*3` 是给 §4.3 过滤留余量）
2. `usedTokens(seen) >= budget.max_tokens * 2` —— token 已足够覆盖两倍预算
3. 五级跑完

**为什么是「停」而不是「继续跑完」**：每一级都有 IO 成本（L1 要扫全部产物、L3-c 要读整个索引表）。
停得早 = 快；停得晚 = 全。用「预算的 2~3 倍」作停止线，是**用预算本身替代绝对阈值**，
与 `docs/BRIEFING-for-GPT.md` §五机制 3 的结论一致（「问题不在排序质量，而在于没有任何机制根据规模调整返回策略」）。

### 2.8 各级触发/跳过条件速查表

| 级 | 触发 | 跳过 | 命中后 | 未命中后 |
|---|---|---|---|---|
| L1 | `files` 非空 或 task 含路径 | 无文件且无路径 | 追加候选，score=1.0 | 有文件无映射 → `mapping_missing`；无文件 → 静默进 L2 |
| L2 | L1 候选 < max_items 且 `_index.yaml` 可读 | `_index.yaml` 缺失/损坏 | 追加候选（含 depends_on 1 跳） | 记 `index_unavailable` 进 L3 |
| L3 | L2 后候选 < max_items 且有关键词 | 候选已够 / 无关键词 | 追加候选 | 进 L4 |
| L4 | L3 后候选 < max_items 且 task ≥ 8 字 | 候选已够 / task 太短 | 追加候选（`confidence: low`） | 进 L5 |
| L5 | `provided === 0` | 已有供给 | — | `not_found` + 领域列表 |

---


## 三、模块导航策略

### 3.1 从 `task` + `files` 识别候选模块

**四条识别通道，按置信度从高到低**（结果合并，命中同一模块取最高置信来源）：

| 通道 | 输入信号 | 判定方式 | 置信度 |
|---|---|---|---|
| N1 文件反推 | `files` 参数 | 文件路径落在模块 `scope` 内 → 该模块 | 高（确定） |
| N2 产物反推 | L1 命中的产物路径 | 产物位于 `knowledge/{lang}/<模块目录>/` → 该模块 | 高（确定） |
| N3 标题匹配 | `task` 文本 | `task` 含模块 `title` 或 `key` 的任一 2 字以上片段 | 中 |
| N4 scope 片段 | `task` 文本 | `task` 含模块 `scope` 里的路径片段（如 `internal/config`、`config`） | 中 |

**实测验证（N2 通道）**：`knowledge/zh/<模块目录>/` 的目录名与 `_index.yaml` 的模块 key **12/13 完全一致**，
唯一例外是 `横切主题`——它有 6 张卡片（安全/外部集成/错误处理/术语/视觉/构建），**但不在 `_index.yaml` 的模块列表里**。

```
卡片目录: {RCON协议:4, 云更新:4, 内嵌前端:4, WebSocket基础设施:4, 内网穿透:4, 定时任务:4,
          实例与进程管理:4, 文件管理:4, 核心框架与HTTP层:4, 横切主题:6, 游戏环境安装:4,
          诊断引擎:4, 配置系统:4}                        ← 13 个目录
_index 模块 key: 12 个（不含根 ''）
不在 _index 里的卡片目录: ['横切主题']
```

**设计决定：`横切主题` 必须是「隐式模块」。**
理由：它是 6 张跨模块约定卡片的容器（安全/外部集成/错误处理/术语/视觉/构建），而这三类恰恰是 `HIGH` 层的主体。
如果导航只认 `_index.yaml` 的 12 个 key，**`HIGH` 层的 3 张卡会全部漏掉**——这是致命的。
实现上：模块表 = `_index.yaml` 的 modules **∪** 卡片目录集合，后者补进来的模块标记 `implicit: true`
（无 `depends_on`、无 `scope`，只能通过 N2 通道命中）。

### 3.2 `scope` 字段如何参与匹配

> 现状：`docs/READONLY-AUDIT-R2.md` §核查 3 实测「`scope` 54/54 都有，但没有任何代码读它」
> （`lib/products.mjs:34-41` 的 `frontMatterSources` 只解析 `source_files`）。

**`scope` 的四种写法，必须分别处理**（实测全部存在）：

| 写法 | 实测出现 | 匹配语义 | 例子 |
|---|---|---|---|
| `"**"` | 3 张卡（业务术语表/安全设计/错误处理与日志） | 全域，**但必须降权**（见下） | — |
| 目录前缀 `"internal/config/"` | 12 个模块 scope **全部是这种** | **前缀匹配**，不是 glob | `internal/config/config.go` 命中 |
| glob `"internal/config/**"` | 12 个模块的**卡片** scope 用这种 | 标准 glob | — |
| 精确文件 / 裸文件名 | `internal/api/handlers_frp.go`、`Makefile` | 全等或后缀匹配 | 根模块 scope |

> ⚠ **实现陷阱（本次实测确认，必须写进代码注释）**：
> `lib/glob.mjs` 的 `globToRegExp("internal/config/")` 产出 `/^internal\/config\/$/`，
> 对 `internal/config/config.go` **返回 false**。而 `_index.yaml` 里 12 个模块的 scope **全部以 `/` 结尾**。
> 如果直接复用 `globToRegExp`，**模块 scope 会 100% 失配**——这是一个「看起来接通了、实际一条都没命中」的静默失败。
>
> **必须做归一化**：`scope.endsWith("/")` → 转成 `scope + "**"` 再匹配。
> 这条要有单测钉死（见 §11 步骤 2）。

**`scope: "**"` 必须降权的理由**：
「命中所有文件」不是相关性信号，是「作者没写具体 scope」的信号。
实测 3 张全域卡片合计 1495 tokens（业务术语表 449 / 安全设计 592 / 错误处理与日志 454），
若按正常分数，它们对**任何**任务都命中，等于给每次供给强制加 1495t 固定税。

**规则**：全域 scope 命中时 `score *= 0.6`（常量 `GLOBAL_SCOPE_PENALTY`）。
**不直接排除**——因为安全/错误处理确实应当常驻（它们是 `HIGH` 层），降权只影响「层内排序」，不影响「是否进入该层」。

### 3.3 `depends_on` 如何使用（限深 1 跳 + 限扇出）

**方向**：只做**正向**展开（`A depends_on B` → 改 A 时带出 B 的知识），不做反向。
> 依据：`docs/READONLY-AUDIT-R2.md` §核查 2 用真实 import 验证过方向正确（9 个 `depends_on` 中 8 个能在 `import` 里找到对应包）。
> 反向（谁依赖我）扇出同样不可控（本次实测「谁 depends_on 配置系统」= 4 个模块），
> 且「谁受影响」更适合交给 `grep` 或 `kb_graph_query`。

**为什么必须限深 1 跳——本次实测比 R2 记录的更严重**：

| 起点模块 | depends_on 1 跳 | depends_on 2 跳 | dep+related 1 跳 | dep+related 2 跳 |
|---|---|---|---|---|
| 配置系统 | **1**（仅自身） | 1 | 3 | **12** |
| 核心框架与HTTP层 | **10** | 11 | **12** | 12 |

（模块总数 13，含根 `''`）

**两个结论**：

1. `related_to` 一旦参与，**1 跳就吃掉 12/13**，2 跳全满 → `related_to` 只作提示，绝不自动展开。
2. **仅 `depends_on` 从枢纽模块出发，1 跳就已经 10/13（77%）**——比 R2 记录的「2 跳扩 11 个」更早失控。
   → **限深 1 跳是必要条件，但不充分；还必须限扇出。**

**设计决定：`MAX_DEPENDS_FANOUT = 3`（可配）。**
取模块 `depends_on` 时若超过 3 个，按「该依赖模块被 `files`/`task` 命中的次数」降序截断，
其余写进 `gap.hint`（**不静默丢**）。

> 为什么是 3：实测 `核心框架与HTTP层` 有 9 个依赖，全展开后 1 跳 10 个模块，
> 每模块 4 张卡 ≈ 1400t → 总约 14000t，是默认预算 2000 的 7 倍。
> 3 个依赖模块 × 4 卡 × 349t(中位) ≈ 4200t，仍是预算的 2 倍——
> **在预算机制下会自然裁到 1~2 篇**。扇出上限的作用是「防止检索阶段做无用功」，最终裁量权在 §5。

**`depends_on` 的耦合强度**：`docs/READONLY-AUDIT-R2.md` §核查 2 指出
「`internal/api` 引用 `config` 7 次、`updater` 2 次，但 `depends_on` 一视同仁」。
**本阶段不引入强度字段**（`docs/P0-DELIVERY.md` §六已定为「向后兼容的可选字段，非必做」）。
理由：强度需要读源码统计 import 次数，成本不低，而当前瓶颈是**覆盖率 45.7%**，不是强度精度。
**先修分母，再修精度。**

### 3.4 一个文件映射到 12 篇时如何筛选

> `docs/ARCH-REVIEW.md` §1.2 实测：「`internal/config/config.go` → 12 个知识产物
> （3 张横切卡片 + 4 张配置系统卡片 + 5 个 wiki 页面）」。

**本次复核发现 R2 §核查 3 的「7 张卡片」模拟只是子集。完整扇出实测如下**（`internal/config/config.go`）：

| 来源 | 数量 | 明细 | 合计 tokens |
|---|---|---|---|
| A. 卡片 `source_files` 命中 | 6 | 安全设计 592 / 第三方登录接入 744 / 配置系统技术栈 183 / 配置系统架构 347 / 配置系统概述 489 / 配置系统编码规范 244 | 2599 |
| B. 卡片 `scope: "**"` 命中（不含 A） | 2 | 业务术语表 449 / 错误处理与日志 454 | 903 |
| C. 卡片 `scope` 前缀命中（不含 A） | 1 | 零依赖与构建发布 442 | 442 |
| D. wiki 页面 `<cite>` 命中 | 6 | 开发指南 881 / 安全设计 984 / 本地持久化 802 / 整体架构 1038 / 第三方登录 1392 / 项目概述 1181 | 6278 |
| **合计** | **15 个产物** | — | **10222** |

**这是默认预算（2000）的 5.1 倍。** 所以「12 篇怎么筛」不是边界情况，而是**默认路径**。

**A/D 与 B/C 来自不同的检索级，实现时必须分清**：

- **A + D 来自 L1**（`buildSourceMap`）：它对 `knowledge/**` 读 front matter 的 `source_files`，
  对 `zh|en/content/**` 读 `<cite>` 里的 `file://`（`lib/products.mjs:47-49` 同时扫这两类）。
  所以 L1 对 `config.go` 一次返回 **12 个产物**（6 卡 + 6 页），**不是 6 个**。
- **B + C 来自 L2**（模块导航）：这 3 张卡的 `source_files` **都不含** `config.go`，
  它们靠卡片级 `scope`（`"**"` 或 `internal/**`）命中，属于 §3.2 的 `scope` 匹配。
  其中「配置系统」模块的 4 张卡虽然 scope 也命中，但已在 L1 出现过 → 被 D1 去重保留 L1 来源。

**筛选级联（严格按此顺序，前一级裁掉的进 `gap`，不进下一级）**：

```
① 分层        category → tier（§4.1）                      6 卡 → HIGH 3 / NORMAL 2 / LOW 1；6 页 → NORMAL
② 同主题去重  zh/en 归并 + 卡片 vs 页面 basename 撞名（§4.2）  D 中「安全设计」页与 A 中「安全设计」卡撞名 → 留卡片
③ 空壳剔除    source_files 全部不存在 → 剔除（§4.3 F3）        当前数据无空壳
④ 超长剔除    tokens > max_item_tokens(1200) → 剔除            D 中的「第三方登录」1392t 会触发（页面，非卡片）
⑤ 模块配额    同模块同层最多 2 篇（§4.3）                      当前数据几乎不触发（见下）
⑥ 层间单调    高层有遗漏 → 低层全跳过（§5.4）                  决定最终给谁
⑦ 预算填充    层内按 score 降序贪心（§5.4）
```

**关于 ⑤ 模块配额，必须诚实说明**：实测 13 个卡片目录里，除 `横切主题` 6 张外都是 **4 张/模块**，
且 4 张分属 4 个不同 `category`（技术栈/架构设计/概述/编码规范）→ **天然分散在 3 个不同层**。
所以「同模块同层最多 2 篇」在当前数据下**几乎不触发**。
它是为「未来某模块写了 8 张同类卡片」准备的防御，**不要把它当成筛掉 12 篇的主力**——主力是 ①⑥⑦。

**最终结果（budget = 2000 / 5）**：

```
HIGH:   第三方登录接入 744  (score 1.0, 具体 scope)
        安全设计      592  (score 0.6, 全域 scope 降权)
        错误处理与日志 454  (score 0.6, 全域 scope 降权)   → 累计 1790
NORMAL: 配置系统概述 489 → 2279 > 2000 ✗
        配置系统架构 347 → 2137 > 2000 ✗
        零依赖与构建发布 442 → 2232 > 2000 ✗
        6 个 wiki 页面 802~1392 → 全部 ✗（其中「第三方登录」1392t 另被 max_item_tokens 剔除）
LOW:    因 NORMAL 有遗漏 → 整层跳过（层间单调熔断）：编码规范 244 / 技术栈 183 / 业务术语表 449 全部 ✗
结果: 3 篇 / 1790 tokens / 利用率 89.5%
      gap.omitted 11 篇 + gap.notes 1 篇（安全设计页面被同主题去重，superseded_by 卡片版）
      15 个产物 = 3 供给 + 11 omitted + 1 notes ✓ 账目自洽
```

对比 `docs/READONLY-AUDIT-R2.md` §核查 3 的模拟（「第三方登录 744 + 安全设计 592 + 配置系统概述 489 = 1825」）：
**R2 的切分把 HIGH 层的 `错误处理与日志`(454) 跳过了，却给了 NORMAL 层的 `配置系统概述`(489)** ——
这正是 §5.4 要修掉的缺陷。

---

## 四、知识选择与排序

### 4.1 `category` → `tier` 映射表

> 依据：`docs/READONLY-AUDIT-R2.md` §核查 3 的 category 分布实测（10 类，54 张卡，18837 tokens）。
> R2 只给了 6 类的映射，**本次补全剩余 4 类**，否则遇到未列出的 category 没有行为定义。

| category | 张数 | 总 tokens | 平均 | **tier** | 理由 |
|---|---|---|---|---|---|
| 安全 | 1 | 592 | 592 | **HIGH** | 改错即安全事故 |
| 外部集成 | 1 | 744 | 744 | **HIGH** | 跨系统契约，改错难回滚 |
| 错误处理 | 1 | 454 | 454 | **HIGH** | 影响可观测性与故障恢复 |
| 模块架构 | 12 | 4671 | 389 | **NORMAL** | 理解模块必读 |
| 模块概述 | 12 | 6205 | 517 | **NORMAL** | 理解模块必读 |
| 构建 | 1 | 442 | 442 | **NORMAL** | **本次新增**：改构建会挂发布，但非安全类 |
| 技术栈 | 12 | 2238 | 187 | **LOW** | 查阅型，可后置 |
| 编码规范 | 12 | 2611 | 218 | **LOW** | 查阅型，可后置 |
| 术语 | 1 | 449 | 449 | **LOW** | **本次新增**：纯参考，且全域 scope |
| 视觉 | 1 | 431 | 431 | **LOW** | **本次新增**：只对前端模块有意义 |
| *（未知/缺失）* | — | — | — | **NORMAL** | **本次新增**：未知类别既不升也不降 |

**为什么未知类别取 NORMAL 而不是 LOW**：
取 LOW 会让新类别（比如将来加「数据模型」「并发模型」）被静默降到最底层，然后被层间单调熔断整层跳过——
**新知识写进去等于没写**，这是最难发现的一类故障。取 NORMAL 是「中性地参与竞争」，最多浪费一点预算。

**为什么 `required` 不从 category 推导**（与 `docs/READONLY-AUDIT-R2.md` §核查 6 的建议相反）：

R2 建议 `const REQUIRED_CATEGORIES = new Set(["安全","外部集成","错误处理"])` 直接推导 `required`。
**本设计不采纳**，理由有三：

1. **会把「风险等级」与「必读性」混为一谈。** `安全设计` 对「改 CSS 颜色」的任务并非必读。
   `category` 表达的是**知识类型**，不是**本次任务的必读性**——两者不是同一个维度。
2. **一旦 `required` 被推导就会触发阻断语义**（§7）。用 `category` 自动推导阻断，等于
   「任何涉及 config 的任务只要预算不够就阻断」——在覆盖率 45.7% 的现状下会频繁误阻断，agent 会学会忽略它。
3. **任务书已定：第一版不从 category 自动推导 required。** 本文遵循。

**替代方案**：`HIGH` 层未完整供给时返回 **advisory 警示**（不是阻断），详见 §7.1 与 §5.5 的 E2。

### 4.2 去重策略

**三种去重，判定键各不相同**：

| # | 场景 | 判定键 | 保留谁 | 理由 |
|---|---|---|---|---|
| D1 | 同一路径被多级命中 | `path` 全等 | 保留**最早**（置信度最高）的来源 | L1 确定性 > L3 词袋，不能被覆盖 |
| D2 | 同一主题的 zh/en 版本 | 路径**去掉语言段**后全等（`knowledge/zh/X/概述.md` → `knowledge/X/概述.md`） | 保留 `lang` 指定的版本 | 见 §8 |
| D3 | 卡片与页面讲同一主题 | **basename 全等**（`安全设计.md` 卡片 vs `安全设计.md` 页面） | 保留**卡片**，页面进 gap 并注明 | 卡片是高密度单元，先给精华；细节让 agent 按需读页面 |

**D3 的实测依据**：`internal/config/config.go` 同时命中卡片 `knowledge/zh/横切主题/安全设计.md`（592t）
与页面 `zh/content/安全设计/安全设计.md`（984t）。同一主题供给两份 = 浪费 984t，且内容重叠。

**D3 必须双向可追溯**：被 D3 剔除的页面**不能只是消失**，必须出现在 `gap.omitted` 里并带
`superseded_by` 指向卡片。否则 agent 会以为项目没有详细版页面。

### 4.3 过滤明显不相关的知识

**五条剔除规则，每条都必须写明「剔除后进哪个 gap 字段」**：

| 规则 | 判定 | 剔除后 |
|---|---|---|
| F1 语言不符 | 请求 `lang=zh`，单元在 `en/` 且无 zh 版本 | `gap.lang_missing`（**不是静默丢**，§8） |
| F2 超长 | `tokens > budget.max_item_tokens` | `gap.omitted` + `reason: "item_too_large"` |
| F3 空壳 | 单元的 `source_files`/`<cite>` 引用**全部**不存在于源码树 | `gap.warnings` + `reason: "stale_product"` |
| F4 零相关 | 来自 L3-c/L4（词袋）且 `task` 关键词与单元**标题**零重叠 | 直接丢，不进 gap |
| F5 同主题重复 | D2/D3 命中 | `gap.omitted` + `superseded_by` |

**F3 必须复用 `kb_cleanup` 的判据，不能新写一套**：`lib/tools/admin.mjs:23` 的判定是
`p.refs.length > 0 && !p.refs.some(exists)`（有引用且引用全部不存在 → 空壳）。
两处不同源会出现「`kb_cleanup` 说它是空壳、`kb_prepare` 却供给它」的矛盾。
建议把该判据抽成 `lib/products.mjs` 的 `isShellProduct(refs, existsFn)` 纯函数，两边共用。

**F4 为什么允许「不进 gap」**：`gap` 的语义是「知道有但没给」，而 F4 剔除的是
「检索器认为可能相关、但标题完全对不上」的噪声。把噪声列进 gap 会让 `omitted` 膨胀到几十条，
**反而让 agent 忽略真正的缺口**。这是**唯一**允许静默丢弃的类别，且必须在返回值的
`trace.filtered_low_confidence` 里体现计数。

---

## 五、Token 预算算法

### 5.1 三条核心规则

1. **只提供完整知识单元，绝不为满足预算而截断正文。**
   > 依据：`docs/ARCH-REVIEW.md` §三修正 3——「半篇比不给更危险，agent 会以为拿到了完整信息」。
2. **预算不足时整篇不返回 + 写进 `gap`。**
3. **层间单调：高层有遗漏，低层整层跳过。**（§5.4，本文相对 R2 的关键修正）

### 5.2 参数与默认值

```js
const DEFAULT_BUDGET = {
  max_tokens: 2000,       // 一次供给的 token 上限（硬约束）
  max_items: 5,           // 一次供给的单元数上限（硬约束）
  max_item_tokens: 1200,  // 单个单元的防御性上限（硬约束）
};
```

**参数归一化规则**（`normalizeBudget`，永不抛错）：

| 输入 | 处理 |
|---|---|
| 未传 | 用默认值 |
| `max_tokens` 小于最小 HIGH 单元 | **不自动放大**，走 §5.5 的 E1 分支 |
| `max_items <= 0` | 归一化为 1，`warnings` 记录 `clamped` |
| `max_item_tokens > max_tokens` | 归一化为 `max_tokens`（单个不可能比总量还大） |
| 非整数 / 负数 / NaN | 归一化为默认值，`warnings` 记录 |

### 5.3 token 估算公式（实测反推，可直接实现）

R2 的 tokens 数字（592/744/454/489/347/244/183）必须能复现，否则预算算法无法测试。
**本次反推验证了公式**：

```js
// 中文字符按 1 token，其余（ASCII/标点/空白/代码）按 4 字符 1 token
export function estimateTokens(text) {
  const cjk = (text.match(/[\u4e00-\u9fff]/g) || []).length;
  return Math.round(cjk + (text.length - cjk) / 4);
}
```

**逐文件验证（全部精确命中 R2 记录的数字）**：

| 文件 | chars | cjk | 公式结果 | R2 记录 |
|---|---|---|---|---|
| 安全设计 | 1322 | 349 | **592** | 592 ✓ |
| 第三方登录接入 | 1989 | 329 | **744** | 744 ✓ |
| 错误处理与日志 | 969 | 282 | **454** | 454 ✓ |
| 配置系统概述 | 1119 | 279 | **489** | 489 ✓ |
| 配置系统架构 | 833 | 185 | **347** | 347 ✓ |
| 配置系统编码规范 | 492 | 161 | **244** | 244 ✓ |
| 配置系统技术栈 | 481 | 84 | **183** | 183 ✓ |

**为什么不用 `chars/3` 或 `bytes/4`**：实测这两个公式对上述 7 个文件全部偏差 10%~25%
（如第三方登录：len/3 = 663、bytes/4 = 682，真值 744）。
预算算法依赖精确的 token 数，**公式错了会导致预算判断系统性偏松**（少算 = 多塞）。

**实现要求**：`estimateTokens` 必须是**纯函数、零依赖**，放独立小模块
（`lib/token-estimate.mjs`，约 15 行），并附上述 7 个数字的回归测试——
**这 7 个数字是唯一可验证的锚点，不要改成「大约」**。

### 5.4 预算分配算法（本文核心）

#### 为什么不能用「全局贪心」

> 来自 lead 的实测复现（yiqi-panel 真实数据，config.go 命中 7 张卡，budget = 2000/5）：
>
> ```
> 按 priority 排序后全局贪心填充：
>   HIGH 外部集成 744 ✓  →  744
>   HIGH 安全     592 ✓  → 1336
>   HIGH 错误处理 454 ✓  → 1790
>   NORMAL 模块概述 489 ✗（1790+489=2279 > 2000，跳过）
>   NORMAL 模块架构 347 ✗（2137 > 2000，跳过）
>   LOW 编码规范   244 ✗（2034 > 2000，跳过）
>   LOW 技术栈     183 ✓  → 1973   ← 低优先级小文件挤进来了
> ```
> **结果：两个 NORMAL 模块核心文档被跳过，一个 LOW 查阅型文档入选。**

budget = 1200/3 时更糟：744+592 = 1336 超预算 → 跳过 592（**安全设计**）→ 给 744+454 = 1198。
**「安全设计」这个 HIGH 文档反而没给，而这是最该给的。**

**根因**：全局贪心把「优先级」和「体积」混在同一个目标函数里，而**优先级是字典序，不是权重**。
高优先级的大体积被跳过、低优先级的小体积能塞进去——这是贪心在多约束下必然产生的「局部最优陷阱」。

#### 采用方案：分层配额 + 层间单调熔断（lead 方案 B 的强化版）

**伪代码**：

```
allocate(units, budget):
  # 1. 分层，层内全序排序（确定性要求，见下）
  tiers = { HIGH: sort(HIGH), NORMAL: sort(NORMAL), LOW: sort(LOW) }

  provided = []
  used = 0
  stopReason = null                 # 一旦置位，所有更低层不再填充
  tierStatus = {}

  for tier of [HIGH, NORMAL, LOW]:
      if stopReason:
          # 熔断：整层跳过，但每一篇都必须记下来（进 gap，不静默丢）
          # 注意 reason 用 "higher_tier_incomplete"，区别于 "max_tokens"（自己太大）
          skipped = tiers[tier].map(u => ({ unit: u, reason: "higher_tier_incomplete" }))
          tierStatus[tier] = { state: "skipped", reason: stopReason, skipped }
          continue

      taken, skipped = [], []
      for u of tiers[tier]:
          if provided.length >= budget.max_items:
              skipped.push({ unit: u, reason: "max_items" });        continue
          if used + u.tokens > budget.max_tokens:
              skipped.push({ unit: u, reason: "max_tokens" });       continue
          if u.tokens > budget.max_item_tokens:                      # F2 兜底
              skipped.push({ unit: u, reason: "item_too_large" });   continue
          taken.push(u); used += u.tokens

      provided.push(...taken)
      tierStatus[tier] = { state: skipped.length ? "partial" : "complete",
                           taken: taken.length, skipped }

      # 2. 层间单调熔断：本层有遗漏 → 低层不得填充
      if skipped.length > 0:
          stopReason = "higher_tier_incomplete"

  return { provided, used, tierStatus, stopReason }
```

**为什么「层内贪心」可接受，而「层间贪心」不可接受**：

- **层间**：`HIGH` 与 `LOW` 是**字典序**关系（安全约定永远优先于技术栈），任何跨层交换都是错的 → 必须熔断。
- **层内**：同一 `tier` 的单元**优先级相等**，唯一排序信号是 `score`（相关性概率）。
  此时「用同样的 token 换 2 篇小的 vs 1 篇大的」是**覆盖率上的净收益**，不是错误。
  但**被跳过的层内单元必须进 `gap`，且按 score 降序排列**——让 agent 第一眼看到「最相关的那篇被跳过了」。

> **这是本设计对 lead 提出的 A/B/C/D 的取舍：B 的骨架 + A 的熔断。**
>
> - 纯 B 不够：B 允许「剩余预算给 P2/P1」，层内仍会出现「NORMAL 大文件被跳过、LOW 小文件入选」的跨层问题。
> - 纯 A 代价太高：budget 2000 只用到 1198（lead 实测），利用率 60%。
> - **B + 熔断**：budget 2000 → 3 篇 1790t（利用率 89.5%），组合完全正确（HIGH 全给，NORMAL/LOW 全跳过并进 gap）。
>
> **为什么不选 C（0/1 背包）**：优先级是字典序，背包需要把 tier 折算成标量权重；
> 折算系数一旦写死就变成「绝对阈值」类的东西——而 `docs/BRIEFING-for-GPT.md` §4.3 已用受控实验证明
> 任何写死的绝对判据都会随规模失效（同一文档分数从 0.8169 单调跌到 0.6906）。
> 而且背包会选出「3 个 NORMAL」替代「1 个 HIGH」，语义上不可接受。
>
> **为什么不选 D（宽松版 A）**：「跳过某文档时，若后续能放入更高或同等优先级的就放」——
> 在层内这等于什么都没做（层内优先级全等），在层间等价于允许低层填充，仍会重现缺陷。

#### 伪代码中两个必须注意的确定性要求

1. **排序必须是全序**：`(score desc, tokens asc, path asc)`。否则同样输入两次调用可能给出不同结果，
   无法写回归测试，agent 也会困惑「为什么刚才给的是这篇」。
2. **`provided` 的返回顺序 = 填充顺序**（HIGH → NORMAL → LOW，层内按 score），不是按 path 排序。
   因为 agent 按顺序读，**顺序本身就是提示**（先读安全约定，再读模块细节）。

### 5.5 边界情况处理

| # | 场景 | 行为 | 返回 |
|---|---|---|---|
| E1 | `max_tokens` 连最小 HIGH 单元都放不下（如 300 < 454） | **不降级到低层**，返回阻断 | `gap.reason = "budget_too_small"` + `min_budget_hint`（HIGH 层最小单元 tokens）+ 完整候选清单 |
| E2 | HIGH 部分放入、部分放不下（如 budget 1200） | 放入能放的，**熔断低层**，返回 advisory | `gap.reason = "budget_exhausted"` + `advisory.high_tier_incomplete`（列出被跳过的 HIGH 单元） |
| E3 | 单元 `tokens > max_item_tokens` | 整篇剔除，**不截断** | `gap.omitted` + `reason: "item_too_large"` + hint：用 `kb_read_knowledge` 单独读，或调高 `max_item_tokens` |
| E4 | 全部候选为空（L1~L5 全落空） | 返回领域列表 | `gap.reason = "not_found"` + `candidate_domains`（§2.6） |
| E5 | 索引/`_index.yaml` 不可用，但 L1 有命中 | **正常供给 L1 结果**，不阻断 | `gap.reason = "index_unavailable"` + 已降级说明 |
| E6 | 只命中 `LOW` 层 | 正常供给（没有更高的可比），不熔断 | `tierStatus.HIGH.state = "no_candidates"` |
| E7 | `max_items` 先于 `max_tokens` 触发 | 正常返回，`reason: "max_items"` 记在 omitted 项上 | 见 §5.6 |

**E1 为什么不降级到低层（关键决定）**：
若预算只够 LOW 层（技术栈/编码规范），**给 LOW 层比不给更危险**——
agent 会认为「已经拿到了这个模块的知识」，从而跳过本该做的源码取证。
「因为给不起安全约定，所以给你看技术栈」在业务上是荒谬的。
**必须让调用方看到「预算不足」这个事实本身**，由它决定加预算还是直接读文件。

**E1 的返回必须包含完整候选清单**，否则 agent 只知道「不够」，不知道「差多少、差哪篇」。

**E2 是 lead 追问的「P3 超预算后 P2 还该给吗」的明确答案：不给，且必须警示。**
理由与 E1 同源：HIGH 层未完整 = 供给不完整，此时补 NORMAL 会掩盖这个事实。
但 E2 与 E1 有区别：E1 是「一篇都给不了」（`provided` 为空，必须阻断），
E2 是「给了但不全」（`provided` 非空），所以 E2 用 **advisory 警示而非阻断**——
agent 手上有可用知识，不该被硬拦，但必须知道「HIGH 层缺了什么」。

### 5.6 `max_items` 与 `max_tokens`：哪个先触发更合理

**结论：两者都是硬约束，不预设「谁先谁后」；触发顺序由数据决定。**

lead 的观察是「2000 预算 / 5 项时 tokens 先卡住（只给了 4 项）」。本次复核在**新算法**下结论不同：

| 预算 | 命中集 | 谁先卡住 | 结果 |
|---|---|---|---|
| 2000 / 5 | config.go 的 15 个产物 | **max_tokens** | 3 篇 / 1790t |
| 6000 / 5 | 同上 | **max_items** | 5 篇 / 约 4300t |
| 2000 / 5 | 一组平均 349t 的普通卡片 | **max_items** | 5 篇 / 约 1745t |

**为什么不能把 `max_tokens` 降级为「软目标」**：

- 软目标 = 「尽量不超过，超一点也行」。但「不截断正文」意味着**单篇就是单篇**，
  一旦允许超，`max_items = 5` 的极端情况是 `5 × 744 = 3720t`（全 HIGH 大卡），是目标 2000 的 186%。
  **预算失控的代价由调用方的上下文窗口承担，而它无法预知。**
- `max_tokens` 是**成本闸门**：它保护调用方最稀缺的资源。
- `max_items` 是**质量闸门**：它防的是「给 20 篇碎片化小文档，agent 读不完也记不住」。

**两者语义不可互相折算**（不能用「1 篇大卡 = 2 篇小卡」换算），所以都是硬的。

**但有一个真实的顺序效应必须写进返回**：
当 `max_tokens` 先卡住时（命中集偏「大而重要」），`provided` 篇数会明显少于 `max_items`，
**agent 可能误以为「知识库只有这么点」**。所以：

> **`gap.hint` 必须在 `max_tokens` 先触发时明确写出**：
> 「本次受 max_tokens(2000) 限制，仅提供 3/5 篇；`omitted` 中仍有 12 篇，
> 可用 `kb_read_knowledge` 按需读取，或把 max_tokens 提到 2600 以覆盖 NORMAL 层。」

这条提示把「预算机制」翻译成「agent 可执行的下一步」。**没有它，预算机制等于静默丢知识。**

### 5.7 `max_item_tokens: 1200` 会不会触发——任务书的假设需要修正

任务书与 `docs/READONLY-AUDIT-R2.md` §核查 3 都写：
「`max_item_tokens: 1200` 在当前数据下**永远不会触发**（最大卡片 744）」。

**本次实测发现这个结论只对卡片成立，对 wiki 页面不成立**：

```
卡片（54 张）   : 最大 744t，超 1200 的: 0 个      ← R2 的结论正确
wiki 页面（11 个）: 最大 1392t，超 1200 的: 2 个
   zh/content/核心功能模块/第三方登录.md   1392t
   zh/content/API接口文档/HTTP API.md      1315t
```

**所以 `max_item_tokens: 1200` 不是死参数，它会真实剔除 2 个页面（占页面总数 18%）。**

**设计决定：保留 1200 默认值，不做特殊处理。** 理由：

1. 被剔除的 2 个页面会进 `gap.omitted`（`reason: "item_too_large"`）+ 明确 hint，
   **不是静默丢弃**，符合 §〇.2 的底线。
2. 1200 对「一次供给的单元」是合理体量上限——1392t 的单篇已占默认预算 70%。
3. 它**证明了防御性上限的价值**：如果知识库继续增长（页面从 11 涨到 50），
   不设上限就会让「单篇吃光预算」变成常态。

**同时必须承认**：1200 在**当前数据下只挡 2 个页面**，收益有限。它是为**未来**准备的，
文档里不要把它写成「已解决某个当前问题」。

---

## 六、gap 数据结构

### 6.1 设计原则

1. **五种状态可以同时成立**，不是互斥枚举。例如「`internal/api/x.go` 没有映射」+「有映射的那些又超预算」会同时产出
   `mapping_missing` 与 `budget_exhausted`。所以 `gap` 是**状态容器**，不是一个 reason 字段。
2. **`reason` 只做「主因」，用于 agent 第一眼判断**；全部细节在 `states` 里。
3. **每个状态都必须给出「agent 下一步该做什么」**（`hint` 或 `action`），否则它只是噪音。

### 6.2 五种状态的判定条件（逐条精确，实现时照抄）

#### `budget_exhausted` —— 找到了但预算不够

```
判定：omitted 中存在 reason ∈ {"max_tokens", "max_items", "item_too_large", "higher_tier_incomplete"} 的项
反例：omitted 全部是 reason === "superseded"（同主题去重）→ 不算 budget_exhausted
      （那不是预算问题，是去重，归入 notes 而非 state）
```

| 子 reason | 含义 | agent 动作 |
|---|---|---|
| `max_tokens` | 本层加进去会超 `max_tokens` | 提高预算，或单独 `kb_read_knowledge` |
| `higher_tier_incomplete` | 本身放得下，但**更高层有遗漏触发了层间熔断**，整层被跳过 | 先补高层（提高预算），这一层的排除是**级联结果**，不是它自己太大 |
| `max_items` | 已达 `max_items` 篇数上限 | 同上 |
| `item_too_large` | 单篇超 `max_item_tokens` | **只能** `kb_read_knowledge` 单独读，或调高该上限 |

#### `not_found` —— 检索策略没找到

```
判定：去重后候选数 === 0  且  mapping_missing 为空
```

> ⚠ **`mapping_missing` 非空时，绝不能再判 `not_found`。**
> 这是任务书点名的红线：否则 agent 会把「系统没建立映射」误解成「项目没有这方面知识」。
> 实现上建议写成一条显式断言（`lib/prepare/gap.mjs`）：
> ```
> if (mappingMissing.length > 0 && deduped.length === 0) reason = "mapping_missing"
> ```
> 并有单测钉死（§11 步骤 6 的 T-G2）。

#### `mapping_missing` —— 有源码文件但没映射（**最高频**）

```
判定：对每个请求的源码文件 f（来自 files 参数 或 task 抽出的路径）：
      srcMap 中查不到 f（含后缀兜底匹配，语义同 mapAffected）→ f 进 mapping_missing
```

> 依据：`docs/READONLY-AUDIT-R2.md` §核查 1 实测**覆盖率仅 45.7%**（138 个源码只覆盖 63 个），
> 并明确写「`mapping_missing` 会是最高频的 gap 状态」。

**必须与 `not_found` 的措辞区分开**（这是设计里最容易被实现写歪的一处）：

| 状态 | 给 agent 的 `hint` 措辞 | agent 应得的结论 |
|---|---|---|
| `mapping_missing` | 「该源码**未被任何知识产物引用**（当前知识库源码覆盖率 45.7%）。这**不代表**项目没有相关知识，只代表系统没建立映射。请直接读源码取证。」 | 去读代码 |
| `not_found` | 「**未找到**与任务相关的知识产物。可能原因：任务描述过于模糊、知识库尚未覆盖该领域。可用 `candidate_domains` 中的领域名重试。」 | 换个说法再试 / 问用户 |

#### `index_unavailable` —— 索引不可用

```
判定：kbState.errors 非空，即以下任一成立：
      - 向量索引：openDbReadOnly 返回 index_unavailable / index_permission_denied / index_schema_mismatch
      - 模块索引：_index.yaml 不存在（ENOENT）或 YAML 解析失败或 modules 字段缺失
      - 产物扫描：buildSourceMap 抛错（如 wiki/ 目录不存在）
```

**必须区分三种子码**（复用 `lib/vector-db.mjs` 已实现的分类，P0-B 已交付）：

| 子码 | 触发 | 修复指引 |
|---|---|---|
| `index_unavailable` | 文件不存在 / 目录不存在 | 运行 `kb_index` 构建 |
| `index_permission_denied` | 存在但不可读（EACCES/EPERM） | 检查文件权限 |
| `index_schema_mismatch` | 表/列不匹配（旧版本索引、损坏） | 运行 `kb_index` 重建 |

**降级行为：不阻断。** 索引不可用只意味着 L3-c/L4 无法执行，
L1（`buildSourceMap` 纯文件扫描，不依赖 SQLite）与 L2（`_index.yaml` 纯 YAML）仍可工作。
**这是 P0-B 只读化之后的自然结果，设计上必须明确写出来，否则实现者容易写成「打不开库就整体失败」。**

#### `stale_or_unverified` —— 知识可能过期

```
判定（只对已提供的单元逐个检查，成本 O(provided × source_files)，≤5×6 次 stat）：
  ① 过期末知：单元有 source_files/cite，其中任一文件的 mtime > 单元文件自身 mtime
     → 源码比知识新，知识可能已过期
  ② 无法核实：单元没有任何 source_files/cite（空引用）
     → 无法验证，标记 unverified
```

**为什么只检查「已提供的单元」而不是全库**：
全库 138 个文件做 hash 比对（`kb_check_changes` 的做法）成本高，而 `kb_prepare` 是 agent 的**第一个动作**，
必须快。已提供的 ≤5 个单元其 `source_files` 合计通常 < 30 个文件，`stat` 成本可忽略。
**全库过期检测仍由 `kb_check_changes` 负责，两者分工，不要合并。**

**额外信号**：`_index.yaml.exported_at` 早于任一卡片文件 mtime → 模块索引可能过期，
写进 `stale_or_unverified.signals` 但不单独阻断。

### 6.3 主因（`reason`）的优先级

多个状态同时成立时，`reason` 取**最高危**的一个。顺序与理由：

| 序 | 状态 | 为什么排这个位置 |
|---|---|---|
| 1 | `stale_or_unverified` | **已给的可能错** —— 比「不全」危险，agent 会拿错结论改代码 |
| 2 | `index_unavailable` | **可能漏了不知道漏什么** —— 召回不可信，agent 会误以为「就这么多」 |
| 3 | `mapping_missing` | **某个请求的文件完全无知识** —— 需要立刻转去读源码 |
| 4 | `budget_exhausted` | 知识存在但没给 —— 有明确补救路径（加预算/单独读） |
| 5 | `not_found` | 什么都没找到 —— 信息量最低，但也最诚实 |

> 判据是「对 agent 结论正确性的危害程度」，不是「出现频率」。
> 注意：这个顺序与出现频率**恰好相反**（`mapping_missing` 最高频却排第 3），
> 这是刻意的——**高频不等于高危**。若按频率排，agent 每天看到的主因都是 `mapping_missing`，
> 会形成「这个字段总是在抱怨」的脱敏，反而漏掉真正的 `stale`。

### 6.4 完整 JSON 返回结构（含真实数据的示例）

以下示例基于 `internal/config/config.go` 的实测扇出（15 个产物 / 10222 tokens），
budget = `{max_tokens: 2000, max_items: 5, max_item_tokens: 1200}`。

```json
{
  "ok": true,
  "status": "partial",
  "targetPath": "/root/yiqi-panel",
  "lang": { "requested": null, "resolved": "zh", "available": ["zh"] },

  "budget": {
    "max_tokens": 2000,
    "max_items": 5,
    "max_item_tokens": 1200,
    "used_tokens": 1790,
    "used_items": 3,
    "utilization": "89.5%"
  },

  "provided": [
    {
      "path": "knowledge/zh/横切主题/第三方登录接入.md",
      "lang": "zh",
      "category": "外部集成",
      "tier": "HIGH",
      "tokens": 744,
      "level": "L1",
      "why": "source_files 命中 internal/config/config.go",
      "required": false
    },
    {
      "path": "knowledge/zh/横切主题/安全设计.md",
      "lang": "zh",
      "category": "安全",
      "tier": "HIGH",
      "tokens": 592,
      "level": "L1",
      "why": "source_files 命中 internal/config/config.go；scope=\"**\" 降权 0.6",
      "required": false
    },
    {
      "path": "knowledge/zh/横切主题/错误处理与日志.md",
      "lang": "zh",
      "category": "错误处理",
      "tier": "HIGH",
      "tokens": 454,
      "level": "L2",
      "why": "模块[横切主题] scope=\"**\" 命中；scope 降权 0.6",
      "required": false
    }
  ],

  "gap": {
    "reason": "budget_exhausted",
    "is_complete": false,
    "states": {
      "budget_exhausted": {
        "present": true,
        "omitted": [
          { "path": "knowledge/zh/配置系统/概述.md",        "tokens": 489,  "tier": "NORMAL", "reason": "max_tokens", "why": "scope 命中 internal/config/**" },
          { "path": "knowledge/zh/配置系统/架构设计.md",    "tokens": 347,  "tier": "NORMAL", "reason": "max_tokens", "why": "scope 命中 internal/config/**" },
          { "path": "knowledge/zh/横切主题/零依赖与构建发布.md", "tokens": 442, "tier": "NORMAL", "reason": "max_tokens", "why": "scope 前缀 cmd/** 命中" },
          { "path": "knowledge/zh/配置系统/编码规范.md",    "tokens": 244,  "tier": "LOW",    "reason": "higher_tier_incomplete", "why": "NORMAL 层未填满，按层间单调熔断整层跳过" },
          { "path": "knowledge/zh/配置系统/技术栈.md",      "tokens": 183,  "tier": "LOW",    "reason": "higher_tier_incomplete", "why": "同上" },
          { "path": "knowledge/zh/横切主题/业务术语表.md",  "tokens": 449,  "tier": "LOW",    "reason": "higher_tier_incomplete", "why": "同上；scope=\"**\" 降权 0.6" },
          { "path": "zh/content/核心功能模块/第三方登录.md", "tokens": 1392, "tier": "NORMAL", "reason": "item_too_large", "why": "cite 命中；超 max_item_tokens 1200" },
          { "path": "zh/content/架构设计/整体架构.md",      "tokens": 1038, "tier": "NORMAL", "reason": "max_tokens", "why": "cite 命中" },
          { "path": "zh/content/项目概述/项目概述.md",      "tokens": 1181, "tier": "NORMAL", "reason": "max_tokens", "why": "cite 命中" },
          { "path": "zh/content/开发指南/开发指南.md",      "tokens": 881,  "tier": "NORMAL", "reason": "max_tokens", "why": "cite 命中" },
          { "path": "zh/content/数据存储/本地持久化.md",    "tokens": 802,  "tier": "NORMAL", "reason": "max_tokens", "why": "cite 命中" }
        ],
        "hint": "本次受 max_tokens(2000) 限制，仅提供 3/5 篇（1790t，已用 89.5%）。omitted 中仍有 11 篇。按层间单调规则，需先把 NORMAL 层补上：max_tokens 提到 2279 可纳入配置系统概述(489t)，提到 2626 可再纳入配置系统架构(347t)。也可用 kb_read_knowledge 直接读其中任意一篇。"
      },
      "mapping_missing": {
        "present": false,
        "files": []
      },
      "index_unavailable": {
        "present": false,
        "errors": []
      },
      "not_found": {
        "present": false,
        "candidate_domains": []
      },
      "stale_or_unverified": {
        "present": false,
        "items": []
      }
    },
    "advisory": {
      "high_tier_incomplete": false,
      "note": "HIGH 层 3 篇已全部供给"
    },
    "notes": [
      { "kind": "superseded", "path": "zh/content/安全设计/安全设计.md", "tokens": 984,
        "superseded_by": "knowledge/zh/横切主题/安全设计.md",
        "why": "同主题（basename 全等）去重，保留卡片版；如需完整页面版可单独读取" }
    ]
  },

  "trace": {
    "levels": [
      { "level": "L1", "hit": 12, "note": "buildSourceMap 命中 12 个产物：6 张卡（source_files 含 config.go）+ 6 个页面（cite 含 config.go）" },
      { "level": "L2", "hit": 3,  "note": "隐式模块[横切主题] 的 3 张卡靠卡片级 scope 命中（业务术语表/**、错误处理与日志/**、零依赖与构建发布/internal/**）；配置系统模块 4 卡已在 L1 命中被去重" },
      { "level": "L3", "hit": 0,  "note": "候选已达 15 = max_items*3，满足停止判据，跳过" },
      { "level": "L4", "hit": 0,  "note": "同上，跳过" }
    ],
    "stopped_at": "L2",
    "stop_reason": "candidates >= max_items * 3",
    "filtered_low_confidence": 8,
    "deduped": 1,
    "source_coverage": "45.7%"
  },

  "warnings": []
}
```

### 6.5 `status` 字段（顶层三态）

```
status = "complete"   → gap.is_complete === true（无任何 gap 状态成立）
status = "partial"    → provided 非空，但有 gap
status = "blocked"    → provided 为空，或 required 缺失（§7）
```

**`status` 与 `gap.reason` 的分工**：`status` 是「能不能用」，`reason` 是「为什么不能用/不全」。
agent 先看 `status`（一个词），需要细节再看 `gap`。

---

## 七、required 机制

### 7.1 `required` 与 `advisory` 必须是两个概念

| | `required`（阻断） | `advisory`（警示） |
|---|---|---|
| 来源 | 知识维护者**显式**在 front matter 写 `required: true` | `HIGH` 层单元因预算未全部供给（自动产生） |
| 语义 | 「不读这篇，这个改动不许做」 | 「高风险类知识没给全，注意」 |
| 响应 | `status: "blocked"` + `gap.reason: "required_knowledge_missing"` | `status: "partial"` + `gap.advisory.high_tier_incomplete: true` |
| 是否阻断 agent | **是** | 否 |

**为什么不合并**：合并会让「`HIGH` 层没给全」变成阻断。
在覆盖率 45.7%、HIGH 层 3 张卡合计 1790t 的现状下，任何稍紧的预算都会触发 HIGH 不完整，
**如果这是阻断，`kb_prepare` 会变成常用工具里的常驻拦路虎，agent 会学会无视它**。
阻断必须稀缺，才有威慑力。

### 7.2 第一版不从 `category` 推导 `required`

理由见 §4.1（三点）。补充一条实施约束：

> **`REQUIRED_CATEGORIES` 这个常量不要出现在代码里。**
> 一旦出现，后续维护者会以为「category 就是 required」，然后在此基础上加逻辑，
> 而 §7.4 的阻断语义会随之被滥用。用 `tier` 表达优先级，用 `required` 表达必读性，两者正交。

### 7.3 真正的 `required`：未来字段 + 完整语义

**数据格式（未来，向后兼容，不影响现有 54 张卡）**：

```yaml
---
kind: business_term
name: 安全设计
category: 安全
scope: ['**']
source_files: [internal/api/api.go]
required: true            # ← 新增，缺省 false
required_reason: "任何触及认证/CSRF/命令白名单的改动必须先读"
---
```

**读取方式**：`lib/prepare/candidates.mjs` 解析 front matter 时读 `required`（缺省 `false`），
**不需要改 `validateCard`**（`lib/write.mjs:63`）—— 它是可选字段，写了加分，不写不报错。

**`required` 单元在分层中的位置**：新增一个**最高层 `REQUIRED`**，排在 `HIGH` 之前。

```
层序：REQUIRED > HIGH > NORMAL > LOW
```

`required` 单元无论 `category` 是什么都进 `REQUIRED` 层（`category` 仍用于层内排序）。

### 7.4 required 被预算排除时的行为（核心决策）

**决策：返回 `required_knowledge_missing` 阻断状态，不偷偷突破预算。**

```
allocate 结束后：
  requiredSkipped = tierStatus.REQUIRED.skipped
  if (requiredSkipped.length > 0):
      status        = "blocked"
      gap.reason    = "required_knowledge_missing"
      gap.states.required_knowledge_missing = {
        present: true,
        not_provided: [ ...requiredSkipped 的 path/tokens/required_reason ],
        must_read:    [ ...requiredSkipped 的 path ]          // 供 agent 直接调 kb_read_knowledge
      }
      gap.hint = "以下文档被知识维护者标记为必需，但本次预算不足以纳入。" +
                 "必须先逐一 kb_read_knowledge 读取后再继续高风险修改；" +
                 "不要因为 kb_prepare 没返回就当作可以跳过。"
```

**三条硬约束**：

1. **不突破预算。** 用户设的 `max_tokens` 是调用方的资源边界，工具无权替它决定「多花一点没关系」。
   依据：任务书已定「必需知识不默认突破预算」。
2. **不静默降级。** 不能因为 `required` 放不下就退回给 `HIGH` 层——那会让 agent 以为拿到了核心约定，
   实际上拿的是次重要的东西，**且完全不知道必需文档没给**。
3. **`must_read` 必须可直接执行。** 给出的是 `kb_read_knowledge` 的 `relPath` 参数值
   （相对 `wiki/` 的路径），agent 复制即可调用，不需要再转换。

**`status: "blocked"` 时 `provided` 怎么处理**：保留已放入的 `REQUIRED` 单元
（它们也是必读的一部分，给了就不用再单独读），但 `status` 仍为 `blocked`。
理由：`blocked` 表达的是「供给不完整，不能直接开工」，不是「什么都没给」。

**示例返回片段**：

```json
{
  "ok": true,
  "status": "blocked",
  "provided": [
    { "path": "knowledge/zh/横切主题/安全设计.md", "tokens": 592, "tier": "REQUIRED", "required": true }
  ],
  "gap": {
    "reason": "required_knowledge_missing",
    "is_complete": false,
    "states": {
      "required_knowledge_missing": {
        "present": true,
        "not_provided": [
          { "path": "knowledge/zh/横切主题/第三方登录接入.md", "tokens": 744,
            "required_reason": "第三方登录改动涉及外部 OAuth 契约，改错会导致线上登录失效" }
        ],
        "must_read": ["knowledge/zh/横切主题/第三方登录接入.md"],
        "hint": "该文档被标记为必需（744t），但本次 max_tokens=1000 预算不足以纳入。请先 kb_read_knowledge 读取后再继续；不要因为 kb_prepare 未返回就跳过。"
      }
    }
  }
}
```

### 7.5 与 AGENTS.md 的衔接

`AGENTS.md` §2.7 已写「不得跳过标记为必需的知识」，但**当前没有可执行的判据**（`required` 字段不存在）。
P1 实施后应把该条改写为：

> 「`kb_prepare` 返回 `status: "blocked"` 且 `gap.reason: "required_knowledge_missing"` 时，
> 必须先按 `gap.states.required_knowledge_missing.must_read` 逐一 `kb_read_knowledge` 读完，
> 才能继续修改代码。这是硬约束，不是建议。」

**这条改写必须与 P1 实现同一个提交**，否则规则与实际能力脱节（P0-C 已经吃过一次这个亏：
AGENTS.md 写了「优先 kb_prepare」，但工具尚未实现，只能标注「待 P1」）。

---

## 八、多语言处理

### 8.1 语言解析顺序

```
1. 调用方显式传 lang（"zh" / "en"）           → 用它
2. _index.yaml 存在且有 locale               → zh-CN → zh；en-US → en
3. 扫 wiki/ 下的语言目录，取卡片数最多的       → 兜底（实测 yiqi-panel 只有 zh）
4. 都没有                                     → lang = null，记 warning "lang_undetermined"
```

**目录约定**（`lib/paths.mjs` 已是单一来源，不要另写路径拼接）：
- 卡片：`wiki/knowledge/<lang>/...`
- 页面：`wiki/<lang>/content/...`
- 记忆：`wiki/memory/PROJECT.md`（**不分语言**，实测唯一）

### 8.2 同主题 zh/en 不能重复供给

**判定（§4.2 的 D2）**：

```
themeKey(path):
  若是卡片：去掉 "knowledge/<lang>/" 前缀 → "横切主题/安全设计.md"
  若是页面：去掉 "<lang>/content/" 前缀   → "安全设计/安全设计.md"
  得到主题键 → 同一主题键下只保留 1 份
```

**保留谁**：优先 `lang` 指定的版本；若指定语言缺失，保留**存在的那个语言版本**，
并在该单元的 `lang` 字段如实标注（**这是唯一允许的跨语言回退，且必须显式**）。

### 8.3 指定语言缺失时明确报告

```
若 lang = "zh" 但某主题只有 en 版本：
  ① 该单元仍可被供给（信息 > 无信息），但 provided[i].lang = "en"、
     provided[i].lang_fallback = true
  ② gap.states.lang_missing.present = true，
     items 列出所有回退项：{ path, requested: "zh", actual: "en" }
  ③ gap.hint 写明："以下 N 篇在 zh 下不存在，已回退供给 en 版本，请自行判断术语差异"
```

**为什么不直接丢弃**：「语言不符」比「没有知识」轻。丢弃会让 agent 完全不知道这块有知识。
**为什么必须标注**：这就是「不允许静默混合」的落地方式——**混合可以，静默不行**。

### 8.4 每个 provided 单元必须带 `lang`

这是「不静默混合」的**结构性保证**：

> **`provided[i].lang` 是必填字段，没有例外。**
> 只要每个单元都带 `lang`，任何混合都是显式可见的，agent 可以自行决定是否接受。
> 反过来，如果 `lang` 是可选的、只在混合时出现，实现者一定会漏标。

**测试要求**：构造一个 zh+en 混合的知识库 fixture，断言返回里每个 `provided` 项都有 `lang`，
且 `en` 项都带 `lang_fallback: true`（§11 步骤 4 的 T-M2）。

---

## 九、错误处理

### 9.1 总原则：一律降级，绝不抛错

见 §1.2。`kb_prepare` 是 agent 的入口动作，它失败等于 agent 无从下手。
**唯一的硬失败是参数非法**（`targetPath` 缺失/非字符串/不是目录），这时返回 `ok: false` + 明确错误码。

### 9.2 错误分类与降级行为（实现时照抄这张表）

| 故障 | 检测点 | 复用现有能力 | 降级行为 | 返回位置 |
|---|---|---|---|---|
| 向量索引不存在 | `openDbReadOnly` 返回 `index_unavailable` | ✅ `lib/vector-db.mjs:44` | L3-c/L4 跳过；L1/L2 正常 | `gap.states.index_unavailable.errors[]` |
| 索引文件不可读（权限） | 同上返回 `index_permission_denied` | ✅ 同上（`accessSync` 预检） | 同上 | 同上 + `action: "chmod +r <path>"` |
| 索引结构不匹配 | 同上返回 `index_schema_mismatch` | ✅ 同上（`PRAGMA table_info`） | 同上 | 同上 + `action: "kb_index scope=vector"` |
| `_index.yaml` 不存在 | `fs.access` ENOENT | ❌ 需新写（§10.3） | L2 跳过；**模块表退化为「卡片目录集合」**（仍能工作！） | `gap.states.index_unavailable.errors[]`，`subcode: "module_index_missing"` |
| `_index.yaml` YAML 解析失败 | `yaml.load` 抛错 | ❌ 需新写 | 同上 | `subcode: "module_index_invalid"` + 解析错误摘要 |
| `_index.yaml` 缺 `modules` 字段 | 结构校验 | ❌ 需新写 | 同上 | `subcode: "module_index_schema_mismatch"` |
| `wiki/` 目录不存在 | `buildSourceMap` 内部 `fg` 抛错或返回空 | ⚠️ 需包一层 try/catch | 整个知识层为空 | `gap.states.index_unavailable` + `subcode: "knowledge_root_missing"`；`status: "blocked"` |
| 单张卡 front matter 损坏 | `yaml.load` 抛错 | ⚠️ 现有 `lib/products.mjs:39` 已 try/catch 成 `{}` | **跳过该卡**，继续其余 | `warnings[]`，`code: "card_frontmatter_invalid"` |
| 单个文件读取失败（EACCES） | `fs.readFile` 抛错 | ⚠️ 现有实现是 `continue` | 跳过该单元 | `warnings[]` |
| 单元 `source_files` 全部不存在 | F3 空壳判定 | ✅ 复用 `kb_cleanup` 判据（需抽函数） | 剔除该单元 | `warnings[]` + `reason: "stale_product"` |

### 9.3 复用 P0 已实现的结构化错误码（不重新发明）

`lib/vector-db.mjs` 已定义并测试过的三个码，`kb_prepare` **原样透传，不改名**：

```js
// lib/vector-db.mjs:15  fail(code, message) → { ok:false, error:{ code, message } }
"index_unavailable"        // 文件不存在
"index_permission_denied"  // 不可读
"index_schema_mismatch"    // 表/列不匹配
```

> ⚠ **不要在这三个码之外再造同义码**（如 `db_not_found`、`no_index`）。
> 多套同义码会让上层无法统一判断，也让 `test/readonly.test.mjs` 的断言失去意义。
> 需要更细的信息用 `subcode` 字段，不改 `code`。

**模块索引（`_index.yaml`）的错误码命名**：为保持一致，也放进 `index_*` 前缀：
`index_unavailable`（缺文件）+ `subcode`，`index_schema_mismatch`（缺 `modules`）+ `subcode`。
**不新增 `module_index_*` 前缀**——理由同上，一套前缀足够。

### 9.4 `ok` 与 `status` 的区别（避免实现者混用）

| 字段 | 含义 | 何时为假/异常 |
|---|---|---|
| `ok` | **工具调用是否成功执行** | 仅参数非法时为 `false` |
| `status` | **供给的完整程度** | `"complete"` / `"partial"` / `"blocked"` |

**降级不是失败**：索引不可用但 L1 有命中 → `ok: true` + `status: "partial"`。
这一点必须在 `lib/tools/prepare.mjs` 的注释里写明，否则后续维护者会把 `ok` 当成「有没有 gap」。

---

## 十、与现有代码的衔接

### 10.1 直接复用（不改一行，只 import）

| 能力 | 现有函数 | 文件:行 | 在 `kb_prepare` 里的用途 |
|---|---|---|---|
| 源码→产物映射 | `buildSourceMap(targetPath)` | `lib/products.mjs:44` | L1 全部；也是 `mapping_missing` 的唯一判据 |
| 变更→产物映射语义 | `mapAffected(files, srcMap)` | `lib/products.mjs:64` | **只借用它的匹配语义**（`f === src \|\| f.endsWith("/"+src) \|\| src.endsWith("/"+f)`），不直接调用（签名是「变更列表」，语义不同） |
| 产物正向扫描 | `scanProducts(targetPath)` | `lib/products.mjs:78` | F3 空壳判定的输入（含卡片与页面两类引用） |
| 源码文件集 | `collectSourceFiles(targetPath)` | `lib/products.mjs:93` | 判断「引用的源码是否还存在」；也算覆盖率 |
| 引用归一化 | `normRef(p)` | `lib/products.mjs:19` | 所有路径比较前统一归一化 |
| 只读打开 + 结构化错误 | `openDbReadOnly(dbPath)` | `lib/vector-db.mjs:44` | L3-c/L4；`index_*` 三个错误码的来源 |
| 词袋检索 | `search(targetPath, query, {topN, kind})` | `vector.js:162` | L3-c/L4，**必须传 `kind: "wiki"`** |
| 路径布局 | `getRepowikiRoot/getKnowledgeDir/getContentDir/getMemoryDir` | `lib/paths.mjs:15-41` | 全部路径拼接的单一来源，禁止另写 |
| 忽略目录 | `ignoreGlobs(extra)` | `lib/ignore.mjs:20` | 扫产物/源码时排除 `node_modules` 等 |
| glob 匹配 | `globToRegExp(pat)` | `lib/glob.mjs:6` | `scope` 匹配，**但必须先用 §3.2 的归一化包装**（原函数对 `dir/` 结尾的 scope 会失配） |
| 卡片 front matter 解析 | `frontMatterSources` 的模式 | `lib/products.mjs:34` | 需**扩展**为解析完整 front matter（见 §10.3），不是直接复用 |
| 安全读取 | `safeReadUnder(rootDir, relPath)` | `lib/safe-path.mjs:47` | 读单元正文；**不要用裸 `fs.readFile`**，路径来自 front matter 与 `<cite>`，属不可信输入 |

**关于「复用 `safeReadUnder` 读正文」的必要性**：`provided` 只返回路径还是也返回正文？
**本设计决定：只返回路径 + tokens + why，不返回正文。**
理由：返回正文等于把 token 预算的意义抹掉了（正文已经在返回值里 = 已经付了 token），
而且会让单次工具返回体积不可控。agent 拿路径去 `kb_read_knowledge` 读——**这条链路 P0 已经安全化过（`safeReadUnder`）**。
所以 `kb_prepare` 本身**不需要读正文**，只需要 `stat` + `readFile` 算 token（算 token 必须读，但读完即弃）。

### 10.2 需要修改的现有文件（逐处精确）

| 文件 | 改什么 | 为什么必须改（不改会怎样） |
|---|---|---|
| `lib/tools/schema-search.mjs` | 新增 `kb_prepare` 工具声明（约 25 行） | 不声明则 MCP 客户端看不到该工具 |
| `lib/tools/search.mjs` | 新增 `if (name === "kb_prepare")` 分支，转调 `lib/tools/prepare.mjs`（约 6 行） | 分发不到 |
| `lib/products.mjs` | ① 抽出 `isShellProduct(refs, existsFn)` 纯函数（供 F3 与 `kb_cleanup` 共用）；② `frontMatterSources` 旁新增 `parseCardFrontMatter(content)` 返回完整对象 | ① 避免两套空壳判据漂移；② 现有只解析 `source_files`，`scope`/`category`/`name` 全丢了 |
| `AGENTS.md` | §2.2 把「`kb_prepare` 尚未实现」改为已实现；§2.7 补 `required_knowledge_missing` 的硬约束（§7.5） | 规则与能力脱节（P0-C 已犯过一次） |
| `package.json` | `exports` 增加 `"./prepare": "./lib/prepare/index.mjs"`（可选） | 便于外部/测试直接 import |

**`lib/tools/search.mjs` 的改动要注意行数**：该文件当前 57 行，加 6 行仍安全。
但**不要**把 `kb_prepare` 的处理器实现写进去——它会迅速突破 200 行。必须转到 `lib/tools/prepare.mjs`。

### 10.3 需要新增的文件（每个文件职责 + 预估行数）

> 全部遵守项目规范：**200 行目标 / 240 行死线**，注释中文，单一职责。
> 预估行数是按职责粗估，实施时若某文件超 200 行**按职责再拆**，不要压行。

```
lib/prepare/
├── index.mjs               ~60 行   编排：阶段 0→6 串联，导出 prepare()
├── budget.mjs              ~55 行   normalizeBudget + allocate（§5.2/§5.4）+ 边界 E1~E7
├── token-estimate.mjs      ~15 行   estimateTokens 纯函数（§5.3）
├── module-index.mjs        ~120 行  _index.yaml 读取 + 模块表构建 + scope 归一化匹配（§3.1/§3.2）
├── candidates.mjs          ~150 行  L1~L5 五级检索，产出 candidates + levelTrace（§2）
├── units.mjs               ~110 行  产物单元化：扫卡片/页面/记忆，解析 front matter、算 token、tier 映射
├── filter.mjs              ~90 行   去重 D1~D3 + 过滤 F1~F5（§4.2/§4.3）
└── gap.mjs                 ~120 行  五种状态判定 + reason 优先级 + advisory + hint 生成（§6/§7）
```

**每个文件的职责边界（防止职责渗透）**：

| 文件 | 只做 | 明确不做 |
|---|---|---|
| `index.mjs` | 串流程、组装最终返回 | 任何判定逻辑（全部委托给下层） |
| `budget.mjs` | 预算归一化与分配 | 不知道单元从哪来（只认 `{tokens, tier, score, path}`） |
| `token-estimate.mjs` | 纯字符串→数字 | 不读文件 |
| `module-index.mjs` | `_index.yaml` + 卡片目录 → 模块表；`scope` 匹配 | 不知道候选是什么 |
| `candidates.mjs` | 五级检索 | 不去重、不过滤、不算 tier（交给 `filter.mjs`/`units.mjs`） |
| `units.mjs` | 产物 → 单元（含 front matter、token、tier） | 不做检索决策 |
| `filter.mjs` | 去重与剔除 | 不做预算 |
| `gap.mjs` | 状态判定与文案 | 不改变 `provided` |

**为什么把 `module-index.mjs` 单独拆出来**：`_index.yaml` 读取器是**完全新写**的能力
（`docs/ARCH-REVIEW.md` §1.1 实测：现有代码只「写入」和「计数」，从未「读取消费」）。
它有三个独立的复杂度来源（YAML 解析、隐式模块合并、scope 归一化匹配），塞进别处必然超行数。

### 10.4 `_index.yaml` 读取器设计（目前完全没有，必须新写）

**实测数据形状**（`/root/yiqi-panel/wiki/knowledge/zh/_index.yaml`）：

```yaml
schema_version: 1
locale: zh-CN
branch: main
nodes_managed: true
exported_at: '2026-11-08 11:53:13Z'
modules:
    '':                     # 根模块，key 是空串
        dir_name: ''
        title: YIQI 面板
        scope: [cmd/panel/main.go, Makefile, README.md, docs/]
        children: [核心框架与HTTP层, 配置系统, ...]   # 12 个
        depends_on: []
        related_to: []
    核心框架与HTTP层:
        dir_name: 核心框架与HTTP层
        title: 核心框架与 HTTP 层
        scope: [internal/api/]
        children: []
        depends_on: [配置系统, 实例与进程管理, ...]    # 9 个
        related_to: [内嵌前端, WebSocket基础设施]
```

**读取器要做的 4 件事**（按顺序）：

```
1. 加载并校验
   doc = yaml.load(await fs.readFile(<wiki>/knowledge/<lang>/_index.yaml))
   校验：doc.modules 必须是 object；每个 value 的 scope 必须是 string[]
   失败 → 返回 { ok:false, error:{ code:"index_schema_mismatch", subcode:"module_index_schema_mismatch" } }

2. 构建模块表
   modules = new Map()
   for (key, v) of Object.entries(doc.modules):
       if (key === "") continue                       # 根模块不参与检索，只提供 title
       modules.set(key, { key, title: v.title, scope: v.scope ?? [],
                          depends_on: v.depends_on ?? [], related_to: v.related_to ?? [],
                          children: v.children ?? [], implicit: false })

3. 合并隐式模块（§3.1 的关键决定）
   cardDirs = 扫 wiki/knowledge/<lang>/*/ 得到目录名集合
   for (dir of cardDirs):
       if (!modules.has(dir))
           modules.set(dir, { key: dir, title: dir, scope: [], depends_on: [],
                              related_to: [], children: [], implicit: true })
   # 实测：这会把「横切主题」补进来（6 张 HIGH 卡片的容器）

4. 归一化 scope 并建匹配器
   for (m of modules.values()):
       m.matchers = m.scope.map(normalizeScope)
   normalizeScope(s):
       if (s.endsWith("/")) return { kind: "prefix", value: s }      # ← 关键：目录前缀
       if (s === "**")      return { kind: "all" }
       if (s.includes("*")) return { kind: "glob", re: globToRegExp(s) }
       return { kind: "exact", value: s }
```

**为什么 `kind: "prefix"` 必须单独成一类，而不是转成 `s + "**"`**：
两者对 `internal/config/config.go` 结果相同，但对 `internal/config`（目录本身）不同——
`prefix` 命中，`glob` 不命中。模块 scope 写 `internal/config/` 的本意就是「这个目录下的东西」，
用前缀语义最贴近原意，且实现最简单（`path.startsWith`）。
§3.2 里说「必须归一化」，指的就是**这一步**——**绝不要把 `internal/config/` 直接喂给 `globToRegExp`**。

**`_index.yaml` 与 `_module.yaml` 的关系**：两者信息重叠（`_module.yaml` 是单模块的，`_index.yaml` 是全局树）。
**本设计只读 `_index.yaml`**，理由：
- `_index.yaml` 已含全部 12 个模块的完整字段（实测：13 个模块条目，12 个有 `depends_on`/`related_to`）
- 读 13 个 `_module.yaml` 需要 13 次 IO，而 `_index.yaml` 只需 1 次
- 两者可能不一致（`kb_write_module_yaml` 与 `kb_write_index_yaml` 是两个独立工具，没有同步保证）

**但必须处理不一致**：若 `_index.yaml` 缺失而 `_module.yaml` 存在，
**降级为读 `_module.yaml`**（13 次 IO，可接受），并记 `gap.warnings`：`"module_index_missing, fell back to _module.yaml"`。
理由：不能因为缺一个全局索引就丢掉整个模块导航能力——这是 `docs/READONLY-AUDIT-R2.md` §核查 6 批评的「抛错就是抛错」的反面。

### 10.5 数据流图（实施时对照）

```
lib/tools/prepare.mjs (handler)
   └─> lib/prepare/index.mjs  prepare(ctx)
         ├─> budget.mjs        normalizeBudget(raw) ────────────┐
         ├─> module-index.mjs  loadModuleIndex(targetPath, lang) │ kbState
         ├─> units.mjs         loadUnits(targetPath, lang) ──────┘
         ├─> candidates.mjs    collectCandidates(ctx, kbState, units)
         │      ├─ L1 buildSourceMap          (lib/products.mjs)
         │      ├─ L2 moduleIndex + scope 匹配 (module-index.mjs)
         │      ├─ L3 search(kind="wiki")      (vector.js)
         │      └─ L4 search 放宽             (vector.js)
         ├─> filter.mjs        dedupeAndFilter(candidates)
         ├─> budget.mjs        allocate(kept, budget)
         └─> gap.mjs           buildGap(...)  + render(...)
```

---

## 十一、分步实施计划

> 每步**独立可提交**、独立可测、独立可回滚。每步都给出「依赖哪一步」与「具体测试用例设计」。
> 测试文件统一放 `test/*.test.mjs`，命令 `npm test`（`node --test test/`）。

### 步骤 1：`estimateTokens` 纯函数 + 回归锚点

| 项 | 内容 |
|---|---|
| 做什么 | 新建 `lib/prepare/token-estimate.mjs`（约 15 行） |
| 改哪些文件 | 新增 1 个；新增 `test/prepare-token.test.mjs` |
| 依赖 | 无（**第一步就做，因为后面所有预算测试都依赖它**） |
| 测试设计 | T-T1：用 §5.3 表格的 7 个真实文件（路径硬编码为 `/root/yiqi-panel/wiki/...` 会依赖外部仓库 → **改为内联文本 fixture**，字符数与 cjk 数按表内数字构造）断言输出 592/744/454/489/347/244/183。T-T2：空串→0；纯 ASCII "abcd"→1；纯中文 "安全设计"→4；混合 "安全 config.go"→5。T-T3：**幂等性**（同输入两次调用结果相等） |

> ⚠ **T-T1 的 fixture 必须自建，不能读 `/root/yiqi-panel`**——测试不能依赖仓库外的项目。
> 构造方式：生成 `cjk` 个中文字符 + `(chars - cjk)` 个 ASCII 字符的字符串，断言 `estimateTokens` 等于表中数字。
> 这样既锁定了公式，又不引入外部依赖。

### 步骤 2：`module-index.mjs` + `scope` 匹配

| 项 | 内容 |
|---|---|
| 做什么 | `_index.yaml` 读取器（§10.4 的四件事）+ scope 四类匹配器 + 隐式模块合并 |
| 改哪些文件 | 新增 `lib/prepare/module-index.mjs`；新增 `test/prepare-module-index.test.mjs` |
| 依赖 | 步骤 1（不依赖，但顺序上先做小的） |
| 测试设计 | **T-M1（最重要的回归）**：构造 `scope: ["internal/config/"]`，断言 `matchScope("internal/config/config.go") === true`——**这条专钉 `globToRegExp` 对 `dir/` 失配的坑**。T-M2：`scope: ["**"]` → 任意文件命中，且返回的 `penaltyApplied === true`。T-M3：`scope: ["internal/config/**"]` glob 命中。T-M4：隐式模块——构造只有卡片目录 `横切主题/` 而 `_index.yaml` 无此 key 的 fixture，断言模块表里有它且 `implicit: true`。T-M5：`_index.yaml` 不存在 → 返回 `ok:false` + `code:"index_unavailable"` + `subcode:"module_index_missing"`，**且不抛异常**。T-M6：YAML 语法错误 → `index_schema_mismatch`。T-M7：`modules` 字段是数组而非对象 → `index_schema_mismatch`。T-M8：`_index.yaml` 缺失但 `_module.yaml` 存在 → 回退成功 + warning |

### 步骤 3：`units.mjs` 单元化

| 项 | 内容 |
|---|---|
| 做什么 | 扫 `wiki/knowledge/<lang>/**/*.md`、`wiki/<lang>/content/**/*.md`、`wiki/memory/*.md`，解析 front matter 与 `<cite>`，算 token，映射 tier |
| 改哪些文件 | 新增 `lib/prepare/units.mjs`；`lib/products.mjs` 新增 `parseCardFrontMatter(content)`（约 20 行）；新增 `test/prepare-units.test.mjs` |
| 依赖 | 步骤 1（要算 token） |
| 测试设计 | T-U1：卡片 fixture（含 `kind/name/category/scope/source_files`）→ 单元含全部字段。T-U2：页面 fixture（`<cite>` 含 `file://`）→ 提取出引用列表。T-U3：记忆 fixture（`## 主题` + `- **结论**：`）→ `name` 取主题、`category` 取 `"记忆"`（新类别，tier=NORMAL）。T-U4：**front matter 损坏（YAML 语法错）→ 该卡跳过，其余正常，产生 warning**，不整体失败。T-U5：tier 映射表全覆盖——10 个已知 category 各断言一次 + 未知 category `"新类型"` → NORMAL。T-U6：`memory/PROJECT.md` 只有一个（不分语言），断言它被扫到且不重复 |

### 步骤 4：`filter.mjs` 去重与过滤

| 项 | 内容 |
|---|---|
| 做什么 | D1/D2/D3 去重 + F1~F5 过滤；F3 复用抽出的 `isShellProduct` |
| 改哪些文件 | 新增 `lib/prepare/filter.mjs`；`lib/products.mjs` 新增 `isShellProduct(refs, existsFn)`（约 10 行）并让 `kb_cleanup` 改用它；新增 `test/prepare-filter.test.mjs` |
| 依赖 | 步骤 3（输入是单元） |
| 测试设计 | T-F1：同 path 两次命中，level 分别为 L1/L3 → 保留 L1。T-F2：zh/en 同主题 → 只留 zh（`lang=zh`），en 项进 `lang_missing`。T-F3：卡片 `安全设计.md` + 页面 `安全设计/安全设计.md` → 留卡片，页面进 `notes` 且 `superseded_by` 指向卡片。T-F4：`source_files` 全部不存在 → 剔除 + `stale_product` warning。T-F5：`tokens=1300 > max_item_tokens=1200` → 剔除 + `reason:"item_too_large"`。T-F6：词袋来源且标题零重叠 → 剔除，**不进 gap**，但 `filtered_low_confidence` 计数 +1。T-F7：`kb_cleanup` 与 `filter` 对同一 fixture 给出**相同**空壳判定（防漂移） |

### 步骤 5：`budget.mjs` 分配算法

| 项 | 内容 |
|---|---|
| 做什么 | `normalizeBudget` + `allocate`（§5.4 伪代码）+ E1~E7 边界 |
| 改哪些文件 | 新增 `lib/prepare/budget.mjs`；新增 `test/prepare-budget.test.mjs` |
| 依赖 | 步骤 1（token 数由外部传入，不强依赖） |
| 测试设计 | **这是最需要覆盖的一步**。T-B1（**缺陷回归**）：用 lead 实测的 7 张卡（744/592/454/489/347/244/183，tier 分别 HIGH×3/NORMAL×2/LOW×2），budget 2000/5 → 断言 `provided` 恰为 3 篇（744+592+454=1790），**且不含 183 的技术栈**（钉死「低优先级不挤占」）。T-B2：同上 budget 1200/3 → 断言含 744+454，**不含 592**（HIGH 部分供给），且 `stopReason === "higher_tier_incomplete"`。T-B3（E1）：budget 300 → `provided` 为空 + `reason:"budget_too_small"` + `min_budget_hint === 454`（最小 HIGH）。T-B4（E6）：只有 LOW 层候选 → 正常供给，`tierStatus.HIGH.state === "no_candidates"`。T-B5（E7）：10 个 100t 单元，budget 2000/5 → 5 篇，第 6 项 `reason:"max_items"`。T-B6：`max_items=0` → 归一化为 1 + warning。T-B7：`max_item_tokens > max_tokens` → 归一化为 `max_tokens`。T-B8（**确定性**）：同输入调用 10 次，`provided` 的 path 序列完全一致。T-B9：`provided` 顺序为 HIGH→NORMAL→LOW（不是按 path 排序） |

### 步骤 6：`gap.mjs` 状态判定与文案

| 项 | 内容 |
|---|---|
| 做什么 | 五种状态判定 + `reason` 优先级 + `advisory` + `hint` 生成 |
| 改哪些文件 | 新增 `lib/prepare/gap.mjs`；新增 `test/prepare-gap.test.mjs` |
| 依赖 | 步骤 4、5（输入是过滤与分配结果） |
| 测试设计 | **T-G1（红线）**：`mappingMissing = ["a.go"]` 且 `deduped = []` → `reason` 必须是 `"mapping_missing"`，**绝不能是 `"not_found"`**。T-G2：`mappingMissing` 非空但同时有供给 → `reason` 仍按 §6.3 优先级判定（有 `budget_exhausted` 时后者优先？**不**——按 §6.3，`mapping_missing` 排第 3、`budget_exhausted` 排第 4，所以 mapping_missing 优先）。T-G3：同时有 `stale` 与 `budget_exhausted` → `reason === "stale_or_unverified"`。T-G4：无任何状态 → `is_complete: true`，`status: "complete"`。T-G5：`index_unavailable` + 有 L1 供给 → `status: "partial"`，不是 `blocked`。T-G6（E4）：全空 → `reason:"not_found"` 且 `candidate_domains` 非空（来自模块表）。T-G7：`hint` 文案断言——`mapping_missing` 的 hint 必须包含「不代表项目没有相关知识」，`not_found` 的 hint 必须包含「未找到」且**不含**「不代表」。**这两条是防文案写歪的唯一手段** |

### 步骤 7：`candidates.mjs` 五级检索

| 项 | 内容 |
|---|---|
| 做什么 | L1~L5 串联、候选去重累加、停止判据、`levelTrace` |
| 改哪些文件 | 新增 `lib/prepare/candidates.mjs`；新增 `test/prepare-candidates.test.mjs` |
| 依赖 | 步骤 2（模块索引）、3（单元）、4（`isShellProduct`） |
| 测试设计 | T-C1（L1）：`files=["internal/config/config.go"]` + 已知 srcMap → 命中 6 卡，`level==="L1"`。T-C2（**mapping_missing 产生点**）：`files=["internal/api/jobs.go"]`（实测未被覆盖的源码）→ `candidates` 为空 + `mappingMissing` 含该文件。T-C3（L2 跳过）：`_index.yaml` 缺失 → `levelTrace` 里 L2 `skipped`，L3 仍执行。T-C4（L3 排除源码）：mock `search` 被调用时**必须**收到 `kind:"wiki"`。T-C5（停止判据）：`max_items=2` 时 L1 命中 10 个 → 停止，`stopped_at === "L1"`。T-C6（不覆盖）：同一 path 先被 L1 命中后又被 L3 命中 → `level` 仍为 `"L1"`。T-C7（L5）：全空 → `candidateDomains` 非空 |

### 步骤 8：`index.mjs` 编排 + 工具接线

| 项 | 内容 |
|---|---|
| 做什么 | 阶段 0→6 串联；`lib/tools/prepare.mjs` 处理器；`schema-search.mjs` 声明；`search.mjs` 分发 |
| 改哪些文件 | 新增 `lib/prepare/index.mjs`、`lib/tools/prepare.mjs`；改 `lib/tools/schema-search.mjs`、`lib/tools/search.mjs`；新增 `test/prepare-e2e.test.mjs` |
| 依赖 | 步骤 1~7 全部 |
| 测试设计 | T-E1：完整 fixture 知识库（3 卡片 + 1 页面 + 1 记忆 + 1 `_index.yaml`）→ `kb_prepare` 返回 `ok:true`，`provided` 非空，`gap` 结构完整（五个状态字段全在）。T-E2：`targetPath` 不存在 → `ok:false` + 明确错误码（**唯一的硬失败路径**）。T-E3：空知识库（无 wiki/）→ `ok:true` + `status:"blocked"` + `subcode:"knowledge_root_missing"`。T-E4：`kb_prepare` 在只读知识库（`chmod -R a-w`）下正常工作（**复用 P0-B 的只读理念**）。T-E5：调用前后知识库文件 hash 不变（**`kb_prepare` 必须纯只读**，参照 `test/readonly.test.mjs` 的做法）。T-E6：返回值 JSON 可被 `JSON.parse`，且 `provided` 每项都有 `lang` 字段（§8.4 的结构性保证） |

### 步骤 9：`required` 字段与阻断

| 项 | 内容 |
|---|---|
| 做什么 | front matter 读 `required`/`required_reason`；`REQUIRED` 层；`required_knowledge_missing` 阻断 |
| 改哪些文件 | `lib/prepare/units.mjs`（读字段）、`lib/prepare/budget.mjs`（新增层）、`lib/prepare/gap.mjs`（阻断状态）、`AGENTS.md` §2.7；新增 `test/prepare-required.test.mjs` |
| 依赖 | 步骤 5、6 |
| 测试设计 | T-R1：`required: true` 的单元 tier 为 `REQUIRED`，排在 HIGH 之前。T-R2：`required` 单元被预算排除 → `status:"blocked"` + `reason:"required_knowledge_missing"` + `must_read` 含该 path。T-R3：`must_read` 的路径可直接作为 `kb_read_knowledge` 的 `relPath`（用 `safeReadUnder` 断言可读）。T-R4：**无 `required` 字段的旧卡片行为完全不变**（回归：与步骤 8 的 T-E1 结果一致）。T-R5：`required` 单元全放入 → 不阻断，`status` 由其余状态决定 |

### 步骤 10：`kb_stats` 增加映射覆盖率常驻指标

| 项 | 内容 |
|---|---|
| 做什么 | `kb_stats` 已有 `source.coverage`（`lib/tools/admin.mjs:93-98`），补充：`module_index` 状态、`gap 高频项`（可选） |
| 改哪些文件 | `lib/tools/admin.mjs`（约 +10 行） |
| 依赖 | 步骤 2 |
| 测试设计 | T-S1：`kb_stats` 返回含 `module_index: { ok, modules, implicit }`。T-S2：覆盖率仍为字符串百分比格式（不破坏现有消费方） |

**为什么把这一步放最后**：它不是 `kb_prepare` 的必要条件，但 `docs/READONLY-AUDIT-R2.md` §核查 1 明确建议
「把映射覆盖率做成 `kb_stats` 的常驻指标，否则永远不知道有一半源码是盲区」。放在最后避免拖慢主线。

### 依赖图

```
1 token-estimate ──┬─> 3 units ──> 4 filter ──┐
                   │                           ├─> 6 gap ──┐
2 module-index ────┴─> 7 candidates ───────────┘           ├─> 8 index 编排 ─> 9 required ─> 10 stats
                     (7 也依赖 4 的 isShellProduct)         │
                                        5 budget ───────────┘
```

**提交粒度建议**：步骤 1~7 各一个提交（每个都是独立可测的纯模块），
步骤 8 一个提交（接线，此时功能才对外可用），步骤 9、10 各一个提交。
**不要合并步骤 1~7**——它们是 7 个独立的小模块，合并后一旦某个测试失败很难定位。

---

## 十二、风险与不做的事

### 12.1 明确不做（本轮）

| 不做 | 理由 |
|---|---|
| **Embedding / 语义检索** | `docs/BRIEFING-for-GPT.md` §2.3 实测三种方案本机全部不可用；且任务书明确「不急着做」。P1 的 L4 用「放宽的 TF-IDF + scope 校验」兜底即可。**真做了 embedding，L4 也只是从「低置信」变成「中置信」，不改变架构。** |
| **图谱升级（补 `calls` 边）** | `docs/READONLY-AUDIT-R2.md` §核查 4 实测 273 条边零调用关系、830 个函数节点是死节点。补 `calls` 需要为 5 种语言写函数级调用抽取，成本高；而 `_index.yaml` 的模块级导航已能覆盖「改 A 要看 B」的主要场景。**先验证模块级够不够，再决定要不要函数级。** |
| **源码函数级切块** | 任务书已推迟到 P2。P1 的 `kb_prepare` **不返回源码**，只返回知识产物路径。源码取证由 agent 自己 `read`/`grep`。 |
| **BM25** | L3-b 留空。现有 TF-IDF 在「关键词明确」场景表现可接受（`docs/BRIEFING-for-GPT.md` §4.2：「查询词与文档有字面重叠时命中良好」），BM25 的收益主要在长文档归一化，而知识产物中位仅 374t，长度差异不大。**收益不抵实现成本。** |
| **`depends_on` 耦合强度字段** | `docs/P0-DELIVERY.md` §六已定「非必做」。当前瓶颈是覆盖率 45.7%，不是强度精度。 |
| **`kb_prepare` 返回正文** | §10.1 已论证：返回正文等于抹掉预算的意义。 |
| **修改 `kb_search`** | 两者分工明确（§1.4）。P1 不动 `kb_search`，避免引入回归。 |

### 12.2 已知风险（必须写进实施者视野）

| # | 风险 | 影响 | 缓解 |
|---|---|---|---|
| R1 | **覆盖率只有 45.7%** | `mapping_missing` 会是最高频 gap；给 `files` 时超过一半的文件查不到知识 | ① `gap` 文案必须说清「不代表项目没有知识」（§6.2）；② 把覆盖率做成 `kb_stats` 常驻指标（步骤 10）；③ **根本解法是补卡片，不是改代码**——P1 只能如实报告，不能凭空生成 |
| R2 | **`category → tier` 只在 yiqi-panel 验证过** | 换项目可能某类别占绝大多数，导致某层永远挤占 | ① 未知 category 取 NORMAL（§4.1）；② 层间熔断保证高层不被低层挤掉；③ 该映射应可配（未来放 `wiki/.meta/prepare-config.yaml`），**第一版硬编码但集中在 `units.mjs` 一处**，便于改 |
| R3 | **`scope: "**"` 的 3 张卡对任何任务都命中** | 每次供给被强制加 ~1495t 的候选，可能挤掉真正相关的 | 已用 0.6 降权（§3.2）。但**降权是启发式，没有实测依据支撑 0.6 这个具体值**——它是从「全域命中不应等同具体命中」这一原则推出的。实施后应观察实际排序是否合理，必要时调整 |
| R4 | **`token` 估算公式是反推的** | 与真实 tokenizer 有偏差（尤其中文标点、代码块） | 7 个锚点全部精确命中（§5.3），说明公式与 R2 的测量口径一致。**但 R2 的测量口径本身可能就是估算**——若将来接入真实 tokenizer，只需改 `token-estimate.mjs` 一处 |
| R5 | **模块索引缺失时回退读 13 个 `_module.yaml`** | 13 次 IO，且两者可能不一致 | 回退时记 warning；**优先信任 `_index.yaml`**（它是全局视图，更可能最新） |
| R6 | **`横切主题` 是隐式模块，没有 `depends_on`** | HIGH 层卡片无法参与模块扩展 | 它们靠 `source_files`/`scope="**"` 命中（实测 3 张都能命中 config.go），不依赖模块扩展。**但这是数据缺陷，不是设计缺陷**——建议后续把这 6 张卡补进 `_index.yaml` 作为一个模块 |
| R7 | **层间熔断会让预算利用率下降** | budget 2000 只用 1790（89.5%），极端情况（如 HIGH 层 2 篇 1800t + 1 篇 500t）只用 1800 | **这是刻意的取舍**：正确性 > 利用率。用不满的预算进 `gap.hint`，agent 可自行决定是否调高 |
| R8 | **新增 8 个模块文件，维护面积增加** | 每个新文件都可能成为将来超行数的债 | 预估行数全部 < 160（§10.3），留了 40 行余量。**若某文件实施后超 200 行，按职责再拆，不要压行** |

### 12.3 明确的风险取舍（写出来，避免实施者「优化」掉）

| 取舍 | 选了什么 | 放弃了什么 | 为什么 |
|---|---|---|---|
| 预算利用率 vs 优先级正确性 | 优先级正确性（层间熔断） | 预算用满 | 用满预算但给错层级，比少给几篇更糟 |
| 召回 vs 精确 | 精确（L1/L2 优先，L4 标低置信） | 更多候选 | 假确定性比不确定更危险 |
| `required` 阻断 vs 流畅 | 阻断（不突破预算） | 用户体验 | 用户设的预算是资源边界，工具无权替它决定 |
| 返回路径 vs 返回正文 | 路径 | 少一次工具调用 | 返回正文等于抹掉预算机制的意义 |
| 单一 `reason` vs 全状态平铺 | 单一主因 + 全状态 | 信息密度 | agent 需要一个词就能决策的入口；细节在 `states` 里 |

### 12.4 成功判据（P1 完成后怎么算成功）

| # | 判据 | 怎么验证 |
|---|---|---|
| 1 | `kb_prepare` 能在只读知识库上工作 | T-E4 |
| 2 | 调用前后知识库文件 hash 不变 | T-E5 |
| 3 | 「低优先级挤掉高优先级」缺陷已消除 | T-B1（budget 2000 时 183t 的技术栈不入选） |
| 4 | `mapping_missing` 与 `not_found` 在文案与字段上可区分 | T-G1 + T-G7 |
| 5 | `_index.yaml` 的 `scope` 真的被读取且能匹配 `dir/` 写法 | T-M1 |
| 6 | 同一输入两次调用结果完全一致 | T-B8 |
| 7 | 所有新增文件 < 240 行 | `wc -l lib/prepare/*.mjs lib/tools/prepare.mjs` |
| 8 | `npm test` 全绿（现有 44 项 + 新增约 55 项） | `npm test` |

---

## 附录 A：本文引用的实测数据来源索引

| 数据 | 出处 |
|---|---|
| 卡片 54 张、front matter 100% 完整、体积 168/374/744/552、总计 18837t | `docs/READONLY-AUDIT-R2.md` §核查 3 |
| 全部知识产物 66 个文件 / 30678 tokens | `docs/BRIEFING-for-GPT.md` §附录 A.2 |
| `buildSourceMap` 准确率 100%、覆盖率 45.7%（138→63） | `docs/READONLY-AUDIT-R2.md` §核查 1 |
| `_index.yaml` 13 模块、13/13 有 scope、12 有 depends_on | `docs/ARCH-REVIEW.md` §1.1 |
| 2 跳扩 11/13 模块 | `docs/ARCH-REVIEW.md` §1.2（本次复核更细：depends_on 1 跳从枢纽出发即 10/13） |
| `depends_on` 方向正确但耦合强度未区分 | `docs/READONLY-AUDIT-R2.md` §核查 2 |
| graph.db 1057 节点 / 273 边 / calls 0 / 830 死函数节点 | `docs/READONLY-AUDIT-R2.md` §核查 4 |
| schema 9303 → 7486 字符 | `docs/P0-DELIVERY.md` §五 |
| `readOnly` 必须驼峰 | `docs/READONLY-AUDIT-R2.md` §核查 9 + `docs/P0-DELIVERY.md` §三 |
| 绝对分数随规模漂移、ratio 稳定 | `docs/BRIEFING-for-GPT.md` §4.3 |
| 源码抢走 top-5 的 60~100% 名额 | `docs/ARCH-REVIEW.md` §1.3 / `docs/BRIEFING-for-GPT.md` §附录 A.1 |

**本次新增实测（本文首次给出，R2/BRIEFING 中没有）**：

| 数据 | 值 |
|---|---|
| `config.go` 完整扇出（4 类来源） | 15 个产物 / 10222 tokens（A 6卡2599 / B 2卡903 / C 1卡442 / D 6页6278） |
| wiki 页面 token 分布 | 11 个 / 11346t / 最大 1392t / **超 1200t 的有 2 个** |
| `scope: "**"` 的卡片 | 3 张（业务术语表 449 / 安全设计 592 / 错误处理与日志 454），合计 1495t |
| `横切主题` 目录 | 6 张卡，**不在 `_index.yaml` 的模块列表里** |
| `globToRegExp("internal/config/")` | 对 `internal/config/config.go` **返回 false**（12 个模块 scope 全部以 `/` 结尾） |
| `depends_on` 1 跳扇出 | 配置系统 1；核心框架与HTTP层 **10**（模块总数 13） |
| `related_to` 1 跳扇出 | 配置系统 3；核心框架与HTTP层 **12** |
| token 估算公式 | `cjk + (len-cjk)/4`，7 个文件全部精确命中 R2 数字 |
| 模块目录与 `_index` key 一致性 | 12/13 一致，唯一例外 `横切主题` |

---

## 附录 B：需要用户决策的 3 个点

> 这三处本设计已给出**推荐方案并已按推荐方案写完全文**，但它们是真正的产品取舍，实施前值得确认。

### 决策点 1：`GLOBAL_SCOPE_PENALTY = 0.6` 与 `MAX_DEPENDS_FANOUT = 3` 的取值

这两个数**没有实测依据**，是从原则推出的启发式：

- 0.6：让全域命中排在具体命中之后，但仍能进入 HIGH 层。若取 0.9 则几乎不降权，取 0.3 则可能让安全设计排到 LOW 层之后。
- 3：让扇出不至于在检索阶段做无用功，同时不至于漏掉关键依赖。

**为什么需要用户决策**：这两个值直接影响「安全设计/错误处理该不该进 top-3」。
若用户认为「安全约定必须永远出现在供给里」，`GLOBAL_SCOPE_PENALTY` 应更接近 1.0（不降权）；
若认为「全域命中就是噪声」，应更低。**这不是技术问题，是产品判断。**

### 决策点 2：`HIGH` 层不完整时用 advisory 还是阻断

本设计选 **advisory**（§7.1），理由见那里。但存在相反的合理主张：

> 「安全/外部集成/错误处理是横切约定，**没给全就等于没给**（半套约定比没有更危险，agent 会以为遵守了全部）。」

若采纳这个主张，`HIGH` 层不完整应升格为 `status: "blocked"`，代价是：
默认预算 2000 在 config.go 场景下 HIGH 层恰好完整（1790 < 2000），不会阻断；
但预算降到 1500 就会阻断——**这会让 `kb_prepare` 在预算偏紧时频繁不可用**。

**取舍点**：是「宁可不给也不给半套」还是「先给能给的 + 明确警示」。本设计选后者。

### 决策点 3：`kb_prepare` 是否应该自动补卡片（`mapping_missing` 的根治）

覆盖率 45.7% 意味着**过半源码没有知识**。P1 只如实报告 `mapping_missing`，
但报告本身不解决问题——agent 每次都会看到这个 gap。

三条路：
1. **只报告**（本设计）——诚实但治标不治本，用户需要另行补卡片。
2. **`kb_prepare` 顺带返回「建议补卡的源码清单」**（按模块聚合未覆盖的源码），
   让 agent/用户知道该补哪些，成本低（已有 `collectSourceFiles` + `buildSourceMap`）。
3. **自动生成卡片**——需要 LLM 调用，超出本地 MCP 服务器定位，且会引入质量问题。

**本设计选 1**（最小、不引入新风险），但 **2 的成本极低且价值明显**。
若用户认可，步骤 10 可顺带实现（`kb_stats` 已有覆盖率计算，加一个「未覆盖源码按模块分组」的输出即可）。

---

*本文所有数字均为本机实测或来自标注的既有文档。未新增任何 `.mjs` 业务模块，未修改任何现有代码。*
