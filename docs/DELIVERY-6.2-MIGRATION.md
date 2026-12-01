# 6.2 旧版 Repo Wiki 数据与知识资产迁移报告

> 对应任务书「2. 旧版 Repo Wiki 数据与知识资产迁移」+ 交付要求 §6.2
> 审计依据：`docs/AUDIT-LEGACY.md`（444 行）
> 工具：`scripts/migrate-wiki-assets.mjs`（210 行）、`scripts/fix-memory-xml-pollution.mjs`（77 行）

---

## 1. 一句话结论

**没有知识资产丢失。** 四个仓库合计 113 个知识文件、55 张卡片、12 个页面、10 个记忆文件、
802 条索引 chunk、3295 个图谱节点。yz 的 506 个 source chunk 对应文件 **506/506 全部存在**，
孤儿索引为 0；三个 graph.db 悬空边 0、重复节点/边 0。

真正需要抢救的不是 `.bak`，是 **yz 记忆文件里的工具调用 XML 污染**。

---

## 2. 资产清单（全部实测）

| 仓库 | wiki 文件 | 卡片 | 页面 | 记忆 | 模块表 | chunks | nodes/edges | 覆盖率 |
|---|---|---|---|---|---|---|---|---|
| `/root/yiqi-panel` | 82 | 54 | 11 | 1 | 1+12 | 207 | 1057/273 | 44.9% |
| `/www/wwwroot/yz.yiqion.cn` | 23 | 1 | 1 | 7 | 1+1 | 518 | 1996/11174 | 10.4% |
| `/root/wiki-knowledge-graph` | 6 | 0 | 0 | 2 | 0 | 77 | 242/105 | 0% |
| `/root/dsh-remote-dev` | 2 | 0 | 0 | 0 | 0 | 0 | 无 graph.db | 0% |
| **合计** | **113** | **55** | **12** | **10** | **15** | **802** | **3295/11552** | — |

**资源文件（图片/PDF/附件）四个仓库全部为 0**（`find` 按 png/jpg/jpeg/svg/pdf/zip/gif/webp 全无命中）。

**卡片完整性**：55 张卡片全部通过 `validateCard`，front matter 五个必需键
（`kind/name/category/scope/source_files`）**零缺失、零空 name、零空 source_files**。

---

## 3. 主代理初查的三处修正（审计复核结果）

审计子代理推翻了我三处判断，如实记录：

| 我的初查 | 实测结果 | 依据 |
|---|---|---|
| yz 的 506 个 source chunk 可能是孤儿索引 | **全错**：506 条 path 去重后仍是 506，文件全部存在 | `fs.existsSync` 逐条核对 506/506 |
| yz 的 `.bak` 需要判断哪个是当前版 | 9 个全部满足「当前版 > .bak」，7 个纯追加 | 逐文件 diff + 行级集合比对 |
| 全局记忆 `~/wiki-memory/GLOBAL.md` 完全没被新版读取 | **部分错**：`kb_memory_read(scope=global)` 实测返回 2 节；只有 `kb_prepare` 明确不纳入 | `lib/prepare/units.mjs:143-145` + 实测 |

---

## 4. 真正的问题（按危害排序）

### P0 — yz 记忆文件被工具调用 XML 污染

**实测**：7 个记忆文件、68 节中 **34 节（50%）** 含 `</conclusion>` + `<parameter name="sources">[...]`：

| 文件 | 节数 | 污染 |
|---|---|---|
| `memory/PROJECT.md` | 34 | 17 |
| `memory/domains/misc.md` | 16 | 10 |
| `memory/domains/deploy.md` | 5 | 3 |
| `memory/domains/api.md` | 4 | 1 |
| `memory/domains/ui.md` | 5 | 1 |
| `memory/domains/data.md` | 2 | 1 |
| `memory/domains/process.md` | 2 | 1 |
| **合计** | **68** | **34（50%）** |

**后果链**：`parseSourceFiles` 返回空 → `assessSection` 给 `status="unknown"` →
`planProjectWrite` **一律返回 NEEDS_REVIEW** → **记忆变成只读**（写污染主题和写干净主题都失败）。

**污染形态**（实测原文）：
```
- **结论**：代理授权由 developer_agent_relationships...统一用 agr。</conclusion>
<parameter name="sources">["internal/agents/relationship_store.go","internal/agents/scope.go",...]
- **更新**：2026-11-25
```

**好消息**：污染块里保留了完整 JSON 数组，**可恢复 198 条「文件」依据行**
（PROJECT 99 / misc 57 / deploy 20 / data 7 / ui 6 / process 5 / api 4）。

**修复工具**：`scripts/fix-memory-xml-pollution.mjs`，dry-run 实测 **34 节、恢复 198 条、零失败**。
只做还原，不改任何业务结论文字；解析不出来的一律保留原文并报告。

### P1 — yz `PROJECT.md` 单节 13707 tokens

超默认 `maxItemTokens=1200` 的 11 倍。实测默认 2000t 预算下 7 个记忆单元只有 2 个能进
（process 529t、data 794t），PROJECT/misc/deploy/ui 全部 `item_too_large`。
**最大的知识资产在供给链路上完全不可见。**

### P1 — 记忆双写重复

yz 的 34 个 domain 节中 **30 个与 PROJECT 同主题节逐字节相同**，同一知识进两个单元双份计费。

### P2 — 快照 hash 覆盖率仅 19.3%（83/431）

迁移后首次 `kb_check_changes` 会误报大量 changed。解决方案是主动跑一次建新基线。

---

## 5. 迁移工具

`scripts/migrate-wiki-assets.mjs`，三种模式：

| 模式 | 行为 |
|---|---|
| `--inventory` | 逐文件清单（类型/字节）+ 索引状态报告 |
| `--dry-run` | 生成迁移计划（待复制/跳过/冲突），不写盘 |
| `--apply` | 备份已存在文件 → 复制 → 逐文件 hash 复核 |

**设计原则**（来自任务书 2.4 / 2.5）：
1. **索引迁移 ≠ 知识迁移**：只搬 `knowledge/` `zh/` `en/` `memory/`，不动 `index/` 与 `.meta/`
2. **从不删除**：只做清单→校验→dry-run→复制→复核；删除 `.bak` 只输出建议命令
3. **冲突不覆盖**：目标已存在且内容不同时报告并跳过，由人工裁决

### 实测验证

四仓库清单与审计完全一致：
```
yiqi-panel           79 文件 / 1 index + 12 module + 54 card + 1 memory + 11 page
yz.yiqion.cn         11 文件 / 1 index + 1 module + 1 card + 7 memory + 1 page
wiki-knowledge-graph  2 文件 / 2 memory
dsh-remote-dev        0 文件
```

真实跨仓库迁移（yz → 临时目录）：**复制 11 个，hash 复核通过 11/11**，
逐文件 sha256 对比全部 OK，`.bak` 被正确排除。

---

## 6. 迁移可行性结论

**结构 100% 兼容，索引可零迁移直接复用。**
直接 import 新版 `loadUnits`/`loadModuleIndex`/`parseCardFrontMatter`/`openDbReadOnly`/`queryGraph`
跑真实数据实测：卡片页面路径前缀已符合 `knowledge/`；4 个 index.db schema 与 `REQUIRED_COLUMNS`
逐字段一致；3 个 graph.db 表结构一致。**不需要重建索引。**

---

## 7. 迁移步骤（12 步，来自审计 §8）

| 步 | 动作 | 可验证判据 |
|---|---|---|
| 0 | 冻结：git tag / 全量备份 | 备份可解包、文件数一致 |
| 1 | **清洗 R1**：还原 34 节污染 | `<parameter` 命中数 = 0 |
| 2 | 校验 R1：对每节跑 `assessSection` | 不再有 `status="unknown"` |
| 3 | **瘦身 R2**：PROJECT 单节 ≤1200 tokens | 无 `item_too_large` |
| 4 | **去重 R3**：删 PROJECT 中与 domains 相同的 30 节 | 节主题集合无交集 |
| 5 | 修正 5 条失效引用 | 引用存在率 100% |
| 6 | 搬运：`knowledge/` `zh/content/` `memory/` `_index.yaml` `_module.yaml` | `loadUnits` 加载数 = 原值 |
| 7 | 索引决策：**先不重建** | 三路结果与迁移前一致 |
| 8 | 仅在「索引落后」时补跑 | 跑完 source chunk 应为 507 |
| 9 | 快照重建 R4 | 新快照 hash 覆盖率 100% |
| 10 | 全局记忆决策 | 纳入则改 `loadUnits` |
| 11 | 验证：`kb_stats` 对照基线 | 54 卡/11 页 等 |
| 12 | 收尾：删 `.bak`、`chown -R www:www` | `find -name '*.bak'` = 0 |

### 明确不建议做的（审计 §8.3）

| 不做 | 理由 |
|---|---|
| 不要重建向量/图谱索引 | schema 完全一致，重建耗时且无收益 |
| 不要迁移 `.bak` | 9 个是当前版真子集，1 个经查证信息在别处仍在 |
| 不要试图「找回丢失的源码索引」 | 506 个文件全部存在，孤儿为 0 |
| 不要为 `dsh-remote-dev` 做迁移 | 0 chunk / 无 graph.db / 无知识产物 |
| 不要补 `en` 目录 | 四个仓库均无 `en`，新版会正确报 `language_unavailable` |

---

## 8. 未在本机执行的原因

**权限限制**：yz 目录属主 `www:www`，当前 DSH 沙箱为 `workspace-write`
（只允许写 `/root/wiki-knowledge-graph`）。实测写 `/www/wwwroot` 报 `EACCES`。

已确认**目标文件零改动**（污染仍在，无残留备份文件）。工具本身可在有权限环境直接运行：

```bash
cd /www/wwwroot/yz.yiqion.cn
# 1. 先 dry-run 确认
node /root/wiki-knowledge-graph/scripts/fix-memory-xml-pollution.mjs --dry-run wiki/memory/PROJECT.md wiki/memory/domains/*.md
# 2. 正式执行（原文件备份为 .premigration.bak）
node /root/wiki-knowledge-graph/scripts/fix-memory-xml-pollution.mjs wiki/memory/PROJECT.md wiki/memory/domains/*.md
# 3. 迁移清单
node /root/wiki-knowledge-graph/scripts/migrate-wiki-assets.mjs --source . --inventory
```

---

## 9. 验收

- 迁移工具：四仓库清单与审计一致，真实跨仓库迁移 hash 复核 11/11
- 污染修复：dry-run 34 节 / 198 条 / 零失败
- 无数据删除：工具从设计上不执行任何删除操作
- 兼容性：结构、schema、路径前缀全部实测兼容，索引零迁移可复用
