# 旧版数据资产审计（任务书 2.2 + 2.6）

> **状态标记（2026-12-12 文档清点）**：本文是 2026-12-01 的历史审计留档，第 8 章的迁移方案已实现为 `scripts/migrate-wiki-assets.mjs` 并交付（交付报告在 `docs/archive/`）。仍被该脚本引用，**路径不要改**。现状见 `docs/README.md`。

> 本阶段只做审计，**不含任何实现代码**。所有数字均来自本机实测（脚本已删除），
> 未实测的推断一律显式标注「推断」。
> 审计基线：HEAD `1d009f0`；被测四个仓库的知识库路径为各自仓库根的 `wiki/`。

---

## 1. 执行摘要

### 1.1 三句话结论

1. **没有知识资产丢失。** 四个仓库合计 113 个知识库文件、802 条索引 chunk、3295 个图谱节点、
   11552 条图边。yz 的 506 个 source chunk **去重后 506 条，对应文件全部存在，孤儿索引为 0**；
   图谱 393 条 snap 全部存在，悬空边 0、重复节点/边 0。
2. **yz 的真实问题是「索引建得全、知识建得少」**：506 个源码文件 → 1 张卡片 + 1 个页面，
   官方覆盖率口径 **10.4%**（yiqi-panel 44.9%）。这不是丢失，是缺口。
3. **真正需要抢救的不是 .bak，是 yz 记忆文件里的工具调用 XML 污染。**
   7 个记忆文件、68 个记忆节中有 **34 节（50%）** 被 `</conclusion>` + `<parameter name="sources">[...]`
   污染，导致这些节的「依据文件」在新版解析器下**全部解析为空**，
   写入一律返回 `NEEDS_REVIEW`。污染块里仍可恢复 **198 条**「文件」条目。

### 1.2 与主代理初查的三处修正

| 初查结论 | 实测结果 | 依据 |
|---|---|---|
| yz 的 506 个 source chunk 可能是孤儿索引 | **全错**：506 条 path 去重后仍是 506，文件全部存在，孤儿 0 | `fs.existsSync` 逐条核对 506/506 |
| yz 的 `.bak` 需要判断哪个是当前版 | 9 个全部满足「当前版 > .bak」，其中 7 个「当前版以 .bak 为前缀」 | 逐文件 diff + 行级集合比对 |
| 全局记忆 `~/wiki-memory/GLOBAL.md` 当前完全没被新版读取 | **部分错**：`kb_memory_read(scope=global)` 实测返回 2 节；`kb_search` 的 memory kind 能命中它。**只有 `kb_prepare` 明确不纳入** | `lib/prepare/units.mjs:143-145` 注释 + 实测 |

### 1.3 最需要关注的三件事（按危害排序）

| 级别 | 问题 | 位置 | 危害 |
|---|---|---|---|
| **P0** | 记忆文件被工具调用 XML 污染，34/68 节失去「依据文件」 | yz `wiki/memory/` 7 个文件 | 过期判定永久失效（status=unknown → 永远 NEEDS_REVIEW），记忆变成只读 |
| **P1** | yz `PROJECT.md` 单节 13707 tokens，超默认 `maxItemTokens=1200` | yz `wiki/memory/PROJECT.md` | `kb_prepare` 永远给不出它（`item_too_large`），最大的知识资产在供给链路上不可见 |
| **P2** | yz 的 9 个 `.bak` 与当前版**逐字节无关**但需逐个人工确认 | yz `wiki/` | 其中 1 个（路线图页）`.bak` 独有 27 行，含 12 条 cite 引用 |

---

## 2. 四仓库数据资产清单（全部实测）

### 2.1 总量

| 仓库 | wiki 文件数 | 逻辑字节 | 磁盘占用 | 卡片 | 页面 | 记忆文件 | 模块表 | 资源文件 | `.bak` |
|---|---|---|---|---|---|---|---|---|---|
| `/root/yiqi-panel` | 82 | 3,022,871 | 1.4M | **54** | **11** | 1 | 1 + 12 | 0 | 0 |
| `/www/wwwroot/yz.yiqion.cn` | 23 | 6,351,213 | 2.7M | **1** | **1** | 7 | 1 + 1 | 0 | **9** |
| `/root/wiki-knowledge-graph` | 6 | 944,517 | 414K | 0 | 0 | 2 | 0 | 0 | 1 |
| `/root/dsh-remote-dev` | 2 | 17,873 | 5.5K | 0 | 0 | 0 | 0 | 0 | 0 |
| **合计** | **113** | **10,336,474** | — | **55** | **12** | **10** | **15** | **0** | **10** |

> 磁盘占用远小于逻辑字节（稀疏比 52%–67%），因为 `index.db` 是 SQLite 稀疏文件。
> 「资源文件」= 图片/PDF/zip 等非文本附件，四个仓库 `wiki/` 下**实测为 0 个**（`find` 按
> `png/jpg/jpeg/svg/pdf/zip/gif/webp` 全无命中）。

### 2.2 卡片 front matter 完整性

四个仓库的 55 张卡片**全部**通过 `lib/write.mjs` 的 `validateCard`（≥200 字符 + `---` 开头），
且 front matter 五个必需键 `kind/name/category/scope/source_files` **零缺失、零空 name、零空 source_files**。

| 仓库 | 卡片 | 缺键 | 空 name | 空 source_files | 空壳卡 | YAML 解析失败 | 无 front matter |
|---|---|---|---|---|---|---|---|
| yiqi-panel | 54 | 0 | 0 | 0 | 0 | 0 | 0 |
| yz | 1 | 0 | 0 | 0 | 0 | 0 | 0 |

**yiqi-panel 的 kind / category 交叉表**（54 张）：

| kind \ category | 技术栈 | 模块架构 | 模块概述 | 编码规范 | 术语 | 视觉 | 安全 | 外部集成 | 错误处理 | 构建 |
|---|---|---|---|---|---|---|---|---|---|---|
| business_term | 6 | 10 | 10 | 10 | 1 | – | 1 | – | – | – |
| frontend_style | 1 | 1 | 1 | 1 | – | 1 | – | – | – | – |
| external_dependency | 3 | – | – | – | – | – | – | 1 | – | – |
| dependency_management | 1 | – | – | – | – | – | – | – | – | – |
| error_handling | – | – | – | – | – | – | – | – | 1 | – |
| build_system | – | – | – | – | – | – | – | – | – | 1 |
| configuration_system | 1 | 1 | 1 | 1 | – | – | – | – | – | – |

> **发现**：`kind` 与 `category` 两套词表并存且大量交叉——12 个模块的「技术栈/架构设计/概述/编码规范」
> 四张卡 `kind` 全部是 `business_term`（业务术语），与实际语义不符。新版 `tierOfCategory`
> （`lib/prepare/units.mjs:24-32`）只读 `category`，所以**迁移不受影响**，但这是历史数据质量问题。

### 2.3 页面质量（`validateWikiDoc` 全部通过）

| 仓库 | 页面 | 无 cite | 无 mermaid | 字数 <800 | cite 引用总数 | 失效引用 |
|---|---|---|---|---|---|---|
| yiqi-panel | 11 | 0 | 0 | 0 | 58 | **0** |
| yz | 1 | 0 | 0 | 0 | 14 | **1** |

yz 唯一失效引用：`internal/network/sessions/store.go`（实际文件是 `internal/network/sessions/session.go`）。

### 2.4 记忆资产（条目级）

| 仓库 | 文件 | 节数 | 结论行 | 「文件」依据行 | 无「结论」行 | 无「更新」行 | 无「文件」行 |
|---|---|---|---|---|---|---|---|
| yiqi-panel | `PROJECT.md` | 4 | 4 | 0 | 0 | 0 | 4 |
| yz | `PROJECT.md` | 34 | 34 | 140 | 0 | 0 | **17** |
| yz | `domains/api.md` | 4 | 4 | 6 | 0 | 0 | 1 |
| yz | `domains/data.md` | 2 | 2 | 4 | 0 | 0 | 1 |
| yz | `domains/deploy.md` | 5 | 5 | 13 | 0 | 0 | 3 |
| yz | `domains/misc.md` | 16 | 16 | 33 | 0 | 0 | 10 |
| yz | `domains/process.md` | 2 | 2 | 4 | 0 | 0 | 1 |
| yz | `domains/ui.md` | 5 | 5 | 15 | 0 | 0 | 1 |
| wiki-knowledge-graph | `PROJECT.md` | 4 | 3 | 3 | **1** | 0 | 3 |
| wiki-knowledge-graph | `domains/process.md` | 1 | 2 | 3 | 0 | 0 | 0 |

- **yz 的「无文件行」= 17 节，全部由 XML 污染造成**（见 §5），不是作者没写。
- wiki-knowledge-graph 的 `## 记忆写入必须精确修改` 节用 `- **要点**：` 而非 `- **结论**：`，
  这是**合法格式**（`KNOWN_KEYS` 含「要点」，`lib/memory-expiry.mjs:31`），不算缺陷。
- yz 记忆依据文件有效性：140 条中 **138 条存在、2 条失效**
  （`internal/system/config/config.go` 实际在 `internal/config/config.go`；`admin/users.html` 不存在）。
  domains 6 个文件共 75 条依据 **全部存在**。

### 2.5 模块配置

| 仓库 | `_index.yaml` | `_module.yaml` | 新版 `loadModuleIndex` 结果 |
|---|---|---|---|
| yiqi-panel | 1 | 12 | 13 模块（12 显式 + 「横切主题」隐式） |
| yz | 1 | 1 | 1 模块（「产品与阶段规划」） |
| wiki-knowledge-graph | 0 | 0 | `hasExplicitIndex=false`，0 模块 |
| dsh-remote-dev | 0 | 0 | `hasExplicitIndex=false`，0 模块 |

两个 `_index.yaml` 结构完全一致：`schema_version: 1` / `locale: zh-CN` / `branch` /
`nodes_managed: true` / `exported_at` / `modules`（key `''` 为根模块）。
**与新版 `kb_write_index_yaml` 写出的结构逐字段一致**（`lib/tools/project.mjs:118-125`）。

### 2.6 全局记忆

| 路径 | 字节 | 节数 | 项目归属 |
|---|---|---|---|
| `/root/wiki-memory/GLOBAL.md` | 1316 | 2 | `dsh`（特殊字符语法兼容）、`yz.yiqion.cn`（术语约定：用户=开发者端） |
| `/root/wiki-memory/GLOBAL.md.bak` | 510 | 1 | 仅 `dsh` 那条 |

- `.bak` 是当前版的**真前缀**（`cur.startsWith(bak) === true`），`bak` 独有非空行 **0** 条。
- 三个仓库（yiqi / yz / wkg）的向量库里**各有 1 条** `/root/wiki-memory/GLOBAL.md` 的 memory chunk
  （绝对路径，`lib/vector-collect.mjs:64-65,75` 的既定行为）；`dsh-remote-dev` 索引为空故无。

---

## 3. 数据库内容分析

### 3.1 向量库（`wiki/index/vector/v5/index.db`）

| 仓库 | chunks | source | wiki | memory | 库文件 | 索引 |
|---|---|---|---|---|---|---|
| yiqi-panel | **207** | 127 | 78 | 2 | 2,654,208 B | `idx_chunks_path` + `idx_chunks_path_uniq` |
| yz | **518** | **506** | 4 | 8 | 5,144,576 B | 同上 |
| wiki-knowledge-graph | **77** | 74 | 0 | 3 | 860,160 B | 同上 |
| dsh-remote-dev | **0** | 0 | 0 | 0 | 16,384 B | 同上（空库，建表但无数据） |

四个库的 `chunks` schema **逐字节一致**（5 列 + 2 索引），与 `lib/vector-db.mjs:24-37` 的
`REQUIRED_COLUMNS` 完全匹配 → 新版 `openDbReadOnly` 对四个库**全部返回 ok**（实测）。

### 3.2 图谱库（`wiki/index/graph/v4/graph.db`）

| 仓库 | nodes | edges | snap | function | class | file | interface | 边类型 |
|---|---|---|---|---|---|---|---|---|
| yiqi-panel | 1057 | 273 | 110 | 830 | 115 | 110 | 2 | import 272 / uses 1 |
| yz | **1996** | **11174** | **393** | 1439 | 158 | 393 | 6 | import 11174 |
| wiki-knowledge-graph | 242 | 105 | 59 | 182 | 1 | 59 | 0 | import 103 / uses 2 |
| dsh-remote-dev | — | — | — | — | — | — | — | **无 graph.db** |

四个表结构（nodes/edges/snap）与 4 个索引**与新版 `lib/graph/db.mjs:23-47` 逐字段一致**。

**完整性实测（三库全部通过）**：

| 仓库 | snap 条目 | snap 文件存在 | nodes 的 file 存在 | 重复节点 | 重复边 | 悬空边 |
|---|---|---|---|---|---|---|
| yiqi-panel | 110 | 110/110 | 110/110 | 0 | 0 | 0 |
| yz | 393 | 393/393 | 393/393 | 0 | 0 | 0 |
| wiki-knowledge-graph | 59 | 59/59 | 59/59 | 0 | 0 | 0 |

> **结论：三个图谱库都可以被新版直接复用，不需要重建。**
> 实测 `queryGraph("/www/wwwroot/yz.yiqion.cn")` 返回 nodes=1996 / edges=11174 的完整统计。

### 3.3 快照（`wiki/.meta/file-snapshot.json`）

| 仓库 | 条目 | 带 hash | 已消失条目 | 磁盘时间 |
|---|---|---|---|---|
| yiqi-panel | 138 | 132 | 0 | 12-01 12:11:30 |
| yz | 431 | **83** | **4** | 11-30 23:29:23 |
| wiki-knowledge-graph | 77 | 75 | 0 | 12-01 13:41:31 |
| dsh-remote-dev | 11 | 11 | 0 | 12-01 12:11:30 |

- yz 的 4 个消失条目已确认真的不存在：`internal/encryption/apps_api.go`、
  `internal/encryption/transfer_api.go`、`internal/identity/request.go`、`internal/orders/request.go`。
- yz 的 `withHash` 只有 83/431 → 348 个条目**无法做内容级复核**，迁移后首次 `kb_check_changes`
  会把「mtime 变了但内容没变」的文件误报为 `changed`（`lib/snapshot.mjs:51-57` 的 hash 豁免失效）。

---

## 4. `.bak` 文件逐个判定

### 4.1 总览（10 个，实测字节与关系）

| # | 仓库 | 文件 | 当前 | `.bak` | 当前>bak | 当前以 bak 为前缀 | bak 独有非空行 | 判定 |
|---|---|---|---|---|---|---|---|---|
| 1 | yz | `memory/PROJECT.md` | 49,657 | 48,629 | ✅ | **是** | 0 | **可删**（纯追加） |
| 2 | yz | `memory/domains/api.md` | 3,893 | 2,865 | ✅ | **是** | 0 | **可删** |
| 3 | yz | `memory/domains/data.md` | 2,810 | 1,960 | ✅ | **是** | 0 | **可删** |
| 4 | yz | `memory/domains/deploy.md` | 7,888 | 6,080 | ✅ | **是** | 0 | **可删** |
| 5 | yz | `memory/domains/misc.md` | 21,268 | 20,501 | ✅ | **是** | 0 | **可删** |
| 6 | yz | `memory/domains/process.md` | 1,820 | 730 | ✅ | **是** | 0 | **可删** |
| 7 | yz | `memory/domains/ui.md` | 6,360 | 5,440 | ✅ | **是** | 0 | **可删** |
| 8 | yz | `knowledge/zh/产品与阶段规划/分阶段交付模型.md` | 4,283 | 3,712 | ✅ | 否 | **4** | **可删**（见 4.2） |
| 9 | yz | `zh/content/项目概述/分阶段开发路线图.md` | 6,405 | 5,650 | ✅ | 否 | **27** | **保留待核**（见 4.3） |
| 10 | wkg | `memory/PROJECT.md` | 2,108 | 1,639 | ✅ | **是** | 0 | **可删** |

**产生机制**：`.bak` 是写入前自动备份的上一版，由两处代码产生——
`lib/write.mjs:36-39`（`writeProtected`，用于页面/卡片/模块表）与
`memory-edit.js:28-37`（`atomicWrite`，用于记忆）。两者都是「写前把旧内容存为 `<file>.bak`，
只保留 1 份」。因此 `.bak` **必然是当前版之前的某一版，不可能是更完整的版本**——
除非当前版被人工截断。下面逐个验证「当前版是否覆盖了 `.bak` 的全部信息」。

### 4.2 逐项判定依据

**第 1–7、10 项（7 个「当前以 bak 为前缀」）**：
行级集合比对结果为 `bakUniqueLines = 0`，即 `.bak` 的每一行都能在当前版里找到。
反向 `curUniqueLines` 分别是 5 / 6 / 8 / 8 / 7 / 4 / 3 / 5 行，全部是**新增内容**。
例：`domains/api.md` 新增 6 行，正是 `## 登录页三端入口与空响应事故` 这一整节（2026-12-01 记录）。
**判定：可删。当前版是 `.bak` 的超集，无信息损失。**

**第 8 项 `分阶段交付模型.md`（卡片，非前缀关系）**：
- 结构：两边都是 4 个 `##` 章节，标题**完全相同**。
- 差异：当前版多 4 条迁移文件引用（`migrations/0009`–`0012`）与 8 个源码引用；
  正文 3 段被改写（「阶段 2 已交付…」→ 增补「签名凭据、终端账号和 API Token、15 分钟 session…」）。
- `.bak` 独有的 4 行**全是旧表述**：如「阶段 2 尚缺账号密码/API Token 授权、session 绑定参数、
  应用级心跳策略和授权使用记录」——这些能力**当前版已声明实现**，属被更新取代，不是丢失。
- **判定：可删。**

**第 9 项 `分阶段开发路线图.md`（页面，非前缀关系，唯一需谨慎的）**：
- 结构：两边都是 8 个 `#`–`###` 标题，但 2 个章节被替换：
  `.bak` 的 `## 阶段依赖` / `## 当前运行状态` → 当前版的 `## 核心流程` / `## 当前状态与后续阶段`。
- `.bak` 独有 **27 行**，拆解：
  - **14 行是 cite 引用条目**（`migrations/0001`–`0008`、`internal/network/cards/*.go` 等）。
    cite 总数从 18 降到 14，被移除的 12 个引用**对应文件全部存在**（实测 12/12），
    只是这一页不再引用它们——属正常的引用收敛。
  - **13 行是正文**，含 3 处当前版不再出现的信息：
    ① 「现有冻结期规则有 24 小时和 7 天两种口径，仍需阶段 0 裁决」
    ② 「网络验证依赖身份和租户隔离」
    ③ 「上线运营阶段补齐监控、备份、故障处理和全局验收」
- **这三处信息是否真丢？实测逐项查证——没有丢**：
  - ① 在 `阶段拆分/03-账户与商业基础.md:41`（`settlement.freeze_hours` 默认 24 + 明确标注
    「TODO(待裁决)：结算周期 24h/7d 冲突尚无结论」）与 `docs/阶段0裁决表.md:65`（已裁决为统一值）、
    以及 `wiki/memory/PROJECT.md:2` 与 `domains/process.md:2` 两处记忆里**都还在**；
  - ② 「租户隔离」在 `阶段拆分/` 的 5 个文件里仍在（`00`/`02`/`04`/`05`/`README`）；
  - ③ 「备份演练 / 全局验收」在 `wiki/memory/PROJECT.md` 的 `## 端到端验收、备份演练与运维脚本`
    一节与 `阶段拆分/07-上线运营与稳定性.md:40` 里**更详细**地存在。
- **判定：可删，但建议在删除前把这 3 条「页面级表述」回写进当前页**（信息在别处有，
  只是这一页不再自包含；删 `.bak` 后就再也没有「这页曾经这么写过」的证据）。

**补充事实**：yz 的 `.gitignore:16` 已有 `*.bak`，且 `1d4503b`「.bak 备份副本不再入库」
已把当时入库的 6 个 `.bak` 从 git 移除。所以这 9 个 `.bak` **现在都是未跟踪文件**，
迁移时不会跟着 git 走。

---

## 5. 孤儿索引分析（506 个 source chunk）

### 5.1 实测结果：孤儿为 0

| 检查项 | 结果 |
|---|---|
| `source` chunk 行数 | 506 |
| 去重后 path 数 | **506**（无重复行） |
| 对应文件仍存在 | **506** |
| 已不存在（孤儿） | **0** |
| `memory` chunk | 8（7 个项目记忆 + 1 个 `/root/wiki-memory/GLOBAL.md`），全部存在 |
| `wiki` chunk | 4（`_index.yaml` + `_module.yaml` + 1 卡 + 1 页），全部存在 |

**结论：不存在「知识资产丢失」。主代理初查中「506 个 chunk 但只有 1 卡 1 页 → 历史源码已被删」
的推断被实测否定**——506 个源码文件就是 yz 项目当前的 506 个源码文件。

### 5.2 path 命名规律（判断是源码还是文档）

| 扩展名 | 数量 | 性质 |
|---|---|---|
| `.go` | 377 | 源码 |
| `.html` | 44 | 前端页面 |
| `.sql` | 43 | 数据库迁移 |
| `.md` | **22** | **文档** |
| `.py` | 16 | 脚本 |
| `.json` | 4 | 配置 |

**22 个 `.md` 全部是 yz 仓库根的真实文档，且全部存在（实测 22/22）**：

- 根目录 4 个：`README.md`(4937B)、`技术文档.md`(672B)、`补充1.md`(336B)、`补充2.md`(265B)
- `docs/` 9 个：`API.md`(16407B)、`接口级计费设计.md`(16081B)、`应用元信息下发设计.md`(10569B)、
  `全技能体检报告.md`(10291B)、`关键参数登记.md`(9514B)、`阶段0裁决表.md`(8560B)、
  `MODEL_REVIEW.md`(5396B)、`卡密能力扩展契约.md`(5376B)、`数据库迁移与升级.md`(3458B)
- `阶段拆分/` 9 个：`04-代理体系.md`(31549B)、`03-账户与商业基础.md`(25331B)、
  `01-平台基础.md`(25028B)、`02-网络验证核心.md`(17010B)、`07-上线运营与稳定性.md`(15645B)、
  `06-域名授权.md`(9664B)、`05-软件加密.md`(9398B)、`00-规则确认与阶段总览.md`(6859B)、
  `README.md`(3759B)

**合计 236,105 字节的文档被索引为 `source` chunk**——这是关键发现：
这 22 个文档是 yz 最厚的知识资产（`阶段拆分/04-代理体系.md` 单篇 31KB），
但它们**既不是卡片也不是页面**，新版 `kb_prepare` 的 `loadUnits` 完全看不见它们
（`loadUnits` 只扫 `knowledge/**`、`{lang}/content/**`、`memory/`，见 `lib/prepare/units.mjs:94-166`）。
它们只能通过 `kb_search(scope="source")` 以源码身份被检索到，**tier 为普通源码**。

> `技术文档.md` / `补充1.md` / `补充2.md` 实测是**阶段拆分入口的跳转页**
> （内容为「原文已迁入分阶段文档」+ 链接列表），不是「散落的历史文档」。
> 主代理对它们性质的判断在结果上正确（真实文件），但对其角色的描述需要修正。

### 5.3 索引新鲜度

| 检查项 | 结果 |
|---|---|
| `index.db` mtime | 2026-12-01 12:10:32 |
| 未被索引的文本文件 | **1 个**：`internal/identity/login_page_test.go`（3211B，mtime 12:11:16） |
| 已索引但 mtime 落后 | **1 个**：`internal/identity/admin_pages.go`（chunk 记 04:07:59Z，实际 04:11:37Z） |
| 非文本文件（按扩展名跳过） | 13 个（`.gitignore`/`.htaccess`/`go.mod`/`go.sum`/`run.sh`/zip/二进制等） |

两个文件都是 **12:11 之后**才改的，晚于 12:10:32 的建索引时刻 → 属正常的「索引未刷新」，
不是索引损坏。一次 `kb_index` 即可追平。

---

## 6. 迁移可行性矩阵

### 6.1 逐类型判定（全部经新版代码实测，非推断）

| 类型 | 现有数据在哪 | 新版能否接收 | 实测证据 | 迁移难度 |
|---|---|---|---|---|
| **知识卡片** | yiqi 54 张 / yz 1 张，均在 `wiki/knowledge/zh/**` | ✅ **完全能** | `loadUnits` 实测加载 54 / 1 张，`parseCardFrontMatter`（`lib/products.mjs:37-49`）只认 `knowledge/` 前缀——**路径已符合** | **低**：原样复制 |
| **Repo Wiki 页面** | yiqi 11 / yz 1，均在 `wiki/zh/content/**` | ✅ **完全能** | `loadUnits` 实测加载 11 / 1 页；`validateWikiDoc` 12 页全部通过 | **低**：原样复制 |
| **项目记忆 PROJECT.md** | yiqi 4 节 / yz 34 节 / wkg 4 节 | ✅ 能读，⚠️ 供给受限 | 实测全部被 `loadUnits` 收为 HIGH 单元；但 yz 单节 13707t 超 `maxItemTokens=1200` → `item_too_large` | **中**：需瘦身 |
| **域记忆 domains/*.md** | yz 6 个 / wkg 1 个 | ✅ **完全能** | 实测 7 个单元全部加载；但只有 `process`(529t) 与 `data`(794t) 能进默认 2000t 预算 | **低–中** |
| **模块表 `_index.yaml`** | yiqi 1 / yz 1 | ✅ **完全能** | `loadModuleIndex` 实测：yiqi 13 模块、yz 1 模块，`hasExplicitIndex=true` | **低**：原样复制 |
| **模块表 `_module.yaml`** | yiqi 12 / yz 1 | ✅ **完全能** | 同上；`scope` 尾斜杠写法已被 `normalizeScopePattern` 兼容（`lib/prepare/module-index.mjs:23-37`） | **低** |
| **向量索引 `index.db`** | 4 个库，chunks 207/518/77/0 | ✅ **能直接复用** | schema 与 `REQUIRED_COLUMNS` 完全匹配；`openDbReadOnly` 4/4 返回 ok；`search` 实测有结果 | **极低**：零迁移 |
| **图谱索引 `graph.db`** | 3 个库，nodes 1057/1996/242 | ✅ **能直接复用** | 表结构逐字段一致；`queryGraph` 实测返回完整统计 | **极低**：零迁移 |
| **变更快照 `file-snapshot.json`** | 4 个 | ⚠️ 能读但需重建基线 | yz 431 条中 348 条无 hash、4 条已失效 → 内容级复核失效 | **中**：建议重建 |
| **全局记忆 `~/wiki-memory/GLOBAL.md`** | 仓库外 1 个，2 节 | ⚠️ **部分能** | `kb_memory_read(scope=global)` 实测返回 2 节 ✅；`kb_search` memory kind 能命中 ✅；**`kb_prepare` 明确不纳入**（`lib/prepare/units.mjs:143-145`） | **低**（读）/ **需决策**（供给） |
| **资源文件（图片/附件）** | **0 个** | — | `find` 四仓库 `wiki/` 下 png/jpg/svg/pdf/zip/gif/webp 全无命中 | **无** |
| **`.bak` 备份** | 10 个 | ❌ **不应迁移** | 见 §4：9 个可删、1 个建议核后删；且 `*.bak` 不进索引（实测 bak chunk = 0） | **无**（删除） |

### 6.2 覆盖率对照（两个口径，都是实测）

| 仓库 | 源码总数（`kb_stats` 口径） | 被知识引用 | 覆盖率 | 知识产物数 |
|---|---|---|---|---|
| yiqi-panel | 138 | 62 | **44.9%** | 65（54 卡 + 11 页） |
| yz | 520 | 54 | **10.4%** | 2（1 卡 + 1 页） |
| wiki-knowledge-graph | 102 | 0 | 0.0% | 0 |
| dsh-remote-dev | 11 | 0 | 0.0% | 0 |

> `lib/tools/admin.mjs:86-93` 的官方口径。另注：`lib/web/data.mjs` 的 Web UI 口径
> （`unignore=["wiki"]`，把 `wiki/` 算进分母）给出 28.2% / 9.9%，两者不同源于分母定义，
> **不是数据错误**。报告统一采用官方 `kb_stats` 口径。

---

## 7. 迁移风险清单

### 7.1 P0 级（必须先处理，否则迁移后功能不可用）

| # | 风险 | 实测证据 | 影响 |
|---|---|---|---|
| **R1** | **记忆文件被工具调用 XML 污染** | yz `wiki/memory/` 7 个文件、68 节中 **34 节**含 `</conclusion>` + `<parameter name="sources">[...]`。分布：PROJECT 17/34、api 1/4、data 1/2、deploy 3/5、misc 10/16、process 1/2、ui 1/5 | 这 34 节的「文件」行被替换成 XML 块 → `parseSourceFiles` 返回空 → `assessSection` 返回 `status="unknown"` → `planProjectWrite` 一律返回 `NEEDS_REVIEW`，**记忆变成只读**。实测：写污染主题与写干净主题**都**返回 `NEEDS_REVIEW` |
| **R1b** | 污染可部分恢复 | 污染块里保留了完整的 JSON 数组 | 34 节共可恢复 **198 条**「文件」条目（PROJECT 99 / misc 57 / deploy 20 / data 7 / ui 6 / process 5 / api 4）。恢复后这些节即可正常参与过期判定 |
| **R2** | yz `PROJECT.md` 单节 13707 tokens | 实测 `loadUnits` 计算值 | 超默认 `maxItemTokens=1200` 的 11 倍 → 在 `kb_prepare` 里永远 `item_too_large`。实测默认 2000t 预算下 7 个记忆单元只有 2 个能进（`process` 529t、`data` 794t），`PROJECT` 13707t / `misc` 5922t / `deploy` 2173t / `ui` 1796t 全部 `item_too_large` |

### 7.2 P1 级（会降低迁移后质量）

| # | 风险 | 实测证据 | 影响 |
|---|---|---|---|
| **R3** | `PROJECT.md` 与 `domains/*.md` 大面积重复 | yz：34 个 domain 节中 **30 个与 PROJECT 同主题节逐字节相同**；PROJECT 独有 3 节、domains 独有 3 节、1 节内容不同（`阶段1平台基础当前实现`：PROJECT 2139B vs domain 740B） | 同一知识进两个单元 → `kb_prepare` 双份计费；且 `misc.md` 独有节与 PROJECT 独有节并存会造成同一主题两种说法 |
| **R4** | 快照 hash 缺失 | yz 431 条中仅 83 条带 hash（19.3%） | 迁移后首次 `kb_check_changes` 会把大量「mtime 变但内容未变」的文件误报为 `changed` |
| **R5** | 卡片 front matter 的 `kind` 与语义不符 | yiqi 54 张卡中 38 张 `kind=business_term`，实际是技术栈/架构/编码规范卡 | 不影响新版（只读 `category`），但会误导后续人工维护 |
| **R6** | 失效引用 | yz 卡片 `source_files` 56 条中 2 条失效（`migrations/0009_network_authorization_logs.sql` 实际叫 `0009_authorization_usage_logs.sql`；`internal/network/sessions/store.go` 实际是 `session.go`）；页面 cite 1 条失效（同上 sessions）；记忆 2 条失效 | `isShellProduct` 只在**全部**引用失效时判空壳，所以不会误删；但会稀释覆盖率与溯源可信度 |

### 7.3 P2 级（工程细节）

| # | 风险 | 实测证据 | 应对 |
|---|---|---|---|
| **R7** | 权限：yz 是 `www:www` | `find` 实测 yz `wiki/` 全部文件 `www:www`，而本机规范要求新建文件属主必须 `www:www`（root 建出 `644 root:root` → www 读不到/403） | 迁移脚本若以 root 运行，写完必须 `chown -R www:www` |
| **R8** | git `dubious ownership` | `git -c safe.directory=...` 才能读 yz 仓库；`git rev-parse` 直接跑报 `fatal: detected dubious ownership` | 任何对 yz 的 git 操作必须带 `-c safe.directory=/www/wwwroot/yz.yiqion.cn` |
| **R9** | 多语言目录：`en` 不存在 | 四个仓库实测均**无** `wiki/en/` | 新版 `language="en"` 会走 `language_unavailable` 分支（`lib/prepare/index.mjs:56-60`），属预期行为，无需补目录 |
| **R10** | 编码 | 四个仓库 `wiki/` 下所有 `.md`/`.yaml`/`.json`：**BOM 0、CRLF 0、非法 UTF-8 0**；仅 5 个文件末尾无换行 | 无风险；末尾换行不影响解析 |
| **R11** | `.bak` 混入索引 | 实测四库 `chunks` 里 `path LIKE '%.bak'` 命中 **0** | 无需处理 |
| **R12** | `dsh-remote-dev` 是空壳 | 2 个文件（`file-snapshot.json` + 空 `index.db`），0 chunk、无 graph.db、无卡片无页面无记忆 | 迁移时直接跳过或按「未初始化」处理 |
| **R13** | 页面/卡片 basename 撞名（新版既有行为） | yiqi 有 4 组各 12 张同名卡（`技术栈`/`架构设计`/`概述`/`编码规范`）+ 1 组卡页撞名（`安全设计`）。`dedupeByTopic`（`lib/prepare/index.mjs:20-36`）按 basename 去重 | **不是迁移引入的问题**，但实测 `kb_prepare` 在 20000t 预算下仍只给 7–11 篇 → 迁移后 54 张卡实际可用率约 20%。这是 P1 既有缺陷，应单独记录 |

---

## 8. 建议的迁移方案（步骤级，不实现）

### 8.1 总原则

1. **先清理、再搬运、最后重建派生数据。** 知识本体（卡片/页面/记忆/模块表）**原样复制**即可，
   结构已验证 100% 兼容；真正要动的是 §7 的 R1/R2/R3。
2. **索引不要重建，先复用。** 三个 `graph.db` 与四个 `index.db` schema 与新版逐字段一致，
   实测可直接查询。只有「索引落后于源码」时才跑一次 `kb_index`。
3. **`.bak` 一律不迁移**（§4 已逐个判定），只把 §4.3 那 3 条页面级表述回写进当前页。

### 8.2 步骤

| 步 | 动作 | 判据（可验证） |
|---|---|---|
| **0** | 冻结：四仓库各打一个 git tag / 全量备份 `wiki/` 目录 | 备份可解包、文件数一致 |
| **1** | **清洗 R1**：对 yz `wiki/memory/` 7 个文件，逐节把 `<parameter name="sources">[...]` 里的 JSON 数组还原成 `- **文件**：<path>` 行，删除 `</conclusion>` 与 `<parameter ...>` 残留 | 清洗后 68 节 `parseSourceFiles` 全部非空；可恢复 198 条文件条目；`<parameter` 命中数 = 0 |
| **2** | **校验 R1**：对清洗后的每节跑 `assessSection` | 不再有 `status="unknown"` 的节（`memory/PROJECT.md` 的 `## 记忆写入必须精确修改` 这类「只用要点不用文件」的节除外） |
| **3** | **瘦身 R2**：把 yz `PROJECT.md` 拆/裁到单节 ≤1200 tokens | `loadUnits` 后无 `item_too_large`；或明确改为「PROJECT 只留索引，正文全在 domains」 |
| **4** | **去重 R3**：删除 `PROJECT.md` 中与 `domains/*.md` 逐字节相同的 30 节，保留 PROJECT 独有的 3 节；对那 1 个内容不同的节（`阶段1平台基础当前实现`）人工裁决留哪版 | 删除后 PROJECT 与 domains 的节主题集合**无交集** |
| **5** | 修正 R6 的 5 条失效引用（3 处 `sessions/store.go`→`session.go`、1 处 `0009_*` 文件名、`config.go` 路径、`admin/users.html`） | 引用存在率 100% |
| **6** | 搬运：`knowledge/`、`zh/content/`、`memory/`、`_index.yaml`、`_module.yaml` **原样复制**到新版目录布局 | 复制后 `loadUnits` 加载数 = 原值（yiqi 66、yz 9、wkg 2） |
| **7** | 索引决策：**先不重建**，用现有 `index.db`/`graph.db` 跑 `kb_search`/`kb_graph_query`/`kb_stats` | 三路结果与迁移前一致（chunks 207/518/77/0；nodes 1057/1996/242） |
| **8** | 仅在「索引落后」时补跑：yz 有 2 个文件晚于索引（`login_page_test.go` 未索引、`admin_pages.go` mtime 落后） | 跑完 `kb_index` 后 source chunk 应为 507 |
| **9** | 快照重建 R4：迁移后**主动**跑一次 `kb_check_changes` 建新基线（不沿用 yz 那 431 条 19.3% 带 hash 的旧快照） | 新快照 hash 覆盖率 100% |
| **10** | 全局记忆决策：确认 `~/wiki-memory/GLOBAL.md` 是否要进 `kb_prepare`（当前明确不纳入，见 `lib/prepare/units.mjs:143-145`） | 若纳入，需改 `loadUnits`；若不纳入，迁移不涉及 |
| **11** | 验证：`kb_stats` 对照基线 | yiqi 54 卡/11 页/44.9%；yz 1 卡/1 页/10.4%；wkg 0/0/0% |
| **12** | 收尾：删除 10 个 `.bak`；对 yz 执行 `chown -R www:www`（R7） | `find -name '*.bak'` = 0；`stat` 属主全为 `www:www` |

### 8.3 明确不建议做的事

| 不做 | 理由（实测依据） |
|---|---|
| 不要重建向量/图谱索引 | schema 完全一致，`queryGraph`/`search` 实测可用；重建耗时且无收益 |
| 不要迁移 `.bak` | 9 个是当前版真子集，1 个经查证信息在别处仍在；且 `*.bak` 不进索引 |
| 不要试图「找回丢失的源码索引」 | 506 个 source chunk 的对应文件**全部存在**，孤儿为 0 |
| 不要为 `dsh-remote-dev` 做迁移 | 0 chunk / 无 graph.db / 无任何知识产物 |
| 不要补 `en` 目录 | 四个仓库均无 `en`，新版会正确报 `language_unavailable` |

---

## 附录 A：审计方法与可复现命令

所有数字由一次性 Node 脚本 + `node:sqlite` + `fs.statSync` 实测得出，脚本运行后已删除。核心判据：

- **chunk 孤儿判定**：`SELECT path,kind FROM chunks` → 逐条 `fs.existsSync(path.resolve(repo, path))`
- **`.bak` 关系判定**：`cur.startsWith(bak)` + 行级集合差（`bakUniqueLines` / `curUniqueLines`）
- **卡片完整性**：`js-yaml` 解析 front matter，检查 5 个必需键
- **兼容性验证**：直接 `import` 新版 `lib/prepare/units.mjs`、`lib/prepare/module-index.mjs`、
  `lib/products.mjs`、`lib/write.mjs`、`lib/vector-db.mjs`、`vector.js`、`graph.js` 跑真实数据
- **覆盖率**：照 `lib/tools/admin.mjs:86-93` 的算法复算（`collectSourceFiles` + `buildSourceMap`）

## 附录 B：未做的检查（明确声明）

| 未做 | 原因 |
|---|---|
| 未实际执行迁移 | 本阶段只出审计报告，不写实现 |
| 未验证 `kb_write_card`/`kb_write_wiki` 对历史文件的重写行为 | 迁移只做「原样复制」，不触发重写路径；如将来要重写需另测（`writeProtected` 会生成新 `.bak` 并做人工区块保护，`lib/write.mjs:32-43`） |
| 未测 `kb_memory_merge` 对污染节的行为 | 只在 `planProjectWrite` 上做了实测（`NEEDS_REVIEW`）；`planMerge` 走同一 `assessSection`，推断行为一致（**推断**，未实测） |
