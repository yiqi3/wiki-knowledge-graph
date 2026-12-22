# 检索质量测试集独立验收记录（task-5）

## 修复后复核

Windows 上重新运行原 6 文件、10 题独立夹具，Recall@5 与 MRR 均为 1.000，Precision@5 为 0.200，Precision@k 为 0.900，无关结果 2/12。原来的四个缺陷已改成正向回归断言，覆盖单文档和双文档精确符号、自然语言问句及大小写敏感的静态调用证据。另测了不存在的符号、限定调用名、一跳调用链和配置字段英文别名。

[35 题复测与限制](../quality/检索质量评估.md) 保留原题和原分母。独立复算脚本仍检查逐题记录与聚合值的一致性。以下为首次验收历史，保留原结论。

## 首次验收

> 验收者：quality-verify（初稿）→ quality-verify-2（续做独立复核）。范围：独立复核功能B（检索质量测试集与评估）的标注、指标口径与结论，不改 `test/retrieval` 与生产代码。
> 状态：独立复算完成（2026-12-20）；结论：指标未达标，口径无错误、无谎报。

## 1. 独立复核方法

- 复算脚本与夹具在 `test/acceptance/quality/`，不引用实现者 `test/retrieval` 的代码或标注；仅用生产公开接口（`scanner` + `incremental.Sync` 建库，`context.New(...).Build` 查询）。
- 运行命令（离线）：

```bash
export GOMODCACHE=/tmp/rw-probe/gomod GOCACHE=/tmp/rw-probe/gocache GOTOOLCHAIN=local GOPROXY=off
go test ./test/acceptance/quality -v
```

## 2. 独立基线与已复现的检索缺陷

验收者在自建 6 文件小库、10 道题（5 自然语言 + 5 关键词）上复算，结果：

| 指标 | 独立复算值 |
|---|---:|
| Recall@5（宏平均） | 0.500 |
| Precision@5（分母固定 5） | 0.100 |
| Precision@k（分母实际返回数） | 0.450 |
| MRR | 0.500 |
| 无关结果比例（micro） | 1/6 = 0.167 |

- 5 道自然语言题全部 `blocked/not_found`，5 道关键词题全部命中。
- 这说明文档目标（Recall@5 ≥ 0.90、Precision@5 ≥ 0.85、MRR ≥ 0.85、无关比例 ≤ 10%）在当前实现下**不能宣布通过**；自然语言召回的根因见下。

### 已复现缺陷（`defects_test.go` 与 `relations_isolation_test.go` 中的刻画测试）

1. **小库 IDF 归零**：词项出现在一半及以上文档时，SQLite BM25 的 IDF 为 0，命中原始分为 0，被 `Rank` 的 `positiveScore` 过滤为无命中。2 篇文档库中查询只出现在 1 篇里的精确函数名返回 `blocked/not_found`。
2. **单文档库必然无命中**：只有 1 篇文档时，BM25 原始分约 1.96e-6，远低于最小分，查询唯一函数名也返回 `blocked/not_found`。
3. **自然语言查询二元组参与 AND**：`NormalizeQuery` 生成跨词二元组（如「配置在哪里定义」→ 配置、置在、在哪、哪里、里定、定义），存储层要求全部词元 AND 命中，导致自然语言问题整体无结果；关键词式查询才能稳定命中。
4. **上下文关系段匹配不到 camelCase 符号**：`extractKeywords` 把查询词小写化（`verifypassword`），而 `GraphNeighbors` 按节点名精确匹配（`verifyPassword`），图谱中明明有静态调用边，关系段仍为空。

以上用于说明独立复核并非只复读实现者结论；性能是否影响其最终指标以完成后逐题复算为准。

## 3. 指标口径审计清单（待逐项对照实现者报告）

- [ ] Recall@5 分母是 `|expected_paths|`，宏平均按题等权，跨档汇总不按返回条数加权。
- [ ] Precision@5 固定分母 5（即使返回不足 5 条）；若改用实际返回数必须写明并重算。
- [ ] MRR 只看 top5 中首个相关结果的名次，无则 0。
- [ ] 无关结果比例分母是实际返回条数（micro）；0 返回的题不能静默排除分母。
- [ ] 跨项目错误命中定义：同 dataDir 多项目时，某项目返回路径属于其他项目路径集合；需实际构造同名路径/同名符号验证，不是只查 project_id 字段。
- [ ] 结构关系准确率：标注数、匹配证据字段（rel_type/evidence_type/confidence/src/dst/source_path）齐全；动态调用不得计入 confirmed。
- [ ] 增量索引正确率：初始、无变化、改、增、删五类检查齐全；已知限制单列而非隐藏；分母与通过项可复算。（后续更正：未变文件的旧调用边已由调用点缓存重连，`incremental.known_limitations` 不再复现。）
- [ ] 报告中的聚合值能从 per_question 明细逐题相加复算得到。

## 4. 待实现者完成后的复核动作

1. 抽取测试集问题（小/中/大至少各若干题）手工核对标注路径是否真实存在、确实是答案。
2. 用 `go run ./test/retrieval/cmd/eval` 重跑并比对 `out/report.json`。
3. 用独立脚本按上表口径复算聚合值，指出空转（如只测函数不测真实索引）、口径错误或谎报。
4. 将结论、证据与问题清单补入本文件。

## 5. 当前进度（2026-12-20 11:31，实现进行中）

实现者 `quality-impl-3` 已生成三档问题集与 fixture，但**尚未**产出评估脚本（`test/retrieval/cmd/eval`、`test/retrieval/quality` 为空）、`report.json` 与 `docs/quality/检索质量评估.md`。本阶段只完成可复核部分：

### 5.1 已有产物核对

| 项目 | 题目数 | 自然语言/关键词 | 关系数 | 关系上下文题 | fixture 位置 |
|---|---:|---|---:|---:|---|
| small | 10 | 4 / 6 | 2 | 1 | `test/retrieval/testdata/small` |
| medium | 15 | 6 / 9 | 4 | 1 | `test/retrieval/testdata/medium` |
| large | 10 | 2 / 8 | 5 | 1 | 仓库根（`source=repo`、`fixture_dir=repo`） |

- 合计 32 题，题型覆盖文档第 13.1 节 7 类（配置定义、调用关系、影响分析、业务规则、字段读写、历史问题、调用链），另有金额计算、接口路由、知识卡三类附加题型。
- 独立核对（`TestAuditAnnotations`，已修正 fixture 根解析：`source=repo` 指向仓库根）：小/中/大全部 `expected_paths` 对应文件存在，`expected_symbols` 在标注答案文件中都能找到，`cards[].source_files`、`relations[].source_path` 均存在，`expected_cards` 均在 `cards` 中声明。
- 聚合类别覆盖：业务规则 5、调用关系 6、配置定义 6、调用链 3、字段读写 3、接口路由 3、知识卡 3、金额计算 3、历史问题 2、影响分析 1。

### 5.2 待实现完成后重点复核的风险点

1. **知识卡题全部是关键词式查询**：s10（`满减规则 知识卡`）、m13（`ReserveStock 预占规则 知识卡`）、l9（`IDF 归零 二元组 AND 缺陷卡`）均为 `style=keyword`；其中 s10 在 11:28 由自然语言改为关键词。自然语言问知识卡未被覆盖，且可能掩盖自然语言检索缺陷对通过率的影响。
2. **自然语言题占比低**：32 题中自然语言 12 题（小 4、中 6、大 2）；若报告只给汇总指标，需按 `style` 分组复核，防止关键词题拉高总体。
3. **card/ 路径是虚拟文档路径**：`card/order-discount-rule.md`、`card/stock-rule.md`、`card/retrieval-known-defects.md` 不在 fixture 文件树中，需由评估脚本通过知识写入接口写入并保留该路径；复核时必须确认卡片实际写入且返回的 `path` 与标注一致，不能用源码文件存在性代替。
4. **large 的 fixture 解析口径与 small/medium 不同**（`fixture_dir=repo`），评估脚本必须按 `source=repo` 解析到仓库根，否则会把仓库根相对路径拼到 `testdata` 下导致全题漏检。
5. 独立基线与 4 个已知检索缺陷（小库 IDF 归零、单文档库 blocked、自然语言二元组 AND、关系段 camelCase 匹配失败）仍可复现；实现者报告与最终结论必须如实记录，不得把这些缺陷造成的未达标写成达标。

### 5.3 验收工具就绪状态

- `test/acceptance/quality/audit_test.go`：读取实现者 `report.json` 的 `per_question` 明细，独立重算 Recall@5（宏平均）、Precision@5（固定分母 5）、Precision@k（实际返回数）、MRR、无关结果比例；核对题号唯一、答案非空、返回不超 5 条。待报告生成后可运行。
- `test/acceptance/quality/annotation_audit_test.go`：已补 fixture 根解析、符号存在性、关系来源存在性、知识卡声明与 `source_files` 核对、7 类题型覆盖检查。当前通过。
- 其余独立测试（检索指标、缺陷刻画、跨项目、关系、增量）当前通过；`TestAuditReportRecompute`/`TestAuditAnnotationValidity` 因报告未生成按设计跳过。

已修正审计脚本路径为 `../../retrieval/out/report.json`（支持 `REPORT_PATH` 覆盖），`TestAuditReportRecompute` 与 `TestAuditAnnotationValidity` 真正运行并通过。

## 6. 最终复核结论（2026-12-20）

- 独立复算全部指标与 `test/retrieval/out/report.json` 完全一致：总体 Recall@5=0.5190、Precision@5=0.1200（固定分母 5）、Precision@k=0.4876、MRR=0.5048、无关结果比例 7/28=0.2500；natural 13 题全 0，keyword 22 题 Recall@5=0.8258；结构关系 9/11；关系上下文 0/5；增量索引 5/5；跨项目错误命中 0。按档分组与 per_question 逐题明细一致。
- 未发现指标口径错误或谎报；实现者报告如实写明四项未达设计目标，并复现 4 个已知缺陷与 2 条语料限制（扫描器忽略 storage 目录、单文件 256 词元截断）。
- 合计题数为 35（不是早期草稿的 32）：small 10 + medium 15 + large 10；`questions/*.json` 在 11:34 有更新（s10 改回 natural，s8/l4 查询调整），完整报告已对应重新生成。
- 未在停止前书面完成的项：标注抽查（s10/m13/l9 知识卡题、自然语言题的答案正确性）仅由验收者口头确认「标注规格看起来合理」，尚未形成逐题结论；交接给后续处理者复核。
- 运行命令：`go run ./test/retrieval/cmd/eval`；`go test ./test/retrieval/... ./test/acceptance/quality/... -count=1`（均通过）。
