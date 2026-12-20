# docs/ 索引 —— 每份文档是什么、哪天写的、还有效吗

> 本文件由 2026-12-12 的文档清点建立。**只做索引与状态标注，不改任何文档正文。**
> 目录约定：仍在生效的设计/审计留在 `docs/`；已完成使命的过程留档移到 `docs/archive/` 并加 `YYYY-MM-DD-` 日期前缀。
> 代码里对文档的引用（`lib/`、`bin/`、`scripts/` 的注释）**一律按原路径**，所以留在 `docs/` 的五份**不许改名或移动**。

## 一、总表

| 文档 | 是什么 | 日期 | 还有效吗 | 现在该看哪份 |
|---|---|---|---|---|
| [ARCH-REVIEW.md](ARCH-REVIEW.md) | 架构讨论稿：核对「三级供给架构 + `kb_prepare`」的可行性，指出「模块表写了但没接线」 | 2026-12-01 | **历史留档**（结论已实现，正文不更新） | 想看落地结果看 [P1-DESIGN.md](P1-DESIGN.md)；看代码看 `lib/prepare/` |
| [AUDIT-AUTOUPDATE.md](AUDIT-AUTOUPDATE.md) | 自动更新审计：快照/变更检测的缺陷与机制设计（P0-1/2/3、G-A、G-B） | 2026-12-01 | **历史留档**（缺口已全部修复，文中行号已失效） | 看现行实现 `lib/tools/changes.mjs`、`lib/move-detect.mjs` |
| [AUDIT-LEGACY.md](AUDIT-LEGACY.md) | 旧版知识资产审计：四仓库资产清单、`.bak` 判定、记忆文件 XML 污染 | 2026-12-01 | **历史留档**（迁移方案已实现为脚本） | 看 `scripts/migrate-wiki-assets.mjs`；交付记录在 `archive/2026-12-01-DELIVERY-6.2-MIGRATION.md` |
| [AUDIT-RETRIEVAL.md](AUDIT-RETRIEVAL.md) | 检索专项审计：证明「不是向量检索」、召回率 46.2%、15 条缺陷 | 2026-12-01 | **部分过期**：缺陷多数已修，核心结论「零处调用 `.embed()`、语义不参与打分」**已被取代** | 看 `lib/vector-semantic.mjs`、`embedding.js`、`lib/vector-bm25.mjs` |
| [P1-DESIGN.md](P1-DESIGN.md) | 三级上下文供给架构设计书：`kb_prepare` 的六阶段、去重、预算、gap | 2026-12-01 | **仍有效**（已落地并在用）；但阶段清单缺全量注入与漂移检测，L4「无语义」的表述只对 L3/L4 成立 | 看 `lib/prepare/index.mjs`（编排）与 `lib/prepare/*.mjs` |
| [architecture/REPO-WIKI-2.0.md](architecture/REPO-WIKI-2.0.md) | Repo Wiki 2.0 最终架构设计与实施规范：Go 重写、四层检索、任务上下文引擎、多仓库隔离、知识生命周期、迁移方案与验收标准 | 2026-12-20 | **待实施**（目标设计，尚未落地） | 完整原文；按议题拆分版见 [architecture/REPO-WIKI-2.0/README.md](architecture/REPO-WIKI-2.0/README.md) |

## 二、`archive/` 里的过程留档（历史记录，不需要更新）

全部是 2026-12-01 当天的一次性交付/验证记录。**它们的价值是「当时实测到了什么」，不是「现在该怎么做」**；与代码冲突时一律以代码为准。

| 文档 | 是什么 | 日期 | 还有效吗 |
|---|---|---|---|
| [archive/2026-12-01-BRIEFING-for-GPT.md](archive/2026-12-01-BRIEFING-for-GPT.md) | 交给外部模型评估的现状简报（自包含，不含代码库） | 2026-12-01 | 历史记录；其「知识层全量注入」主张后来落地为 `lib/prepare/full-inject.mjs` |
| [archive/2026-12-01-READONLY-AUDIT-R2.md](archive/2026-12-01-READONLY-AUDIT-R2.md) | 只读核查 R2：8 项边界验证（覆盖率 45.7%、graph 零调用边、symlink 绕过） | 2026-12-01 | 历史记录；结论已并入 P0/P1 |
| [archive/2026-12-01-P0-DELIVERY.md](archive/2026-12-01-P0-DELIVERY.md) | P0 交付：路径穿越、检索只读化、AGENTS.md、schema 精简 | 2026-12-01 | 历史记录（已交付） |
| [archive/2026-12-01-P1-DELIVERY.md](archive/2026-12-01-P1-DELIVERY.md) | P1 交付：`kb_prepare` 十步计划逐项状态、156 测试 | 2026-12-01 | 历史记录（已交付） |
| [archive/2026-12-01-DELIVERY-6.1-AUTOUPDATE.md](archive/2026-12-01-DELIVERY-6.1-AUTOUPDATE.md) | 6.1 交付：增量索引、知识影响分析、移动检测 | 2026-12-01 | 历史记录（已交付） |
| [archive/2026-12-01-DELIVERY-6.2-MIGRATION.md](archive/2026-12-01-DELIVERY-6.2-MIGRATION.md) | 6.2 交付：资产迁移与记忆污染修复工具 | 2026-12-01 | 历史记录；注意该迁移**未在本机执行**（沙箱权限），工具可用 |
| [archive/2026-12-01-DELIVERY-6.3-RETRIEVAL.md](archive/2026-12-01-DELIVERY-6.3-RETRIEVAL.md) | 6.3 交付：dedupe、yaml 剔出语料、精确标识符检索 | 2026-12-01 | 历史记录（已交付） |
| [archive/2026-12-01-DELIVERY-6.4-SUBMIT.md](archive/2026-12-01-DELIVERY-6.4-SUBMIT.md) | 6.4 交付：12 个提交清单、10 类任务验收 | 2026-12-01 | 历史记录；其中的提交哈希可用于回溯 |
| [archive/2026-12-01-VERIFY-LIVE.md](archive/2026-12-01-VERIFY-LIVE.md) | 重启后真实验证：19 工具在线、10 类任务实测 | 2026-12-01 | 历史记录（当时的服务状态） |

## 三、看文档前必须知道的三件事

1. **文档里的行号会失效。** 2026-12-01 之后代码持续重构（如 `lib/tools/project.mjs` 拆出了 `lib/tools/changes.mjs`），所有 `文件:行号` 只代表当天状态，引用前先用 `grep` 回填。
2. **测试基线已经变了。** 文档里写的是 44 / 156 / 163 / 209 / 217 项，当前是 311 项（`npm test`，2026-12-12 实测）。
3. **审计文档是「当时的问题清单」，不是「现在的实现说明」。** 想知道现在怎么做的，读 `lib/` 下的代码与根目录 `README.md`；本目录的文档只用于理解**为什么这么设计**。
