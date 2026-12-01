# 重启后服务真实验证报告

> 验证时间：2026-12-01 16:00 前后
> 服务：`wiki-web.service`，PID **3374565**（原 474，运行了 1 周 2 天）
> 端口：9112　工具数：**19**（含 `kb_prepare`）
> 验证方式：**真实 MCP over HTTP 协议调用**（initialize → tools/call），非直接 import

---

## 1. 重启结果

| 项 | 重启前 | 重启后 |
|---|---|---|
| PID | 474 | **3374565** |
| 启动时间 | 11-22 04:05 | **12-01 15:51** |
| 工具数 | 18（无 `kb_prepare`） | **19** |
| 内存 | 216.9M（峰值 416.7M） | **50.9M**（运行 37 秒时） |
| 端口 | 9112 | 9112（正常监听） |

日志无异常，只有 embedding 探测的 4 行（走 stderr，不污染协议）。

---

## 2. 10 类真实任务（`kb_prepare`，yiqi-panel）

| # | 任务 | 供给 | tokens | 利用率 | HIGH | 源码抢占 | gap.reason |
|---|---|---|---|---|---|---|---|
| 1 | 精确文件 `config.go` | 4 篇 | 1882 | 94% | 2 | 0 | budget_exhausted |
| 2 | 指定模块 | 4 篇 | 1882 | 94% | 2 | 0 | budget_exhausted |
| 3 | 跨模块鉴权 | 2 篇 | 1314 | 66% | 1 | 0 | budget_exhausted |
| 4 | 模糊自然语言 | 4 篇 | 1979 | 99% | 2 | 0 | budget_exhausted |
| 5 | 文件上传+安全 | 4 篇 | 1979 | 99% | 2 | 0 | budget_exhausted |
| 6 | 未映射源码 | 4 篇 | 1937 | 97% | 2 | 0 | **mapping_missing** |
| 7 | 预算 600 | **1 篇** | **454** | 76% | 1 | 0 | budget_exhausted |
| 8 | 无法定位 | **0 篇** | 0 | 0% | 0 | 0 | **not_found** |
| 9 | `language:en` | 0 篇 | 0 | 0% | 0 | 0 | **language_unavailable** |
| 10 | 横切主题 安全 | 2 篇 | 1576 | 79% | 1 | 0 | 无缺口 |

**源码抢占合计 0**（知识供给链路上源码不得占名额）。

### 两处需要说明的观察

**① 案例 7 我第一次传错了参数。**
传 `budget: {maxTokens: 600}` → 返回 4 篇 / 1882 tokens（预算没生效）。
查 schema 发现 `kb_prepare` 的参数是**顶层** `maxTokens`，不是嵌套 `budget` 对象。
改传 `maxTokens: 600` → 正确返回 1 篇 / 454 tokens。

这是**我的脚本错误，不是产品缺陷**。但它暴露一个可用性问题：
`kb_prepare` 用顶层 `maxTokens/maxItems/maxItemTokens`，
而内部 `prepare()` 用 `budget: {}` 对象，两者形状不一致。
工具调用方若照内部 API 的形状传参，会被**静默忽略**（不报错、不警告，直接用默认值）。
建议：schema 描述里显式写「注意：预算参数在顶层，不是嵌套对象」。

**② 案例 8 已验证修复生效。**
修复前是 5 篇无关知识 + `budget_exhausted`，现在 0 篇 + `not_found`。

---

## 3. 索引重建与检索质量（真实数据）

### 重建前的问题

`/root/yiqi-panel` 的索引是 **12:11** 的旧索引，代码修复（c56269f，15:01）**没有生效**——
索引里仍有 13 个 `_module.yaml` / `_index.yaml`。

通过 MCP 调用 `kb_index {scope:"vector"}` 重建：
```
{"ok": true, "added": 0, "updated": 194, "removed": 13}
```
**removed 13 = 正好是 13 个模块配置文件。**

### 重建后的召回（`kb_search`，scope=wiki，top-5）

| 查询 | 命中 | top-1 |
|---|---|---|
| 配置加载 | 1/4 | 配置系统/概述.md |
| 登录 鉴权 | 2/3 | 核心功能模块/第三方登录.md |
| 文件上传 安全 | 2/3 | 文件管理/概述.md |
| 定时任务 调度 | 2/3 | 定时任务/概述.md |
| **合计** | **7/13 = 53.8%** | |

### 关键发现：召回率没有提升，但噪声消除了

- **`_module.yaml` 在 top-5 出现次数：13 → 0**（完全消除）
- **召回率：53.8% → 53.8%（无变化）**

这印证了审计的判断：**剔除元数据只是清掉噪声，不提升召回**。
top-1 确实变准了（「配置加载」的 top-1 从 `_module.yaml` 变成 `配置系统/概述.md`），
但「安全设计」「错误处理与日志」这类横切主题仍然搜不到。

**真正的召回改善来自 `kb_prepare` 的确定性通道：92.3%**（对比 `kb_search` 的 53.8%）。
这两个数字的差距（38.5 个百分点）就是「检索」与「按任务准备上下文」的本质差别。

---

## 4. 其他验证项

### 4.1 精确标识符检索 ✓

```
kb_search {query: "internal/filemgr/path.go", scope: "source"}
→ top-1: internal/filemgr/path.go    （修复前 36/97）
```

### 4.2 三种算法都能跑 ✓

```
tfidf    total=54  top1=配置系统/_module.yaml → 重建后已无此文件
bm25     total=54
hybrid   total=54
```
（上面这组数字取自重建前，重建后 `_module.yaml` 已不在索引里。）

### 4.3 scope 等价 ✓

```
wiki:       total=51
knowledge:  total=51
逐条相同:    ✓（path/kind/score 全等）
```

### 4.4 stdio 协议通道 ✓

单独验证（`WIKI_MCP_PORT` 置空走 stdio）：
```
stdout 行数: 2   非法 JSON: 0
stderr 行数: 5   （embedding 探测日志）
```
11 处 `console.log` 改 `console.error` 后，协议通道干净。

---

## 5. 未验证 / 验证不了的

| 项 | 原因 |
|---|---|
| `kb_check_changes analyze` | 会推进 `file-snapshot.json`，对真实仓库有副作用。已在单元测试里覆盖（12 项），未在 yiqi-panel 上实跑 |
| `kb_index files` 增量 | 已在单元测试覆盖（9 项）。在真实仓库跑会改索引，未做 |
| 服务长时间稳定性 | 只跑了约 10 分钟，未做长跑测试 |
| yz 记忆污染修复 | `/www/wwwroot` 属主 `www:www`，沙箱不允许写 |

---

## 6. 结论

**服务重启成功，新功能全部生效。** 19 个工具在线，`kb_prepare` 真实可用，
10 类任务全部返回符合预期的结果，源码抢占 0。

**发现 1 个新的可用性问题**（非功能缺陷）：
`kb_prepare` 的预算参数在顶层，而内部 `prepare()` 用嵌套 `budget` 对象，
形状不一致会导致调用方传错时被静默忽略。建议在 schema 描述里注明。

**确认 1 个预期内的事实**：索引重建后 `_module.yaml` 完全消除，
但 `kb_search` 的召回率仍是 53.8%——剔除噪声不等于提升召回。
