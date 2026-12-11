# 架构整改讨论文档：从「检索系统」到「上下文供给系统」


> **状态标记（2026-12-12 文档清点）**：本文是 2026-12-01 的历史过程留档（讨论稿），结论已落地为 P1 实现（`kb_prepare` 与模块表读取链路），正文不再更新。仍被代码注释引用（`lib/prepare/module-index.mjs`、`lib/prepare/candidate-domains.mjs`），**路径不要改**。现状与后续入口见 `docs/README.md`。

> 状态：**仅讨论，未改任何代码。**（原文，保留）
> 日期：2026-12-01
> 输入：外部模型（GPT）提出的三级供给架构 + 统一入口 `kb_prepare` 方案
> 本文任务：**代码现状核对 + 可行性分析**，回答 GPT 提出的三个前置问题。

---

## 〇、先回答 GPT 的三个问题（结论先行）

| 问题 | 结论 | 依据 |
|---|---|---|
| 1. 能否实现任务开始时的轻量级知识准备，而非全量注入？ | **能，且成本比预想低** | 实测导航层（54 卡片）仅 **1521 tokens**；但现有 `_index.yaml` 从没被读过，等于白写 |
| 2. 能否通过统一 MCP 工具完成知识发现+关联扩展+预算控制？ | **能，但关联扩展会爆炸，必须限深** | 实测 2 跳扩展就覆盖 11/13 模块；1 跳就够 |
| 3. 能否保证知识与源码检索完全分离，同时不牺牲召回？ | **能，而且分离后召回反而更高** | 实测 `buildSourceMap` 已能做确定性导航，62 条映射，无需向量 |

**但这三个问题都不是当前最大的问题。** 最大的问题是：**这套系统里最像「知识供给基础设施」的东西（`_index.yaml` / `_module.yaml` / `related_to` / `depends_on`）写进去之后，从来没有任何代码读过它。**

---

## 一、代码现状核对（逐条对照 GPT 方案）

### 1.1 GPT 说「第一级：项目导航，只提供知识目录」

**现状：基础设施 100% 存在，但完全没接线。**

```
$ grep -rn "_index\.yaml|_module\.yaml" --include=*.mjs --include=*.js .
lib/paths.mjs:6:   注释里提到
lib/tools/admin.mjs:99:  kb_init 里判断知识库是否存在
lib/tools/admin.mjs:120: kb_init 里统计 _module.yaml 数量
lib/tools/project.mjs:110: 写入 _module.yaml
lib/tools/project.mjs:126: 写入 _index.yaml
lib/tools/schema.mjs:63,77: 工具描述
```

**结论：`_index.yaml` 与 `_module.yaml` 只被「写入」和「计数」，从未被任何检索/读取路径消费。**

实测 `yiqi-panel` 的 `_index.yaml` 质量其实很好：

```
模块数: 13
有 scope: 13/13
有 depends_on/related_to: 12/13
```

13 个模块，每个都有 `scope`（源码 glob）、`depends_on`、`related_to`。**这是一张现成的项目导航图，只是没人用。**

**可行性：★★★★★（基础设施已在，只需接线）**

### 1.2 GPT 说「第二级：智能知识检索，含关联扩展」

**现状：`kb_search` 是纯词袋 top-k，与 `_index.yaml` 零关联。**

实测 `buildSourceMap`（`lib/products.mjs`）已经能给出**确定性**的「源码 → 知识产物」映射，共 62 条：

```
文件: internal/api/handlers_auth.go
   -> knowledge/zh/核心框架与HTTP层/概述.md
   -> knowledge/zh/核心框架与HTTP层/编码规范.md
   -> knowledge/zh/横切主题/第三方登录接入.md
   -> zh/content/核心功能模块/第三方登录.md
   -> zh/content/API接口文档/HTTP API.md

文件: internal/authplatform/authplatform.go
   -> knowledge/zh/横切主题/第三方登录接入.md
   -> zh/content/核心功能模块/第三方登录.md
```

**这比向量检索准得多**——给定一个源码文件，直接列出相关知识产物，不需要猜。

**但有一个严重问题：扇出失控。**

```
文件: internal/config/config.go
   -> 12 个知识产物（3 张横切卡片 + 4 张配置系统卡片 + 5 个 wiki 页面）
```

单个文件命中 12 个产物，全读进来就违背了「上下文经济性」。

**再看模块关联扩展（GPT 提的「相关知识补充发现」）：**

```
从 [配置系统, 横切主题] 1 跳扩展 → 2 个模块
2 跳扩展 → 11 个模块（总模块 13 个）
```

**2 跳就吃掉 85% 的模块图。** 如果按 GPT 设想的「顺着 depends_on/related_to 继续扩展」，会迅速退化为全量注入。

**可行性：★★★★☆（方法可行，但必须限深 1 跳 + 限扇出）**

### 1.3 GPT 说「第三级：源码事实验证」

**现状：`kb_search(scope=source)` 是同一个词袋索引，混在知识检索里。**

实测 top-5 的 kind 分布（本仓库）：

| 查询 | top5 构成 |
|---|---|
| 知识图谱怎么建 | **source×5** |
| 记忆写入 | memory×2, source×3 |
| 端口配置 | memory×1, source×4 |
| 敏感文件 | source×3, memory×2 |

**源码抢走 60~100% 的名额。** 这就是 GPT 说的「知识层与源码层必须分离」的直接证据。

**可行性：★★★★★（分离即可，无技术障碍）**

### 1.4 GPT 说「MCP 自动使用问题：靠项目级规则 + 统一入口」

**现状：本仓库根本没有 `AGENTS.md`。**

```
$ ls /root/wiki-knowledge-graph/AGENTS.md
ls: cannot access ...: No such file or directory
```

只有全局 `~/.dsh/AGENTS.md`（91 行，7625 字节），而它里面**没有任何一条**关于「什么任务该先调 kb_search」的规则。它写的是「会话开始读 kb_memory_read」「项目问题先 kb_search」——但**这条规则是靠全局规则文件约束的，不是靠项目自身**。

换句话说：**换一个 MCP 客户端，或者换一个不读全局 AGENTS.md 的代理，这套知识库就完全不会被使用。**

**可行性：★★★★★（补一个项目级 AGENTS.md 即可）**

### 1.5 GPT 说「18 个工具 schema 本身也占上下文」

**实测：**

```
18 工具 schema: 9303 字符，估算 3645 tokens
导航层（54 卡片目录）: 2467 字符，估算 1521 tokens
```

**工具 schema 是导航层的 2.4 倍。** 这是一个反直觉的发现：

> 我们为了「省上下文」而设计的导航层，成本还不如精简工具 schema 来得快。

单个工具最大的是 `kb_memory_write`（1491 字符），因为它的 description 写了整整 5 条规则（edits 通道、NEEDS_REVIEW、幂等性……）。

**可行性：★★★★★（纯文本精简，零风险）**

---

## 二、一个必须指出的设计矛盾

GPT 的方案要求「让系统负责发现相关知识」。但现状是：

```
知识层可用的确定性信号（_index.yaml 的 scope / depends_on / related_to）
        ↓
    没有任何代码读取
        ↓
真正在用的只有：词袋 TF-IDF top-k
```

**我们把最有价值的结构化知识（模块树、依赖关系、源码归属）写进了文件，然后用一个不理解结构的词袋模型去检索。**

这就像一个图书馆建了完整的分类卡片目录，然后读者只能靠「书名里有没有这个词」来找书。

---

## 三、对 GPT 方案的三处修正建议

### 修正 1：关联扩展必须限深 1 跳，且按「方向」区分

实测 2 跳爆炸。建议：

| 关系 | 是否扩展 | 理由 |
|---|---|---|
| `source_files` 命中 | ✅ 直接命中，不扩展 | 确定性最强 |
| `scope` 命中 | ✅ 直接命中 | 确定性次强 |
| `depends_on` | ✅ 扩展 1 跳 | 依赖方向明确（改 A 要看 A 依赖的） |
| `related_to` | ⚠️ 只作提示，不自动展开 | 对称关系，扇出无界 |
| 2 跳 | ❌ 禁止 | 实测覆盖 85% 模块图 |

### 修正 2：`kb_prepare` 的返回值里必须有「缺口报告」，这是方案的核心价值

GPT 提的「知识覆盖缺口」是对的，但要更具体。建议输出结构：

```json
{
  "budget": 2000,
  "used": 1876,
  "provided": [
    { "path": "knowledge/zh/配置系统/架构设计.md", "tokens": 620, "why": "scope 命中 internal/config/" }
  ],
  "gap": {
    "reason": "budget_exhausted",
    "omitted": [
      { "path": "knowledge/zh/配置系统/编码规范.md", "tokens": 480, "why": "scope 命中，但预算不足" }
    ],
    "not_covered_domains": ["诊断引擎"],
    "hint": "如需完整覆盖，可提高 budget 到 2600，或单独 kb_read_knowledge 读取 omitted"
  }
}
```

**关键：`gap` 字段不是「没搜到」，而是「知道有但没给」。** 这直接落实 GPT 的底线：「不能为了省 token 而静默丢弃」。

### 修正 3：预算应该是「上限」而非「目标」

GPT 说「预算是 2000，就尽量在 2000 内提供」。但实测发现：

- `config.go` 一个文件命中 12 个产物，总 token 远超 2000
- 强行塞进 2000 会截断关键内容

建议改为：**预算约束的是「返回多少个单元」，而不是「截断正文」**。

即：预算不足时，**整篇不返回 + 写进 gap**，而不是返回半篇。半篇比不给更危险——agent 会以为拿到了完整信息。

---

## 四、实施优先级（我的建议，与 GPT 略有不同）

| 优先级 | 事项 | 成本 | 收益 | 依据 |
|---|---|---|---|---|
| **P0** | 补项目级 `AGENTS.md`（知识库使用规则） | 极低 | 高 | 现在根本没有，换客户端就失效 |
| **P0** | 精简 18 个工具 schema | 低 | 中 | 3645 tokens，比导航层还贵 |
| **P0** | 知识层与源码层索引分离 | 中 | 高 | 源码抢走 60~100% 名额 |
| **P1** | 接线 `_index.yaml` 做导航层 | 中 | **最高** | 基础设施已在，白放着 |
| **P1** | `kb_prepare` 统一入口 + gap 报告 | 高 | 高 | 方案核心 |
| **P1** | 源码层切块（函数级） | 高 | 中 | 只对源码层有意义 |
| **P2** | 修 `kb_search` 只读化 | 低 | 中 | 见下节 |
| **P2** | BM25 / embedding | 中 | 待验证 | 分离后收益下降 |
| **P3** | 图谱升级 | 高 | 低 | 与 `_index.yaml` 功能重叠 |

**与 GPT 排序的差异：我把「补 AGENTS.md」和「精简 schema」提到 P0，因为它们是零风险的纯收益。** GPT 把「项目级轻量规则」放 P0 是对的，但没提 schema 精简。

---

## 五、顺带发现的两个确定的 bug（与本次讨论无关，但该修）

### Bug 1：`kb_read_knowledge` 存在路径穿越

```js
// lib/tools/search.mjs:11-15
const safe = relPath.replace(/^\/+/, "");
const filePath = safe.startsWith("knowledge/")
  ? path.join(getKnowledgeDir(targetPath), safe.replace(/^knowledge\//, ""))
  : path.join(getRepowikiRoot(targetPath), safe);
const content = await fs.readFile(filePath, "utf8");
```

实测：

```
relPath = "../../../../etc/passwd"
→ 实际读取 /etc/passwd，成功返回 1943 bytes
```

**只去掉了前导 `/`，没有做 `path.resolve` + 前缀校验。** 任何能调用该工具的 agent 都能读服务器任意文件。

### Bug 2：`kb_search` 是「检索即写库」

`vector.js` 的 `openDb` 里包含 DDL 和 DELETE：

```js
db.exec("CREATE TABLE IF NOT EXISTS chunks(...)");
db.exec("DELETE FROM chunks WHERE id NOT IN (SELECT MIN(id) ...)");
db.exec("CREATE UNIQUE INDEX IF NOT EXISTS idx_chunks_path_uniq ...");
```

实测在无写权限环境下：

```json
{"ok":false,"error":"attempt to write a readonly database"}
```

**检索直接失败，而不是降级。** 一旦 MCP 服务以非 root 用户运行（如 www），所有检索全废。

---

## 六、我需要 GPT 再回答的问题

1. **「导航层 + 确定性映射」是否足以替代向量检索？** 实测 `buildSourceMap` 的确定性映射比 TF-IDF 准得多。那么向量检索还有存在必要吗？还是说它只对「用户用自然语言描述一个模糊需求」这种场景有用？

2. **`kb_prepare` 的预算应该按什么单位？** 我建议按「单元数」（如最多 5 个知识产物），而不是按 token 数截断。理由是半篇比不给更危险。这个判断对吗？

3. **导航层 1521 tokens 是每会话都付的固定成本，值得吗？** 对比：现在一次检索+读取要 12000~14000 tokens。但如果一个会话只问一次简单问题，导航层反而是净损失。

4. **`_index.yaml` 的 `depends_on` 是「模块依赖」还是「源码依赖」？** 实测数据里，`核心框架与HTTP层` 依赖 9 个模块——这看起来更像「它调用所有人」而不是「真正的依赖」。这种扇出是否说明 `depends_on` 的语义被写歪了？

5. **如果 `_index.yaml` 和知识图谱（graph.db）功能重叠，应该保留哪个？** 图谱有 200 节点 82 边，`_index.yaml` 有 13 模块 12 组关联。前者细到函数，后者粗到模块。是否应该合并？

---

## 七、结论

**GPT 的三级供给架构方向是对的，而且这个项目的代码里已经埋好了大部分基础设施**——`_index.yaml` 有完整的模块树和依赖关系，`buildSourceMap` 有确定性映射，`kb_memory_read` 有分层读取。

**问题不是缺基础设施，是基础设施没接线。**

所以整改的重点不是「重写检索」，而是：

1. 把 `_index.yaml` 接进读取路径（导航层）
2. 把知识层和源码层的索引分开
3. 加一个 `kb_prepare` 把上述能力封装成单一入口
4. 补项目级 `AGENTS.md` 保证它会被调用

**这四件事都不需要重写现有代码，是「接线」而不是「重构」。**

---

*本文所有数字均为本机实测。临时脚本已删除。未修改任何代码。*
