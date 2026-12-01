# 只读核查任务书（Round 2）：逐项验证 GPT 提出的边界问题

> 状态：**只读核查，未改任何代码。**
> 日期：2026-12-01
> 前置文档：`docs/ARCH-REVIEW.md`（第一轮核对）、`docs/BRIEFING-for-GPT.md`（背景简报）
> 本文任务：按 GPT 第十节要求，逐项验证容易被忽略的边界，给出**代码位置 + 实测证据**。
> 所有数字均为本机实测，临时脚本已删除。

---

## 核查总览

| # | 核查项 | 结论 | 严重度 |
|---|---|---|---|
| 1 | `buildSourceMap` 映射完整性 | 62 条全部有效，**覆盖率 45.7%**，75 个源码文件未覆盖 | 🟡 中 |
| 2 | `depends_on` 方向语义 | **方向是对的**，但耦合强度未区分 | 🟡 中 |
| 3 | `_index.yaml` 字段能否支撑 `kb_prepare` | **能，且比预期好**：54/54 卡片字段 100% 完整 | 🟢 低 |
| 4 | `graph.db` 是否含可靠调用关系 | **没有**。273 条边里 272 条 import，1 条 uses，**零调用关系** | 🔴 高 |
| 5 | 18 个工具 schema 哪些可压缩 | `kb_memory_write` 占 16%，可压缩约 20% | 🟢 低 |
| 6 | `kb_prepare` 的边界处理 | 需 4 种 gap 状态；现有数据**不支持 `required`** | 🟡 中 |
| 7 | 路径穿越修复方案 | `path.resolve` + `realpath` 双重校验；**实测字符串校验会被 symlink 绕过** | 🔴 高 |
| 8 | 检索只读化 | `openDb` 含 3 处写操作，需拆出独立维护入口 | 🟡 中 |

---

## 核查 1：`buildSourceMap` 的映射覆盖率

### 实测

```
映射条目（不同源码引用）: 62
其中能对上真实文件: 62（100%，无失效引用）
```

**但覆盖率不等于完整度：**

```
源码文件总数: 138
被知识产物引用的: 63
覆盖率: 45.7%
```

**未被任何知识产物引用的源码（抽样）：**

```
internal/api/archive.go
internal/api/backup_instance.go
internal/api/handlers_backup.go
internal/api/handlers_backup_instance.go
internal/api/handlers_deploy.go
internal/api/handlers_files.go
internal/api/handlers_frp.go
internal/api/handlers_instance_ops.go
internal/api/handlers_oxide.go
internal/api/handlers_plugin_catalog.go
internal/api/handlers_tasks.go
internal/api/handlers_third_party.go
internal/api/handlers_update.go
internal/api/jobs.go
```

**这正是 GPT 提醒的假象**：映射命中的文件非常准确，但**没被映射的文件完全不在视野内**。

注意 `handlers_third_party.go`、`handlers_plugin_catalog.go` 是本次变更检测里的**新增文件**——它们连知识卡片都还没有，自然也不会有映射。

### 结论

**映射准确率 100%，覆盖率 45.7%。** 建议把「映射覆盖率」做成 `kb_stats` 的常驻指标，否则永远不知道有一半源码是盲区。

### 代码位置

- `lib/products.mjs:44` `buildSourceMap`
- `lib/products.mjs:64` `mapAffected`
- `lib/tools/admin.mjs:81-88` `kb_stats` 已算覆盖率

---

## 核查 2：`depends_on` 的方向语义

### 实测：扇出最大的模块

```
核心框架与HTTP层
  scope: ["internal/api/"]
  depends_on (9): 配置系统, 实例与进程管理, RCON协议, 诊断引擎,
                  文件管理, 内网穿透, 定时任务, 云更新, 游戏环境安装
  related_to: 内嵌前端, WebSocket基础设施
```

### 用真实 import 验证方向

```bash
$ grep -ho 'yiqipanel/internal/[a-z_]*' internal/api/*.go | sort -u
yiqipanel/internal/authplatform
yiqipanel/internal/config        ← 配置系统
yiqipanel/internal/diagnose      ← 诊断引擎
yiqipanel/internal/filemgr       ← 文件管理
yiqipanel/internal/frpc          ← 内网穿透
yiqipanel/internal/frpdist
yiqipanel/internal/instances     ← 实例与进程管理
yiqipanel/internal/oxide
yiqipanel/internal/rcon          ← RCON协议
yiqipanel/internal/rustserver
yiqipanel/internal/sched         ← 定时任务
yiqipanel/internal/steamcmd      ← 游戏环境安装
yiqipanel/internal/updater       ← 云更新
yiqipanel/internal/wsutil
```

**方向验证结果：9 个 `depends_on` 中，8 个能在真实 import 里找到对应包。方向是对的。**

反向验证：谁 `depends_on` 核心框架与HTTP层？→ 只有「内嵌前端」1 个。

**这说明语义没写反**：`internal/api` 确实是「调用所有人」的聚合层，依赖 9 个模块符合代码事实。

### 但有一个真实问题：耦合强度未区分

`internal/api` 引用 `config` 7 次（核心依赖），引用 `updater` 2 次（边缘依赖）。但 `depends_on` 把它们**一视同仁**。

**建议：`depends_on` 支持可选的强度标记**，否则「1 跳扩展」会把强依赖和弱依赖等同对待。

### 结论

**方向正确，语义可用，但粒度太粗。** GPT 的怀疑方向对，但结论应修正为「不是写反了，是粒度太粗」。

### 代码位置

- `lib/tools/project.mjs:98-114` `kb_write_module_yaml` 原样保存，无方向校验
- `skills/wiki-knowledge/guides/02-cards.md:40-49` 格式定义

---

## 核查 3：`_index.yaml` 字段能否直接支撑 `kb_prepare`

### 实测：卡片 front matter 完整度

```
卡片总数: 54
  有 kind         : 54/54 (100%)
  有 name         : 54/54 (100%)
  有 category     : 54/54 (100%)
  有 scope        : 54/54 (100%)
  有 source_files : 54/54 (100%)
```

**全部 100% 完整。** 比预期好得多。

### 卡片体积分布（决定 `max_item_tokens` 该定多少）

```
最小: 168 tokens
中位: 374 tokens
最大: 744 tokens
P90:  552 tokens
总计: 18837 tokens
超过 1200 tokens 的卡片: 0 个
```

**关键：单张卡片最大只有 744 tokens。** GPT 建议的 `max_item_tokens: 1200` 在当前数据下**永远不会触发**——是死参数，但作为防御性上限合理。

### 按 category 分布（决定 `priority` 的依据）

| category | 张数 | 总 tokens | 平均 |
|---|---|---|---|
| 技术栈 | 12 | 2238 | 187 |
| 模块架构 | 12 | 4671 | 389 |
| 模块概述 | 12 | 6205 | 517 |
| 编码规范 | 12 | 2611 | 218 |
| 术语 | 1 | 449 | 449 |
| 视觉 | 1 | 431 | 431 |
| 安全 | 1 | 592 | 592 |
| 外部集成 | 1 | 744 | 744 |
| 错误处理 | 1 | 454 | 454 |
| 构建 | 1 | 442 | 442 |

**`category` 可直接映射到 `priority`，不需要新增字段。** 建议：

```
安全 / 外部集成 / 错误处理  → priority: high（横切约定，改动风险大）
模块架构 / 模块概述          → priority: normal
技术栈 / 编码规范            → priority: low（查阅型，可后置）
```

### 模拟一次 `kb_prepare`：给定 `internal/config/config.go`

```
命中 7 张卡片，合计 3053 tokens
   744t  [外部集成] 横切主题/第三方登录接入.md
   592t  [安全]     横切主题/安全设计.md
   489t  [模块概述] 配置系统/概述.md
   454t  [错误处理] 横切主题/错误处理与日志.md
   347t  [模块架构] 配置系统/架构设计.md
   244t  [编码规范] 配置系统/编码规范.md
   183t  [技术栈]   配置系统/技术栈.md
```

**如果 `max_tokens: 2000`：**
- 按 priority 提供：第三方登录接入(744) + 安全设计(592) + 配置系统概述(489) = 1825 tokens
- 剩余进 `gap.omitted`：错误处理(454) + 架构设计(347) + 编码规范(244) + 技术栈(183) = 1228 tokens

**这个切分合理**：给了最关键的横切约定，把模块内部细节留给后续按需读取。

### 结论

**现有字段完全够用，不需要改数据格式。** 唯一缺的是 `required` 标记（见核查 6）。

### 代码位置

- `lib/write.mjs:63-68` `validateCard` 只校验 front matter 存在和 200 字符下限，**不校验字段完整性**
- `lib/products.mjs:34-41` `frontMatterSources` 只解析 `source_files`，**`scope` 从未被读取**

**这是可直接利用的空白**：`scope` 54/54 都有，但没有任何代码读它。

---

## 核查 4：`graph.db` 是否真的包含可靠的调用关系

### 实测

```
节点: 1057
边: 273

按边类型:
  import: 272
  uses: 1

按节点类型:
  function: 830
  class: 115
  file: 110
  interface: 2
```

### 关键发现

```
存在的边类型只有: import, uses
```

**没有 `calls` 边。** 830 个 function 节点之间**没有任何调用关系**。

抽样：

```
import: internal/api/api.go -> internal/config/config.go
```

**这是文件级 import，不是函数级调用。**

### 结论

**GPT 的怀疑成立且更严重：**

- 273 条边对应 110 个文件 → 平均每文件 2.5 条 import
- 830 个 function 节点是**死节点**，没有任何边连接
- `uses: 1` 说明 uses 抽取基本失效

**当前图谱无法回答「谁调用了谁」「改了 A 会影响哪些调用点」**——而这正是 GPT 设想「第三级：代码关系层」的全部价值。

### 建议

**保留数据，不作为默认扩展入口，用实际任务验证价值后再决定是否升级。**

若要升级，最小可行：
1. 补 `calls` 边（函数级调用）—— 这是图谱存在的唯一理由
2. 给 function 节点连上所属 file 节点

### 代码位置

- `lib/graph/extract/go.mjs` Go 抽取器（只抽 import）
- `lib/graph/extract/{js,php,python,java}.mjs` 同样只抽 import/extends/implements
- `lib/graph/build.mjs:64-96` `resolveEdges` 只处理 `import/extends/implements/uses`

---

## 核查 5：18 个工具 schema 哪些可压缩

### 实测

```
总字符: 9303（估算 3645 tokens）
```

| 工具 | 字符数 | 占比 |
|---|---|---|
| **kb_memory_write** | **1491** | **16.0%** |
| kb_memory_read | 800 | 8.6% |
| kb_memory_merge | 800 | 8.6% |
| kb_write_wiki | 563 | 6.1% |
| kb_search | 523 | 5.6% |
| kb_memory_conflicts | 523 | 5.6% |
| kb_write_module_yaml | 493 | 5.3% |
| kb_write_card | 489 | 5.3% |
| kb_graph_query | 482 | 4.5% |
| kb_write_index_yaml | 470 | 5.1% |
| kb_scan_project | 446 | 4.8% |
| kb_check_changes | 412 | 4.4% |
| kb_cleanup | 378 | 4.1% |
| kb_index | 348 | 3.7% |
| kb_rollback | 333 | 3.6% |
| kb_read_knowledge | 295 | 3.2% |
| kb_stats | 229 | 2.5% |
| kb_init | 209 | 2.2% |

### `kb_memory_write` 的 1491 字符里，哪些必须保留

**必须保留（安全约束 / 参数语义）：**
- `find` 必须整行唯一命中，否则整批拒绝 ← **安全约束，不能删**
- `edits` 传了就忽略 topic/conclusion ← **参数互斥语义，不能删**
- 各 `op` 的含义 ← **参数语义，不能删**

**可移走（重复描述）：**
- 「同主题已有不同结论时不再自动并存或划线…」← **工作流说明**，移到 skill 文档
- 「PROJECT.md 存项目级约定；GLOBAL.md 存用户跨项目偏好」← **存储布局说明**，移到 README
- 「可带 #sha256=<hex> 做内容级校验」的详细解释 ← 移走，只留参数说明

**预估可压缩：1491 → 约 700 字符，省 ~800 字符（约 300 tokens）**

### 结论

**可压缩空间约 1500-2000 字符（约 600-800 tokens），不到总量 20%。** 不是决定性收益，但零风险。

**GPT 的警告是对的：不能为了省 token 删掉安全约束。**

---

## 核查 6：`kb_prepare` 如何处理必需知识、预算超限、索引缺失和过期知识

### 现有数据能否支持 `required`？

**不能。** 54 张卡片中 `required` 字段 **0/54**（字段不存在）。

**需要新增字段。** 但可**先用 `category` 推导**，不改现有数据：

```js
const REQUIRED_CATEGORIES = new Set(["安全", "外部集成", "错误处理"]);
const required = REQUIRED_CATEGORIES.has(card.category);
```

### 五种 gap 状态能否实现

| gap 类型 | 能否实现 | 依据 |
|---|---|---|
| `budget_exhausted` | ✅ 能 | 预算计算后剩余的卡片 |
| `not_found` | ✅ 能 | 检索无命中 |
| `mapping_missing` | ✅ 能 | `buildSourceMap` 查不到该文件 |
| `index_unavailable` | ⚠️ 部分 | 现在 `openDb` 抛错就是抛错，未区分「不存在」和「读失败」 |
| `stale_or_unverified` | ⚠️ 部分 | `kb_check_changes` 有 `affected`，但未与单张卡片关联 |

**`mapping_missing` 会是最高频的 gap 状态**——覆盖率只有 45.7%，超过一半源码查不到知识。这个状态必须做得非常清楚，否则 agent 会以为「这个文件没有知识」而不是「系统没建立映射」。

### 索引缺失的处理

现状：

```js
// vector.js:180
try { db = openDb(dbPath); } catch (e) { return { ok: false, error: e.message }; }
```

**只返回原始错误消息，没有区分错误类型。** 需改成结构化的 `index_unavailable`。

---

## 核查 7：路径穿越的完整修复方案

### 现状（确认漏洞）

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

### 修复方案必须包含 realpath（实测证明字符串校验不够）

对照实验：

```
kbRoot: /tmp/symlink-test-xxx/wiki/knowledge/zh
target resolved: /tmp/symlink-test-xxx/wiki/knowledge/zh/link.md
字符串前缀校验: 通过（但这是误判！）
realpath: /tmp/symlink-test-xxx/secret.txt
realpath 前缀校验: 拒绝 ← 正确
读取内容: TOP SECRET     ← 说明只做字符串校验仍能读到
```

**结论：`path.resolve` + 字符串前缀校验不足以防御符号链接逃逸，必须叠加 `fs.realpath`。**

### 完整修复方案

```js
async function safeReadKnowledge(targetPath, relPath) {
  // 1. 拒绝空、绝对路径、含 NUL
  if (!relPath || typeof relPath !== "string" || relPath.includes("\0")) throw new Error("INVALID_PATH");
  if (path.isAbsolute(relPath)) throw new Error("INVALID_PATH");

  // 2. 归一化后解析
  const wikiRoot = path.resolve(getRepowikiRoot(targetPath));
  const abs = path.resolve(wikiRoot, relPath);

  // 3. 字符串前缀校验（挡 ../）
  const rel = path.relative(wikiRoot, abs);
  if (rel.startsWith("..") || path.isAbsolute(rel)) throw new Error("OUT_OF_ROOT");

  // 4. realpath 校验（挡 symlink 逃逸）—— 目标必须存在才能 realpath
  const real = await fs.realpath(abs);
  const realRoot = await fs.realpath(wikiRoot);
  const realRel = path.relative(realRoot, real);
  if (realRel.startsWith("..") || path.isAbsolute(realRel)) throw new Error("OUT_OF_ROOT");

  // 5. 只允许知识库内的文件类型
  if (!/\.(md|yaml|yml)$/i.test(real)) throw new Error("DISALLOWED_TYPE");

  return fs.readFile(real, "utf8");
}
```

### 必须补的测试用例（GPT 明确要求）

| 用例 | 期望 |
|---|---|
| `../../../../etc/passwd` | 拒绝 OUT_OF_ROOT |
| `/etc/passwd`（绝对路径） | 拒绝 INVALID_PATH |
| `..\\..\\etc\\passwd`（反斜杠） | 拒绝 OUT_OF_ROOT |
| `%2e%2e%2f%2e%2e%2fetc%2fpasswd`（URL 编码） | 拒绝（解码后再校验） |
| 指向仓库外的 symlink | 拒绝 OUT_OF_ROOT（realpath 拦截） |
| 空字符串 / NUL 字节 | 拒绝 INVALID_PATH |
| `knowledge/../../etc/passwd` | 拒绝 OUT_OF_ROOT |
| 正常 `zh/content/xxx.md` | 通过 |

---

## 核查 8：检索只读化的具体改动点

### 现状

```js
// vector.js:87-104 openDb()
db.exec("CREATE TABLE IF NOT EXISTS chunks(...)");
db.exec("DELETE FROM chunks WHERE id NOT IN (SELECT MIN(id) FROM chunks GROUP BY path)");
db.exec("CREATE UNIQUE INDEX IF NOT EXISTS idx_chunks_path_uniq ON chunks(path)");
```

**三处写操作，全部在「打开数据库」这一步。**

### 拆分方案

| 操作 | 允许写入 | 入口 |
|---|---|---|
| 索引构建/更新 | ✅ | `ensureFresh` / `kb_index` |
| 索引清理/去重/迁移 | ✅ | 新增 `kb_index_maintain` |
| `kb_search` | ❌ | `openDbReadOnly` |
| `kb_prepare` | ❌ | `openDbReadOnly` |
| `kb_stats` | ❌ | 只读查询 |

### 只读模式下的降级行为

```js
let db;
try {
  db = new DatabaseSync(dbPath, { readOnly: true });
} catch (e) {
  return { ok: false, error: { code: "index_unavailable", message: "索引不存在或无法读取", detail: e.message } };
}
try { db.prepare("SELECT COUNT(*) FROM chunks").get(); }
catch (e) {
  return { ok: false, error: { code: "index_schema_mismatch", message: "索引结构不匹配，请运行 kb_index 重建" } };
}
```

---

## 核查 9：`node:sqlite` 只读模式实测（原遗留项 1，已确认）

### 实测结果

```js
// readOnly: true（驼峰）
new DatabaseSync(db, { readOnly: true })  → 打开成功
  写入被拒: attempt to write a readonly database   ← 生效

// readonly: true（全小写）
new DatabaseSync(db, { readonly: true })  → 打开成功
  写入: 竟然成功                                    ← 静默失效！
```

**这是一个高危细节：选项名拼错不会报错，会静默退化为可写模式。**

### 影响

如果实现时写成 `readonly`（全小写），所有「只读检索」看起来都正常工作，**但实际上仍在以可写方式打开数据库**——只读部署照样失败，且没有任何报错提示。

### 建议

1. 统一封装 `openDbReadOnly()`，选项名硬编码为 `readOnly: true`
2. **加一个自检单测**：用 `readOnly: true` 打开后尝试写，必须抛错；如果没抛错，测试失败
3. 这条测试要进 CI，防止将来有人「优化」时改回小写

---

## 核查遗留项（需要进一步确认）

| # | 事项 | 原因 |
|---|---|---|
| ~~1~~ | ~~`DatabaseSync` 是否支持 `readOnly`~~ | ✅ **已确认**：支持 `readOnly: true`（驼峰），但 `readonly` 小写会**静默失效**，见核查 9 |
| 2 | `required` 知识被预算排除时，是「突破预算」还是「返回错误」 | 产品决策：安全优先还是预算优先 |
| 3 | 多语言卡片（zh/en 并存）时 `kb_prepare` 如何处理 | 现有数据只有 zh，未验证 en 场景 |
| 4 | `category` → `priority` 映射表是否适用于其他项目 | 只在 yiqi-panel 验证过 |

---

## 结论

### GPT 的判断哪些被证实

| GPT 的判断 | 核查结果 |
|---|---|
| `buildSourceMap` 准确但可能不完整 | ✅ **证实**：准确率 100%，覆盖率仅 45.7% |
| `depends_on` 扇出值得怀疑 | ⚠️ **部分证实**：方向对，耦合强度未区分 |
| `_index.yaml` 字段可能不够用 | ❌ **证伪**：54/54 字段 100% 完整，够用 |
| `graph.db` 可能只是 import 关系 | ✅ **证实且更严重**：273 条边零调用关系，830 个函数节点是死节点 |
| schema 精简要小心删掉安全约束 | ✅ **证实**：可压缩约 20%，`find` 唯一性等约束必须保留 |
| 路径穿越要防 symlink | ✅ **证实**：实测字符串前缀校验会被绕过 |
| 检索不应依赖写权限 | ✅ **证实**：3 处写操作在 `openDb` 里 |

### 对第一轮文档的修正

1. **「分离后召回反而更高」→ 改为**：分离可消除两类结果互相挤占，提高各自结果可用性；**整体召回率仍需真实任务验证**。
2. **「只是接线」→ 改为**：**不需要推翻现有系统，但需要一次中等规模的检索与供给链路改造。**
3. **路径穿越从「顺带发现」→ 提升为 P0 安全漏洞。**
4. **检索只读化从「P2」→ 提升为 P0。**

### 建议的下一步

按 GPT 第十节：**先形成本核查任务书（已完成），再决定实施方案。**

实施前仍需确认 4 个遗留项，其中第 1 项（`DatabaseSync` 只读支持）可直接查 Node 文档确认。

---

*本文所有数字均为本机实测。临时脚本已删除。未修改任何代码。*