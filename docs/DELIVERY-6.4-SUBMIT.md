# 6.4 提交与运行报告

> 对应交付要求 §6.4
> 基线 `1d009f0` → 交付 `f836d91`　仓库根 `/root/wiki-knowledge-graph`　分支 `main`

---

## 1. 提交清单

| # | 提交 | 内容 | 类型 |
|---|---|---|---|
| 1 | `d4af8ba` | 变更检测 4 个静默丢失缺陷（P0-1/2/3 + G-A/G-B） | fix |
| 2 | `9006616` | L3-c/L4 词法通道 100% 静默失效 | fix |
| 3 | `c56269f` | `_module.yaml` 从检索语料排除 | fix |
| 4 | `f21d2f1` | 三份审计报告 + 记忆污染修复脚本 | docs |
| 5 | `f5b415a` | 旧版知识资产迁移工具 | feat |
| 6 | `ffa3caa` | 同主题去重导致 68.2% 单元不可见 | fix |
| 7 | `0dccaee` | 精确标识符检索 | feat |
| 8 | `1d94171` | BM25 + RRF 混合检索（实验通道） | feat |
| 9 | `6e04771` | 增量索引 + 影响分析 + 移动检测 + 一致性校验 | feat |
| 10 | `f836d91` | 移动检测的 hash 补齐时机 | fix |
| 11 | `5b8f565` | 越界引用不得回显 + 测试拆分 + 四份交付报告 | fix |
| 12 | `aea6961` | 不相关任务不得供给无关知识 | fix |

**统计**：36 个文件变更，约 5600 行新增，其中 24 个新增文件。

**10 类真实任务验收（yiqi-panel，最终状态）**：

| # | 任务 | 供给 | 利用率 | HIGH | 源码抢占 | gap.reason |
|---|---|---|---|---|---|---|
| 1 | 精确文件 config.go | 4 篇 | 94% | 2 | 0 | budget_exhausted |
| 2 | 指定模块 | 4 篇 | 94% | 2 | 0 | budget_exhausted |
| 3 | 跨模块鉴权 | 2 篇 | 66% | 1 | 0 | budget_exhausted |
| 4 | 模糊自然语言 | 4 篇 | 99% | 2 | 0 | budget_exhausted |
| 5 | 文件上传+安全 | 4 篇 | 99% | 2 | 0 | budget_exhausted |
| 6 | 未映射源码 | 4 篇 | 97% | 2 | 0 | mapping_missing |
| 7 | 预算不足 600 | 1 篇 | 76% | 1 | 0 | budget_exhausted |
| 8 | 无法定位 | **0 篇** | 0% | 0 | 0 | **not_found** |
| 9 | language:en | 0 篇 | 0% | 0 | 0 | language_unavailable |
| 10 | 横切主题 安全 | 2 篇 | 79% | 1 | 0 | 无缺口 |

**源码抢占合计 0**（知识产物供给链路上，源码不得占名额）。
案例 8 从「5 篇无关知识 + 谎报 budget_exhausted」修正为「0 篇 + not_found」，
这是最后一次修复（`aea6961`），也是「不看测试数量、看真实供给结果」才发现的。

---

## 2. 测试

```
npm test  →  217 passed / 0 failed
```

基线 159 项 → 交付 217 项，**净增 58 项**，未删除任何原有测试。

新增测试文件 9 个：

| 文件 | 项数 | 覆盖 |
|---|---|---|
| `test/check-changes-consistency.test.mjs` | 4 | 变更检测一致性 |
| `test/check-changes-added.test.mjs` | 4 | G-A/G-B 回归 |
| `test/prepare-vector-path.test.mjs` | 2 | 路径前缀映射 |
| `test/prepare-dedupe.test.mjs` | 3 | 同主题去重 |
| `test/vector-exact.test.mjs` | 7 | 精确标识符检索 |
| `test/vector-bm25.test.mjs` | 10 | BM25 / RRF |
| `test/changes-analyze.test.mjs` | 12 | 影响分析 / 移动检测 |
| `test/index-incremental.test.mjs` | 9 | 增量索引 / verify |
| `test/changes-moves.test.mjs` | 6 | 移动检测 |
| `test/changes-traversal.test.mjs` | 3 | 越界引用防护 |
| `test/prepare-relevance.test.mjs` | 3 | 相关性判定 |

**并发与串行模式均验证**（`--test-concurrency=1` 与默认并发），两次全绿。

**测试设计上的一条关键经验**：不只断言标志位，直接查底层数据。
例如「新增后索引里确实有这个文件」这条，直接查 `chunks` 表，
避免出现「`indexSynced` 标志对了但索引没写」的假修复。

---

## 3. 结构合规

```
check-structure.sh  →  无超标文件 / 无超标函数 / 全部达标
check-duplicates.sh →  未发现重复函数
```

- 文件：200 行目标 / **240 行死线**，全部 ≤240（最大 `lib/tools/changes.mjs` 193 行）
- 函数：50 行目标 / 240 行死线，全部达标
- 无豁免声明（不需要）

**为守住死线做的拆分**：
| 原文件 | 拆分后 | 原因 |
|---|---|---|
| `vector.js`（184） | `vector.js` 136 + `lib/vector-rank.mjs` 138 | 加 BM25 会超 |
| `lib/tools/project.mjs`（173） | `project.mjs` 88 + `lib/tools/changes.mjs` 193 | 加分析功能会超 |

---

## 4. 工具接口

**工具总数保持 19，未新增任何 MCP 工具。**

任务书要求「不要为了凑工具数量而重复造接口」。本轮全部能力都以**扩展参数**形式提供：

| 工具 | 新增参数 |
|---|---|
| `kb_index` | `files`（增量）、`verify`（一致性校验） |
| `kb_check_changes` | `analyze`（知识影响分析）、`detectMoves`（移动检测） |
| `kb_search` | `algorithm`（tfidf/bm25/hybrid） |

**向后兼容**：所有新参数均有默认值，默认行为与改动前逐位一致。
测试用 `deepEqual` 钉死「不传 algorithm 与传 tfidf 结果逐位相同」这类断言。

---

## 5. 运行状态

### 5.1 服务未重启

当前运行进程 PID **474**，启动于 11 月 22 日，运行的是**旧代码**：
- 工具数 18（缺 `kb_prepare`）
- 不含本轮任何改动

**新代码验证方式**：在隔离端口 9126 启动独立实例验证
（`WIKI_MCP_PORT=9126`，注意 HTTP 模式用 `WIKI_MCP_PORT` 而非 `PORT`）。
实测该实例工具数 19，真实调用 `kb_prepare` 返回 3 篇 / 1790t / 89.5%。

**按规则不自动重启服务**，需你手动重启后生效。

### 5.2 沙箱限制导致未完成的操作

| 操作 | 受阻原因 | 已完成部分 |
|---|---|---|
| yz 记忆污染修复 | `/www/wwwroot` 属主 `www:www`，沙箱只允许写工作区 | 工具写好并 dry-run 验证（34 节/198 条/零失败） |
| yiqi-panel 索引重建 | 同上 | 代码改动完成，重建需有权限环境 |
| 旧版资产实际迁移 | 同上 | 迁移工具写好并跨仓库实测（hash 复核 11/11） |

已确认**目标文件零改动**，无残留备份文件。

### 5.3 文件属主

本轮 20 个新建文件已全部 `chown www:www`。
修改的 12 个既有文件保持原有 `root:root`（仓库 27/35 历史文件都是 root，服务以 root 运行，不改动以免引入新的不一致）。

---

## 6. 与上一阶段的衔接

**P1 三级上下文供给架构未被推翻**，本轮在其之上做修复与增强：

| P1 组件 | 本轮动作 |
|---|---|
| `lib/prepare/*`（12 文件） | 修 dedupe P0、修 L3-c/L4 路径映射，其余不动 |
| `kb_prepare` | 召回 84.6% → 92.3% |
| `tier` 分层 / 预算算法 | 完全未改 |
| `gap` 五态语义 | 完全未改 |

---

## 7. 剩余工作（明确声明）

| 优先级 | 事项 | 状态 |
|---|---|---|
| — | yz 记忆污染修复执行 | 工具就绪，需有写权限环境 |
| — | yiqi-panel 索引重建后复测召回 | 同上 |
| P2 | 源码函数级切块 + 片段行号 | 未做，唯一能突破「一文件一 chunk」的手段 |
| P2 | 映射覆盖率指标 | 未做 |
| P2 | 并发写锁 | 未做，单进程实际撞不上，归入可选 |
| P3 | 图谱 `calls` 边（830 个孤立函数节点） | 未做 |
| — | embedding | **明确不做**，前置阻塞（62.3% chunk 超 512 token）未解 |
| — | 服务重启 | 需你确认 |

---

## 8. 验收命令

```bash
cd /root/wiki-knowledge-graph

# 全量测试
npm test

# 结构合规
bash ~/.dsh/skills/file-organization/scripts/check-structure.sh .
bash ~/.dsh/skills/file-organization/scripts/check-duplicates.sh .

# 提交链
git log --oneline 1d009f0..HEAD

# 工作区应干净
git status --porcelain
```
