# P1 交付报告 —— 三级上下文供给架构落地

> 提交范围：`7a10d72` ~ `86576b7`
> 设计基线：`docs/P1-DESIGN.md`（`bdf61ff`）
> 验收标准：**Repo Wiki 可以少给无关知识，但不能静默丢弃当前任务真正需要的知识。**

---

## 一、完成情况总览

| 阶段 | 内容 | 状态 | 提交 |
|---|---|---|---|
| 公共接口 | `parseCardFrontMatter` / `isShellProduct` | ✅ | `d593dde` |
| 第一批 | token 估算 + 模块索引 + 单元化 | ✅ | `7a10d72` |
| 第二批 | 分层预算 + gap 判定 | ✅ | `b9a7cfd` |
| 第三批 | 五级检索 + 编排 + MCP 接入 | ✅ | `28771d8` |
| 规则同步 | AGENTS.md 更新 | ✅ | `86576b7` |

**测试：156 项全绿**（P0 基线 73 → 现 156，新增 83 项）。

---

## 二、十步计划逐项状态

| 步 | 内容 | 状态 | 说明 |
|---|---|---|---|
| 1 | token 估算纯函数 | ✅ | `token-estimate.mjs` 22 行，7/7 精确命中 |
| 2 | `_index.yaml` 读取 + scope 归一化 | ✅ | `module-index.mjs` 150 行，含隐式模块 |
| 3 | 单元化（卡片/页面/记忆 → Unit） | ✅ | `units.mjs` 178 行 |
| 4 | L1 文件映射 | ✅ | `candidates.mjs`，`mapping_missing` 判据 |
| 5 | L2 模块导航 | ✅ | 含 `depends_on` 1 跳 + 扇出 3 |
| 6 | L3/L4 关键词与模糊 | ✅ | `candidates-levels.mjs`，强制 `kind:"wiki"` |
| 7 | L5 领域地图兜底 | ✅ | `candidate-domains.mjs` |
| 8 | 分层预算 + 熔断 | ✅ | `budget.mjs` + `budget-notes.mjs` |
| 9 | gap 五态 + 补卡建议 | ✅ | `gap.mjs` + `gap-hint.mjs` |
| 10 | 编排 + MCP 接入 + 验收 | ✅ | `index.mjs` + `lib/tools/prepare.mjs` |

---

## 三、新增/修改文件清单

### 新增（12 个业务文件 + 4 个测试）

| 文件 | 行数 | 职责 |
|---|---|---|
| `lib/prepare/token-estimate.mjs` | 22 | token 估算纯函数 |
| `lib/prepare/module-index.mjs` | 150 | 模块表 + scope 归一化 |
| `lib/prepare/units.mjs` | 178 | 产物单元化 |
| `lib/prepare/candidates.mjs` | 199 | L1/L2 候选发现 |
| `lib/prepare/candidates-levels.mjs` | 60 | L3/L4 |
| `lib/prepare/candidate-domains.mjs` | 25 | L5 领域地图 |
| `lib/prepare/scope-policy.mjs` | 24 | 两个启发式常量 |
| `lib/prepare/budget.mjs` | 190 | 分层预算 + 熔断 |
| `lib/prepare/budget-notes.mjs` | 85 | 预算说明文案 |
| `lib/prepare/gap.mjs` | 180 | gap 判定 + 补卡建议 |
| `lib/prepare/gap-hint.mjs` | 86 | gap 文案 |
| `lib/prepare/index.mjs` | 152 | 编排 |
| `lib/tools/prepare.mjs` | 31 | MCP 处理器 |
| `test/prepare-token.test.mjs` | 35 | 6 项 |
| `test/prepare-module-index.test.mjs` | 115 | 12 项 |
| `test/prepare-units.test.mjs` | 158 | 9 项 |
| `test/prepare-budget.test.mjs` | 232 | 21 项 |
| `test/prepare-gap.test.mjs` | 210 | 20 项 |
| `test/prepare-integration.test.mjs` | 11 项 | 端到端 |
| `test/prepare-language.test.mjs` | 4 项 | 语言缺失 |

### 修改

| 文件 | 改了什么 |
|---|---|
| `lib/products.mjs` | 新增 `parseCardFrontMatter` / `isShellProduct`（128 行） |
| `lib/tools/admin.mjs` | `kb_cleanup` 复用 `isShellProduct`，消除双份空壳判据 |
| `lib/tools/search.mjs` | 加 `kb_prepare` 分派（60 行） |
| `lib/tools/schema-search.mjs` | 加 `kb_prepare` 声明（109 行） |
| `AGENTS.md` | 检索规则与 gap 语义同步（80 行） |

**所有文件 ≤ 240 行死线**（最长 `test/prepare-budget.test.mjs` 232 行）。

---

## 四、新增 MCP 工具

### `kb_prepare`

| 参数 | 类型 | 必填 | 默认 | 说明 |
|---|---|---|---|---|
| `targetPath` | string | ✅ | — | 仓库根路径 |
| `task` | string | ⚠️ | `""` | 任务描述；与 `files` 至少给一个 |
| `files` | string[] | ⚠️ | `[]` | 涉及文件路径，确定性最强 |
| `maxTokens` | number | | 2000 | 知识供给预算 |
| `maxItems` | number | | 5 | 最多提供几篇 |
| `maxItemTokens` | number | | 1200 | 单篇上限，超了整篇不给 |
| `language` | string | | `zh` | `zh`/`en` |

---

## 五、`kb_prepare` 完整返回结构

```json
{
  "ok": true,
  "budget": {
    "maxTokens": 2000, "maxItems": 5, "maxItemTokens": 1200,
    "usedTokens": 1790, "providedItems": 3, "utilization": 0.895
  },
  "status": "ok",
  "provided": [
    { "path": "knowledge/zh/横切主题/安全设计.md", "kind": "card", "name": "安全设计",
      "tier": "HIGH", "tokens": 592, "level": "L1",
      "why": "source_files 命中 internal/config/config.go", "confidence": "high" }
  ],
  "gap": {
    "complete": false,
    "reason": "budget_exhausted",
    "items": [
      { "path": "knowledge/zh/配置系统/概述.md", "tokens": 489,
        "reason": "budget_exhausted", "tier": "NORMAL" }
    ],
    "notCoveredDomains": ["RCON协议", "..."],
    "missingSources": [
      { "path": "internal/nonexistent/foo.go", "dir": "internal/nonexistent",
        "reason": "该源码未被任何知识产物引用", "suggestedModule": "", "relatedCards": [] }
    ],
    "hint": "本次受 maxTokens(2000) 限制，仅提供 1790t，omitted 中还有 11 篇……"
  },
  "notes": ["..."],
  "trace": { "levels": [{"level":"L1","added":12},{"level":"L2","added":3}],
             "candidates": 15, "keywords": ["config.go"] },
  "candidateDomains": []
}
```

---

## 六、分层预算与熔断算法

**不变量**：绝不截断正文 / `maxTokens` 与 `maxItems` 都是硬约束不可折算 / 确定性输出。

**算法**：按 `REQUIRED > HIGH > NORMAL > LOW` 逐层填充。某层出现被跳过的单元 → 置 `stopReason`，后续层整层跳过并全部进 `omitted`。

**层内全序**：`(score 降序, tokens 升序, path 升序)`。不用 `localeCompare`（依赖 locale，跨机器结果不同）。

**跳过原因判定顺序**：`max_items` → `item_too_large` → `max_tokens`。
`item_too_large` 必须先判：两者补救路径不同，前者只能单读（加预算没用），后者加预算就好。

**为什么不能用全局贪心**：tier 是字典序，不是可折算权重。全局贪心把「优先级」与「体积」混进同一目标函数，实测结果是 LOW 小文件挤掉 NORMAL 核心文档。测试 T-B1/T-B1b 是反向验证——贪心实现会得到 1973t，断言 1790t 必挂。

---

## 七、gap 实际返回示例

### mapping_missing（覆盖率仅 45.7%，最高频）

```json
{
  "reason": "mapping_missing",
  "missingSources": [{
    "path": "internal/nonexistent/foo.go",
    "dir": "internal/nonexistent",
    "reason": "该源码未被任何知识产物引用",
    "suggestedModule": "",
    "relatedCards": []
  }],
  "hint": "以下源码文件未被任何知识产物引用（当前知识库源码覆盖率 45.7%）：internal/nonexistent/foo.go。这**不代表**项目没有相关知识，只代表系统没建立映射。请直接读源码取证。"
}
```

### not_found（带领域地图，不是空数组）

```json
{
  "reason": "not_found",
  "hint": "**未找到**与任务相关的知识产物……",
  "candidateDomains": [
    { "module": "横切主题", "title": "横切主题", "cards": 6, "tokens": 2688 },
    { "module": "核心框架与HTTP层", "title": "核心框架与 HTTP 层", "cards": 4, "tokens": 1421 }
  ]
}
```

### language_unavailable

```json
{ "reason": "language_unavailable",
  "hint": "指定语言 "en" 的知识库为空，但 "zh" 下有 65 个知识单元。请用 language:"zh" 重试，或先为该语言生成知识库。" }
```

---

## 八、10 类真实任务验收记录

真实项目：`/root/yiqi-panel`（54 卡 + 11 页 + 1 记忆，13 模块）

| # | 任务类型 | 输入 | 供给 | Token | HIGH | gap | 源码抢占 |
|---|---|---|---|---|---|---|---|
| 1 | 指定源码文件 | `files: config.go` | 3 篇 | 1790 / 89.5% | 3 | 11 budget_exhausted | 无 |
| 2 | 指定模块 | `task: 配置系统` | 4 篇 | 1882 / 94.1% | 2 | 2 | 无 |
| 3 | 跨模块 | `files: handlers_auth.go` + 鉴权 | 3 篇 | 1790 / 89.5% | 3 | 8 | 无 |
| 4 | 模糊自然语言 | `task: 启动时自动检查环境` | 4 篇 | 1213 / 60.7% | 0 | 0 | 无 |
| 5 | 安全规则 | `task: 文件上传注意安全` | 4 篇 | 1979 / 99.0% | 2 | 5 | 无 |
| 6 | 未映射源码 | `files: nonexistent/foo.go` | 4 篇 | 1937 / 96.9% | 2 | mapping_missing + 补卡建议 | 无 |
| 7 | 预算不足 | `maxTokens: 600` | 1 篇 | 592 / 98.7% | 1 | 10 | 无 |
| 8 | 索引只读 | 正常降级 | 3 篇 | 1790 / 89.5% | 3 | 11 | 无 |
| 9 | 无法定位 | `task: 清理失效知识` | 0 篇 | 0 | 0 | not_found + 13 领域地图 | 无 |
| 10 | 语言缺失 | `language: en` | 0 篇 | 0 | 0 | language_unavailable + 提示回退 zh | 无 |

**关键观察**：
- **用例 1 与设计文档 §5.6 精确一致**（3 篇 / 1790t / 89.5%）
- **源码抢占全部为 0**：L3/L4 强制 `kind:"wiki"`
- 用例 4 模糊任务 HIGH=0 是正确行为：该任务确实与安全/错误处理无关

---

## 九、与旧版 kb_search 对照

| 任务 | 旧版 top-5 | 新版供给 |
|---|---|---|
| 改配置（config.go） | `PROJECT.md`(0.572)、**`_module.yaml`**(0.424)、概述(0.251)、架构(0.234)、技术栈(0.225) | 安全设计 592t、第三方登录 744t、错误处理 454t |
| 文件上传+安全 | `SECURITY_DESIGN.md`(0.088)、编码规范(0.087)、文件管理概述(0.081)、开发指南(0.075)、项目概述(0.066) | 错误处理 454t、安全设计 592t、文件管理架构 381t、文件管理概述 552t |
| 改鉴权 | `PROJECT.md`(0.494)、**`_module.yaml`**(0.322)、核心框架概述(0.283)、HTTP API(0.251)、第三方登录(0.214) | 第三方登录 744t、错误处理 454t、安全设计 592t |

**旧版三个问题**：
1. **把 `_module.yaml` 当知识返回**——那是模块元数据，不是知识内容
2. **分数极低仍返回**：0.066~0.088 的结果基本是噪声
3. **没有任何缺口报告**：agent 不知道还缺什么

---

## 十、必须回答的 9 个问题

| 问题 | 回答 | 证据 |
|---|---|---|
| 真正实现知识层与源码层分离？ | **是** | L3/L4 强制 `kind:"wiki"`；10 类验收源码抢占全部为 0 |
| 真正接入 `_index.yaml`、scope、source_files？ | **是** | `module-index.mjs` 是它们的第一个读取者；`source_files` 走 L1 |
| 处理了横切主题？ | **是** | 隐式模块合并，实测 13 模块含「横切主题」，6 张卡全纳入 |
| 解决了 scope 尾部 `/` 匹配问题？ | **是** | `normalizeScopePattern` 尾斜杠补 `**`，单测钉死 |
| 实现完整知识单元供给？ | **是** | 超 `maxItemTokens` 整篇剔除，绝不截断；测试断言 tokens 不被改写 |
| 保证预算不足时不静默丢弃？ | **是** | 每篇被跳过的都进 `gap.items` 带 reason；`complete` 如实为 false |
| 能区分未找到和找到但未提供？ | **是** | `mapping_missing`/`not_found` 与 `budget_exhausted` 严格分离，T-G1 钉死 |
| 能发现未映射源码并提出补卡建议？ | **是** | `gap.missingSources` 含 path/dir/reason/suggestedModule/relatedCards，只建议不写卡 |
| 经过真实任务验证？ | **是** | 10 类任务全跑，用例 1 与设计文档精确一致 |

---

## 十一、已知问题与未解决边界

1. **覆盖率 45.7%**：`mapping_missing` 会是最高频状态。补卡建议只提示，需人工补。
2. **两个启发式参数无实测依据**：`GLOBAL_SCOPE_PENALTY=0.6`、`MAX_DEPENDS_FANOUT=3` 是原则推导，非最优。已集中在 `scope-policy.mjs`，便于调整。
3. **L4 没有真语义能力**：embedding 探测本机全不可用，L4 实质是 TF-IDF 放宽。
4. **`stale_or_unverified` 判定保守**：只靠 `isShellProduct`（引用全不存在）。当前数据 0 个空壳，该状态实际未触发。
5. **全局记忆未纳入**：`~/wiki-memory/GLOBAL.md` 跨项目共享，混入会污染预算，留待后续。
6. **服务未重启**：生产进程（PID 474，11-22 启动）仍跑旧代码。**需你决定何时重启**。

---

## 十二、提交记录

```
86576b7 docs(agents): kb_prepare 已实现，更新检索规则与 gap 语义
28771d8 feat(prepare): P1 第三批——五级检索 + 编排层 + kb_prepare 工具接入
b9a7cfd feat(prepare): P1 第二批——分层预算 + gap 判定
7a10d72 feat(prepare): P1 第一批——token 估算 + 模块索引 + 单元化
d593dde refactor(products): 抽出 kb_prepare 需要的公共接口
```

---

## 十三、服务状态与回滚

**当前状态**：生产服务 PID 474 仍跑旧代码（18 工具，无 `kb_prepare`）。

**新代码已验证**：隔离端口 9126 启动成功，19 个工具，实际调用返回 3 篇 / 1790t / 89.5%。

**重启方式**（需你确认后执行）：
```bash
# 1. 记录当前 PID 以便回滚
ps -eo pid,cmd | grep 'wiki-knowledge-graph/server.mjs'

# 2. 停旧进程
kill 474

# 3. 用原启动方式重启（注意是 WIKI_MCP_PORT 不是 PORT）
cd /root/wiki-knowledge-graph && WIKI_MCP_PORT=9112 node server.mjs &

# 4. 验证
curl -s -X POST http://127.0.0.1:9112/mcp -H 'Content-Type: application/json' \
  -d '{"jsonrpc":"2.0","id":1,"method":"tools/list"}' | grep -c kb_prepare
```

**回滚**：`git revert 28771d8 86576b7` 或 `git checkout b9a7cfd -- lib/ AGENTS.md`，重启服务即可。
`kb_prepare` 是**纯新增**，`kb_search` 等既有工具行为未变，回滚风险低。
