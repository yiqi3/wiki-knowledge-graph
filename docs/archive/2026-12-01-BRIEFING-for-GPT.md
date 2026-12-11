# Repo Wiki 知识检索系统 —— 现状、实测与待辩论问题

> 用途：交给外部模型（GPT）独立评估。本文自包含，读者无需访问代码库。
> 编写日期：2026-12-01　数据来源：对本机运行中的系统直接实测。

---

## 一、项目是什么

**Repo Wiki** 是一个运行在本地的 MCP 服务器，为代码仓库自动生成并维护一份"随代码生长的知识库"，供 AI 编码代理（agent）在回答项目问题时检索使用。

它不是通用 RAG，而是**专门服务于"AI 理解代码库"** 的检索系统。使用者是一个编码代理：它遇到项目问题时会调用检索工具，拿到结果后决定要不要读源码。

### 知识产物（存于仓库内 `wiki/`）

| 产物 | 位置 | 说明 |
|---|---|---|
| Repo Wiki 页面 | `wiki/zh/content/**/*.md` | 结构化技术文档（架构、模块、数据库设计） |
| 知识卡片 | `wiki/knowledge/**/*.md` | 高密度知识单元，带 front matter `source_files` 溯源 |
| 长期记忆 | `wiki/memory/PROJECT.md` | 项目级约定（另有 `domains/*.md` 域分片） |
| 全局记忆 | `~/wiki-memory/GLOBAL.md`（仓库外） | 跨项目用户偏好 |
| 向量索引 | `wiki/index/vector/v5/index.db` | SQLite，派生，可重建 |
| 知识图谱 | `wiki/index/graph/v4/graph.db` | SQLite，派生，可重建 |

### 核心设计信条

> **图谱是索引，源码是事实。**

意思是：检索只负责"指路"，真正的答案必须回源码确认。

---

## 二、检索是怎么实现的（关键）

### 2.1 检索算法：不是语义向量，是词袋 + TF-IDF

核心在 `vector.js`。分词函数：

```js
export function tokenize(text) {
  const norm = text.toLowerCase();
  const tokens = [];
  const cjkSegs = norm.match(/[\u4e00-\u9fff]+/g) || [];
  for (const seg of cjkSegs) {
    for (const ch of seg) tokens.push(ch);              // 中文单字
    for (let i = 0; i < seg.length - 1; i++)
      tokens.push(seg.slice(i, i + 2));                 // 中文二元组
  }
  const words = norm.match(/[a-z0-9_]{2,}/g) || [];
  tokens.push(...words);                                // ASCII 整词
  return tokens;
}
```

打分函数（TF-IDF + 余弦）：

```js
const idf = (t) => Math.log((N + 1) / ((df.get(t) || 0) + 1)) + 1;
// 每文档权重 = tf * idf，查询向量与文档向量求余弦
score = dot / (Math.sqrt(dNorm2) * qNorm) * memWeight(path)
```

**结论：这是词袋模型（bag-of-words）+ TF-IDF + 余弦相似度，不含任何语义理解。** 名字里叫"向量检索"，但向量是稀疏词频向量，不是 embedding。

记忆权重分层：`PROJECT.md` ×3.0（项目记忆最高）、`GLOBAL.md` ×0.2（跨项目偏好只兜底）、其余 ×1。

### 2.2 切块粒度：一个文件 = 一个 chunk（无上限）

索引写入时：

```js
const tokens = tokenize(text.slice(0, 60000));
```

整个文件（截断到 60000 字符）被压成**一行** `chunks` 记录。表结构：

```sql
CREATE TABLE chunks(
  id INTEGER PRIMARY KEY,
  path TEXT NOT NULL,      -- 文件路径（没有行号、没有片段）
  kind TEXT NOT NULL,      -- wiki / memory / source
  mtime REAL NOT NULL,
  tokens TEXT NOT NULL     -- 整个文件的分词 JSON 数组
);
```

**没有分块、没有行号、没有片段正文。检索结果只有"路径 + 分数"。**

### 2.3 语义 embedding：骨架已写，实际一直降级

`embedding.js` 按优先级探测三种方案：onnxruntime-node → transformers.js → OpenAI 兼容 API。实测本机全部失败，日志：

```
[embedding] 跳过 onnxruntime-node：未设置 WIKI_EMBED_MODEL 模型路径
[embedding] @huggingface/transformers 不可用（未安装）：ERR_MODULE_NOT_FOUND
[embedding] 跳过 API：未设置 OPENAI_API_KEY / WIKI_EMBED_API_KEY
[embedding] 未检测到可用 embedding，保持哈希向量检索
```

即便探测成功，当前代码也只是**把状态附在返回值里**，不参与打分——注释明确写着"不改变 chunks 表 schema，不改变打分主流程"。

### 2.4 知识图谱与检索完全解耦

图谱（`graph.db`）存 `nodes(kind/name/file/line)` 与 `edges(type/src/dst)`，抽取 import/extends/implements/uses 关系。
**`kb_search` 从不查询图谱，图谱也从不参与排序。** 两者是并行的两个独立索引。

---

## 三、用户报告的症状

> "如果某一个项目使用的时间过长了，那个 AI 就会变得非常的愚笨。"
>
> "我不确定是不是模型降智的问题，还是说是我们这个目前知识图谱的问题。"
>
> "我并不希望通过阈值形式，因为一旦东西大了又是降智。"

**核心诉求：任何依赖"绝对分数阈值"的判据都不可接受，因为语料规模增长会让阈值失效。**

---

## 四、实测数据

### 4.1 切块粒度失控（在本机两个真实仓库上测得）

**仓库 A：本系统自身（55 个 chunk，平均 7050 tokens/块）**

| 文件 | tokens |
|---|---|
| `package-lock.json` | 37116 |
| `IMPROVEMENTS.md` | 31767 |
| `wiki-web.js` | 24842 |
| `lib/tools/schema.mjs` | 21723 |
| `vector.js` | 17885 |

**仓库 B：一个真实业务项目 `yiqi-panel`（207 个 chunk）**

| 文件 | tokens |
|---|---|
| `docs/诊断规则库.md` | **156602** |
| `docs/SECURITY_DESIGN.md` | 133556 |
| `docs/design/02-核心页面详细设计.md` | 101170 |
| `internal/diagnose/checkers_system.go` | 56130 |
| `docs/design/06-中文文案库.md` | 54373 |

**一个 15 万 token 的文件被压成一个向量。**

### 4.2 同义检索失效

```
Q: 登录鉴权    → total 28，top1 = test/split.test.mjs (0.0617)   ← 完全无关
Q: 认证        → total 21，top1 = guides/03-wiki-pages.md (0.1412) ← 完全无关
Q: 怎么加新工具 → total 46，top1 = lib/tools/context.mjs (0.0772)  ← 勉强沾边
Q: 端口配置    → total 34，top1 = wiki/memory/PROJECT.md (0.4177)  ← 命中
Q: 记忆写入    → total 43，top1 = wiki/memory/PROJECT.md (0.4022)  ← 命中
```

规律：**查询词与文档有字面重叠时命中良好；需要同义/近义推理时完全失效。** 「登录」与「认证」零共同字、零共同二元组，在词袋模型里就是正交向量。

### 4.3 绝对分数随语料规模单调漂移（受控实验）

实验设计：1 个明确相关文档（内容反复出现"端口配置"）+ N 个"沾边但无关"的噪音文档（同样含"配置""端口"等词），固定查询 `"端口配置"`，改变 N。

**绝对分数：**

| 噪音文档数 N | target 分数 | top1 分数 |
|---|---|---|
| 10 | 0.8169 | 0.8169 |
| 50 | 0.7735 | 0.7735 |
| 100 | 0.7532 | 0.7532 |
| 200 | 0.7297 | 0.7297 |
| 400 | 0.7090 | 0.7090 |
| 800 | 0.6906 | 0.6906 |

→ 同一个相关文档，分数从 **0.8169 单调跌到 0.6906**，N 涨 80 倍，分数掉了 15%，且趋势未收敛。
→ **任何写死的绝对阈值（如 `score < 0.15 丢弃`）都会随库增长而失效。用户判断正确。**

**相对间隙（同一实验）：**

| N | top1 | top2 | gap | **ratio = top2/top1** |
|---|---|---|---|---|
| 10 | 0.8169 | 0.4685 | 0.3484 | **0.574** |
| 50 | 0.7735 | 0.4795 | 0.2940 | **0.620** |
| 100 | 0.7532 | 0.4699 | 0.2833 | **0.624** |
| 200 | 0.7297 | 0.4509 | 0.2788 | **0.618** |
| 400 | 0.7090 | 0.4314 | 0.2776 | **0.608** |
| 800 | 0.6906 | 0.4100 | 0.2806 | **0.594** |

→ **ratio 在 0.57~0.62 之间几乎是一条水平线**，规模涨 80 倍几乎不动。相对判据对规模免疫。

### 4.4 一次检索的真实上下文代价

以本仓库为例，agent 调用一次 `kb_search(topN=5)` 后，若按"图谱是索引，源码是事实"的指示去 `read` 命中的 5 个文件：

```
查询「知识图谱怎么建」
  README.md                      score=0.18    5593 chars
  graph.js                       score=0.1048   792 chars
  skills/wiki-knowledge/SKILL.md score=0.0861  4167 chars
  lib/graph/db.mjs               score=0.0721  1584 chars
  IMPROVEMENTS.md                score=0.0634  9633 chars
  → 合计 21769 chars ≈ 13606 tokens

查询「记忆写入」
  wiki/memory/PROJECT.md         score=0.4022  1050 chars
  README.md                      score=0.137   5593 chars
  guides/04-execution.md         score=0.1361  2579 chars
  wiki/memory/domains/process.md score=0.1357   252 chars
  IMPROVEMENTS.md                score=0.1137  9633 chars
  → 合计 19107 chars ≈ 11942 tokens
```

**一次检索 + 读取 ≈ 12000~14000 tokens。** 而且注意：`README.md` 和 `IMPROVEMENTS.md` 在**两次不同查询里都出现**——因为它们是大文件，词项覆盖广，几乎对任何查询都有微弱相关度，于是被反复带回上下文。

### 4.5 知识库自身的成熟度

| 仓库 | 页面 | 卡片 | 记忆 | 向量 chunk | 图谱节点/边 | 源码覆盖率 |
|---|---|---|---|---|---|---|
| 本系统自身 | **0** | **0** | 4 | 55 | 200 / 82 | **0.0%** |
| `yiqi-panel` | 11 | 54 | 4+2 | 207 | 102 / 33 | 44.9% |
| `dsh-remote-dev` | 0 | 0 | 0+2 | 0 | 0 / 0 | 0.0% |

**本系统自己没有知识库**（覆盖率 0%）——在这个仓库里检索，命中的全是源码文件文本本身，等于只有全文 grep，没有知识层。

`yiqi-panel` 有 54 张卡片，但变更检测显示 **21 个文件已变更、6 个新增**，对应的 `affected` 卡片清单已算出，但**没有被处理**——卡片正在过期。

### 4.6 两个工程缺陷

**(a) 检索即写库。** `kb_search` 是只读操作，但它调用的 `openDb` 里包含 DDL 和 DELETE：

```js
db.exec(`CREATE TABLE IF NOT EXISTS chunks(...)`);
db.exec("DELETE FROM chunks WHERE id NOT IN (SELECT MIN(id) FROM chunks GROUP BY path)");
db.exec("CREATE UNIQUE INDEX IF NOT EXISTS idx_chunks_path_uniq ON chunks(path)");
```

实测在无写权限环境下：`{"ok":false,"error":"attempt to write a readonly database"}`
→ **检索直接失败，而不是降级。**

**(b) Web UI 实际不可用。** `curl http://127.0.0.1:9112/` 返回 `HTTP 405 {"error":{"code":-32600,"message":"Method Not Allowed"}}`。
原因：systemd unit 里写了 `Environment=WIKI_DISABLE_WEB=1`。且即便跑起来，页面也只渲染「统计 + 图谱 SVG + 文件列表」，**没有搜索框、没有正文阅读**——是看板，不是知识库浏览器。

---

## 五、我的诊断（请重点挑战这部分）

我把"AI 变笨"拆成三个独立机制，并给出各自的证据强度。

### 机制 1：返回单元体量无界（我认为这是主因，置信度高）

检索返回的是**路径**，agent 必须 `read` 整个文件。而 chunk 是文件级的，没有上限。所以：

- 文件 500 行 → 读进来 500 行
- 文件 15000 行（`诊断规则库.md`）→ 读进来 15000 行

**上下文消耗与"命中文件有多大"线性相关，而命中文件大小随项目年龄单调增长。**

更糟的是大文件的**词项覆盖广**，导致它对几乎任何查询都有微弱相关度，于是被反复带进 top-5，反复整文件读取。实测中 `IMPROVEMENTS.md`（9633 chars）在两次完全不同的查询里都排进前 5。

**这个机制不依赖任何阈值，加什么阈值都救不了。**

### 机制 2：字面匹配导致的语义鸿沟（置信度高）

词袋模型无法连接「登录」↔「认证」。查询用词与知识库用词不一致时，检索完全失效，agent 拿不到有用信息 → 表现为"变笨"。

**这个机制与规模无关，新项目也一样存在**，但新项目里 agent 可以直接读全部源码兜底，所以症状不明显；老项目读不完，症状就暴露了。

### 机制 3：语料增长摊薄相关性（置信度中，已用数据证实存在但幅度温和）

受控实验显示绝对分数随 N 增长单调下降（0.8169 → 0.6906）。但**相对排序（ratio）保持稳定**（0.574 → 0.594）。

所以：**top-1 一直是对的，问题不在排序质量，而在于"没有任何机制根据规模调整返回策略"。** 固定返回 top-5 意味着：库里 10 个文件时返回 50% 的库，库里 200 个文件时返回 2.5% 的库——**同一个 k，信噪比随规模变化**。

### 我排除掉的假设

| 假设 | 排除理由 |
|---|---|
| 模型降智 | 降智是全场景一致的；用户描述的是"随项目年龄单调变差"，这是工程问题的特征 |
| 知识图谱的问题 | 图谱与检索完全解耦（`kb_search` 不查图谱，图谱不参与打分），既没帮忙也没拖累。图谱只有 200 节点 82 边，信息密度过低 |
| 网页版导致 | Web UI 只读展示，不参与检索链路。它坏了但无关 |

---

## 六、我的候选方案（请攻击）

### 方案 A：检索单元恒定化（我认为这是唯一治本的方向）

把 chunk 从"文件"改为"语义单元"（函数/类/Markdown 小节），每块 token 数有上限（400~800）。检索直接返回**片段正文**，而不是路径。

关键性质：**无论文件多大、库多大，单次检索返回的上下文体量恒定。** 这从根本上切断了"项目变老 → 上下文膨胀"的因果链。

代价：需要为每种语言写切分规则（JS/Go/PHP/Python/Java + Markdown），且要处理"跨块上下文丢失"。

### 方案 B：token 预算制（替代阈值）

不用"分数够不够"来判断，而是"给定一个固定 token 预算（如 2000），按分数从高到低填充，填满为止"。

好处：判据是**预算**而非**阈值**，天然规模免疫，且直接控制了下游成本。

### 方案 C：混合检索（BM25 + embedding + RRF 融合）

代码场景中，精确匹配（函数名、变量名、错误信息）往往比语义相似更重要，BM25 可能优于纯向量。中文需要好的分词。可选接入本地 embedding（`@huggingface/transformers` + `bge-small-zh`，纯 JS，首次下载约 200MB 模型）。

### 方案 D：知识库衰减

老文档按 `updated` 时间降权，或把"长期未被命中 + 引用源码已变"的卡片归档，**让分母不再单调增长**。

### 我明确不建议的

- **不在图谱上继续投入。** JS/Go 的 import 关系用 `grep -r "^import"` 一条命令就拿到了，比图谱准。除非要做跨语言调用链分析，ROI 很差。
- **不用绝对分数阈值。** 用户已经指出会随规模失效，我用数据证实了。

---

## 七、请你（GPT）回答的问题

1. **机制 1 是不是真的主因？** 我的证据是"一次检索 + 读取 ≈ 12000~14000 tokens"和"大文件被反复带入 top-5"。这个推理链有没有漏洞？有没有可能真正的瓶颈在别处（比如 agent 的检索调用频率、或知识库质量本身）？

2. **方案 A（切块）与方案 B（token 预算制）哪个优先级更高？** 我倾向先做 A，但 B 更便宜。有没有理由认为 B 应该先行？

3. **"上下文体量恒定"这个目标本身是否成立？** 如果切块后每个 chunk 800 token，返回 5 个就是 4000 token，仍是常数——但这个常数是否足以支撑复杂问答？会不会因为片段过碎而丢失跨文件推理能力？

4. **代码检索场景下，BM25 是否应该优先于向量检索？** 大量工程实践（如源码搜索引擎）用的是精确匹配 + 符号索引，而不是语义向量。我们是不是在错误的方向上投入？

5. **知识图谱该保留还是砍掉？** 它现在与检索解耦、信息密度低（200 节点 82 边），但"跨文件调用链"确实是 grep 不擅长的。保留的正当理由是什么？

6. **有没有我完全没想到的机制？** 特别是：为什么症状表现为"同一个项目用久了才变笨"，而不是"所有项目都笨"？这个"项目年龄相关性"还能用什么解释？

7. **如果只能改一处，改哪里？**

---

## 八、外部参考（已核实的原文）

**Anthropic《Contextual Retrieval》(2024-09-19)**
- 传统 RAG 的问题："traditional RAG solutions remove context when encoding information, which often results in the system failing to retrieve the relevant information"
- 方法：Contextual Embeddings + Contextual BM25
- 效果：失败检索减少 **49%**，叠加 reranking 后减少 **67%**
- 重要提醒：**"If your knowledge base is smaller than 200,000 tokens (about 500 pages of material), you can just include the entire knowledge base in the prompt... with no need for RAG"**
- 来源：https://www.anthropic.com/news/contextual-retrieval

**Pinecone《Chunking Strategies for LLM Applications》(2025-06-28)**
- 分块的两个理由：让 embedding 模型能装进上下文窗口；让 chunk 本身含有可检索的信息
- "If the chunk contains a set of sentences that aren't useful without context, they may not be surfaced when querying"
- 来源：https://www.pinecone.io/learn/chunking-strategies/

**Anthropic《Effective context engineering for AI agents》(2025-09-29)**
- 核心观点：从 prompt engineering 转向 context engineering，即"curating and maintaining the optimal set of tokens during LLM inference"
- 来源：https://www.anthropic.com/engineering/effective-context-engineering-for-ai-agents

---

## 九、附：技术栈与规模

- 运行时：Node.js ≥ 22（使用内建 `node:sqlite`）
- 依赖：`@modelcontextprotocol/sdk`、`fast-glob`、`js-yaml`（仅三个）
- 代码规模：约 5400 行 JS/MD
- 传输：stdio 或 HTTP（`POST /mcp`，端口 9112）
- 检索实现：`vector.js`（288 行）
- 图谱实现：`graph.js` + `lib/graph/`（约 600 行）
- 工具数：18 个 MCP 工具，schema 合计 9303 字符

---

*本文所有数字均为本机实测，非估算。受控实验的临时脚本已删除。*

---

# 附录 A：重大修正（2026-12-01 二次分析）

> 本附录推翻正文章节五的部分结论。请优先阅读本附录。

## A.1 一个决定性的事实：知识库根本不该用检索

用户提供了一个参照物：Qoder（原 Quest）的知识中心让同一个模型"变得特别聪明"。查阅其官方文档后，发现其设计与本项目**根本不同**。

### Qoder 的实际架构（来自 docs.qoder.cn）

它把上下文分成**三个互不混用的层面**：

| 层面 | 机制 | 是否走检索 |
|---|---|---|
| **Repo Wiki** | 结构化文档，开启「智能体引用」后**自动作为上下文注入** | ❌ 不检索，注入 |
| **知识卡片** | 架构/规约/技术栈，同样「智能体引用」注入 | ❌ 不检索，注入 |
| **记忆** | 全局记忆 + 项目记忆，会话开始注入 | ❌ 不检索，注入 |
| **工作区索引** | 源码向量索引（云端生成 embedding） | ✅ 只有源码走检索 |

关键设计：**"知识"是注入的常量，"源码"才是检索的变量。**

Qoder 文档原文（记忆页）明确区分三者用途：
- 记忆 → 跨任务复用的偏好、背景和经验
- Repo Wiki → 由代码库生成并随项目理解持续使用的项目知识
- 知识库 → 团队维护、可被多个任务复用的结构化资料

### 本项目做了相反的事

本项目的 `kb_search` 把 **wiki 页面 + 知识卡片 + 记忆 + 源码** 全部塞进同一个向量索引，混在一起 top-k 检索。

实测本仓库索引构成：

```
chunks by kind: [{"kind":"memory","c":3},{"kind":"source","c":52}]
```

四个真实查询的 top-5 构成：

| 查询 | top5 构成 | 命中文件 |
|---|---|---|
| 知识图谱怎么建 | source×5 | README.md, graph.js, SKILL.md, db.mjs, IMPROVEMENTS.md |
| 记忆写入 | memory×2, source×3 | PROJECT.md, README.md, 04-execution.md, process.md, IMPROVEMENTS.md |
| 端口配置 | memory×1, source×4 | PROJECT.md, wiki.mjs, SKILL.md, README.md, 01-recon.md |
| 敏感文件 | source×3, memory×2 | ignore.mjs, PROJECT.md, process.md, 01-recon.md, vector.js |

**每次检索 5 个名额里，有 3~5 个被源码占走。知识产物几乎没机会出现。**

## A.2 决定性测量：全量注入比检索更便宜

对真实项目 `yiqi-panel` 的知识产物做完整统计：

```
知识产物（knowledge/** + zh/content/** + memory/**）:
  文件数: 66
  总 token: 30678
  最大单文件: 1392 tokens（zh/content/核心功能模块/第三方登录.md）
  最小 10 个文件平均: 177 tokens
```

对比当前检索路径的实测消耗：

| 方案 | token 成本 | 覆盖知识产物 | 知识密度 |
|---|---|---|---|
| **当前：kb_search(topN=5) + read 命中文件** | **12000~14000** | **5 / 66（7.6%）** | 低（含 3~5 个源码噪音） |
| **全量注入全部知识产物** | **30678** | **66 / 66（100%）** | 100% |

Anthropic《Contextual Retrieval》原文明确给出的判据：

> "If your knowledge base is smaller than 200,000 tokens (about 500 pages of material), you can just include the entire knowledge base in the prompt that you give the model, with no need for RAG or similar methods."

**这个项目的知识库是 30678 tokens，而判据是 200,000 tokens。差了 6.5 倍。**

**结论：在这个规模下，检索不但没有帮助，还是净损失——花了 40% 的成本，只看到 7.6% 的知识，且混入大量源码噪音。**

## A.3 重新解释"用久了变笨"

原来的诊断（附录前正文第五节）把主因归给"返回单元体量无界"。**修正如下：**

真正的主因是 **覆盖率随库增长单调下降**，而 top-k 是固定的：

| 知识产物数量 | 检索 5 个的覆盖率 |
|---|---|
| 10 | 50% |
| 30 | 17% |
| 66（yiqi-panel 现状） | **7.6%** |
| 200 | 2.5% |

**同一个 k=5，项目越老，AI 看到的比例越小。这就是"用久了变笨"的精确数学表达。**

这也解释了为什么 Qoder 的同类功能让人"变聪明"：它根本不筛，全给你。

## A.4 关于分块的补充证据

用户提供的《RAG Chunking Strategies (2026)》给出的决策矩阵：

| 文档类型 | 查询模式 | 推荐策略 | Chunk Size |
|---|---|---|---|
| 技术文档、API 参考 | 具体事实查找 | Recursive（代码感知） | 256-512 tokens |
| Markdown 博客 | 概念解释 | Recursive + 句间重叠 | 512-1024 tokens |
| PDF 论文 | 多步推理 | Semantic + hierarchical | 512 child / 2048 parent |
| **代码仓库** | **函数/类查找** | **Language-aware recursive** | **1024-2048 tokens** |

以及关键论断：

> "Chunks too large: The embedding captures an average of many topics. When you search for a specific detail, the similarity score gets diluted by unrelated content in the same chunk."
>
> "Chunking is not a preprocessing detail. It is an architectural decision that determines the upper bound of your retrieval quality. No amount of embedding model tuning or vector search optimization can recover information that was shredded or buried by a poor chunking strategy."

分块章节的量化收益：
- 固定长度 → 递归切分：结构化文档召回率 +5~12%
- 固定长度 → 语义切分：叙述型文档准确率 +10~20%
- 加 10~20% 重叠：挽回 60~70% 的边界信息损失
- 分层切分（小块检索、父块返回）：复杂多跳问答 +15~25%

**注意：这些收益都是"检索质量"层面的。而 A.2 的测量表明，在这个规模下根本不该检索——所以分块的优先级应该下调。**

## A.5 修正后的方案排序

| 优先级 | 方案 | 理由 |
|---|---|---|
| **P0** | **知识层全量注入，退出检索** | 30678 tokens ≪ 200000 判据；消灭 7.6% 覆盖率的根本问题 |
| **P0** | **知识层与源码层索引分离** | 现在 top-5 里 3~5 个名额被源码占走，知识产物根本没机会 |
| P1 | 源码层切块（函数/类级，1024-2048 tokens） | 源码确实需要检索，且确实需要切块 |
| P1 | 知识层分层读取（目录 → 按页） | 当知识产物超过 ~150K tokens 时，从"全量"退化为"目录+按需读页"，而不是 top-k |
| P2 | 语义 embedding | 只对源码层有意义（"登录"↔"认证"） |
| P2 | 知识库衰减 / 增量纪律 | 控制分母增长 |

**关键设计原则变更：**

> 原信条：**图谱是索引，源码是事实。**
>
> 新信条应加一条：**知识是常量（注入），源码是变量（检索）。**

## A.6 需要 GPT 重新回答的问题

1. 全量注入 30678 tokens 是否真的优于 top-5 检索？考虑到 prompt caching（Anthropic 称可降本 90%、降延迟 2x+），这个结论是否更强？
2. 知识产物增长到多少时，应该从"全量注入"切换为"分层读取"？Anthropic 的 200K 判据是否适用于"每次会话都要用"的场景（而非"偶尔查一次"）？
3. 如果知识层全量注入，那么"检索"只剩下源码一个用途——这时候还需要向量检索吗？还是纯 grep / 符号索引（如 ctags、tree-sitter）更合适？
4. 知识层与源码层分离后，知识图谱还有什么存在意义？
5. 这个设计是否有一个根本缺陷：全量注入意味着每次会话开头就吃掉 30K tokens，对长会话是否反而更糟？
