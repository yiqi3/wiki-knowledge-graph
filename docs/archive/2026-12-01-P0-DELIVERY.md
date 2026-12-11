# P0 整改交付报告

> 日期：2026-12-01
> 范围：仅 P0（安全 + 检索可靠性 + 规则 + schema）。**P1 未开始**，按任务书要求先提交设计再实施。
> 基线：`0711a00`　交付：`7cabee9`（4 个独立提交）

---

## 一、总览

| 阶段 | 事项 | 状态 | 提交 |
|---|---|---|---|
| P0-A | 修复路径穿越漏洞 | ✅ 完成 | `e0c328e` |
| P0-B | 检索只读化 | ✅ 完成 | `1741e9a` |
| P0-C | 项目级 AGENTS.md | ✅ 完成 | `2634e76` |
| P0-D | 精简工具 Schema | ✅ 完成 | `7cabee9` |

**测试：44 项全绿（原有 25 + 新增 19）。工作区干净。MCP 服务 9112 正常响应。**

---

## 二、P0-A：路径穿越漏洞

### 问题（已实测复现）

`kb_read_knowledge` 旧实现：

```js
const safe = relPath.replace(/^\/+/, "");
const filePath = safe.startsWith("knowledge/") ? path.join(getKnowledgeDir(targetPath), ...) : path.join(getRepowikiRoot(targetPath), safe);
const content = await fs.readFile(filePath, "utf8");
```

只去掉前导 `/` 就拼接，实测 `"../../../../etc/passwd"` → **成功读取 /etc/passwd，返回 1943 bytes**。

### 修复：`lib/safe-path.mjs`（114 行，五层校验）

| 层 | 校验 | 挡住什么 |
|---|---|---|
| 1 | 非空字符串、无 NUL、非绝对路径 | 空值、`\0` 截断、`/etc/passwd` |
| 2 | `path.resolve` 解析 | — |
| 3 | `path.relative` 不以 `..` 开头 | `../../` 穿越 |
| 4 | **`fs.realpath` 后重复第 3 层** | **符号链接逃逸** |
| 5 | 扩展名白名单 `.md/.markdown/.yaml/.yml` | 读配置/密钥/二进制 |

**第 4 层是实测得出的，不是理论推断。** 对照实验：

```
kbRoot: /tmp/symlink-test-xxx/wiki/knowledge/zh
target resolved: /tmp/symlink-test-xxx/wiki/knowledge/zh/link.md
字符串前缀校验: 通过（但这是误判！）
realpath: /tmp/symlink-test-xxx/secret.txt
realpath 前缀校验: 拒绝 ← 正确
读取内容: TOP SECRET     ← 说明只做字符串校验仍能读到
```

### 设计决定

统一以 `wiki/` 为安全根（`knowledge/` 与 `zh|en/content/` 都在其下）。旧实现「按前缀选两个根」，
任一分支漏校验就破防；单根更容易验证。

**关于 URL 解码**：MCP 参数是 JSON 字段，调用链上没有解码步骤，因此**刻意不做 `decodeURIComponent`**——
对普通文件路径解码反而会把合法文件名 `%2e` 错误变成 `..`。代码注释里写明了这个取舍。

### 测试：`test/safe-path.test.mjs` 13 项

覆盖：正常读取 / 嵌套目录 / `../../../../etc/passwd` / `knowledge/../../` / 绝对路径 /
反斜杠 / 空字符串 / 非字符串（null/undefined/123/{}/[]） / NUL 字节 / **symlink 逃逸** /
`.txt` 类型拒绝 / 不存在 / 根目录不存在。

### 端到端验证

```
"../../../../etc/passwd"       -> 读取知识失败[OUT_OF_ROOT]: 路径超出知识库根目录
"/etc/passwd"                  -> 读取知识失败[INVALID_PATH]: 只接受相对路径，不接受绝对路径
"knowledge/../../etc/passwd"   -> 读取知识失败[OUT_OF_ROOT]: 路径超出知识库根目录
""                             -> 读取知识失败[INVALID_PATH]: 路径不能为空
"zh/content/nope.md"           -> 读取知识失败[NOT_FOUND]: 文件不存在
正常文档                        -> OK, 2489 bytes
```

---

## 三、P0-B：检索只读化

### 问题

`openDb` 在「打开数据库」这一步执行了三条写语句，`search` 也走它 → **检索即写库**。
无写权限环境实测返回 `{"ok":false,"error":"attempt to write a readonly database"}`，检索全废而非降级。

### 修复：按用途拆分打开方式

| 函数 | 谁用 | 允许写 |
|---|---|---|
| `openDbForWrite` | `ensureFresh`（索引维护） | ✅ 建表/去重/建唯一索引保留 |
| `openDbReadOnly` | `search`、`kb_stats` | ❌ 绝不执行任何 DDL/DML |

结构化错误：`index_unavailable` / `index_permission_denied` / `index_schema_mismatch`，
让上层给出「建索引 / 修权限 / 重建索引」的具体指引，而不是甩原始 SQLite 报错。

### ⚠ 关键细节：`readOnly` 必须驼峰

实测：

```
new DatabaseSync(db, { readOnly: true })   → 打开成功，写入被拒（正确生效）
new DatabaseSync(db, { readonly: true })   → 打开成功，写入竟然成功（静默失效！）
```

**选项名拼错不报错、静默退化为可写。** 如果写成小写，所有「只读检索」看起来正常，
实际仍在写库——只读部署照样挂，且无任何报错。

`test/readonly.test.mjs` 用「只读打开后写入必须抛错」把这条钉死，防止将来被「优化」改回去。

### 顺带按职责拆分 `vector.js`（288 → 184 行）

| 文件 | 行数 | 职责 |
|---|---|---|
| `lib/vector-text.mjs` | 36 | 分词与词频（纯函数） |
| `lib/vector-collect.mjs` | 78 | 扫哪些文件进索引（含敏感文件黑名单） |
| `lib/vector-db.mjs` | 94 | 两种打开方式与错误归类 |
| `vector.js` | 184 | 索引维护 + 检索打分两条流程 |

### 测试：`test/readonly.test.mjs` 6 项

覆盖：只读写入必须失败（钉死拼写） / 查询前后文件 hash 不变 / 索引不存在 / 路径是目录 /
空库结构不匹配 / 写路径未被破坏。

### 只读环境实测

```
chmod 444 index.db 后检索结果:
{"ok":true,"total":43,"hits":[{"path":"wiki/memory/PROJECT.md",...}]}
```

**不再报 readonly 错误，正常降级查询。**

---

## 四、P0-C：项目级 AGENTS.md

此前本仓库**没有**项目级规则文件（`ls AGENTS.md` 报不存在），只有全局 `~/.dsh/AGENTS.md`（91 行），
而全局规则里没有任何「什么任务该先调知识检索」的约束。

新增 `AGENTS.md`，**70 行**（非空 52 行），不含任何卡片正文。

9 条要求逐条落地：

| # | 要求 | 落地位置 |
|---|---|---|
| 1 | 存在 Repo Wiki 知识库 | §1 |
| 2 | 简单问题不强制检索 | §2.1 |
| 3 | 复杂任务优先 kb_prepare（待 P1） | §2.2，明确写「尚未实现，当前用 kb_search」 |
| 4 | 已知文件用源码↔知识映射 | §2.3，指向 `kb_check_changes` 的 `affected` |
| 5 | 安全/外部集成/错误处理查约定 | §2.4 |
| 6 | 检索无结果 ≠ 不存在 | §2.5，给出三态处理 |
| 7 | gap 不得假装掌握 | §2.6 |
| 8 | 源码是事实，冲突要报告 | §2.8 |
| 9 | 不跳过必需知识 | §2.7 |

另外写入了**本仓库知识库真实状态**（0 页 0 卡片仅 4 条记忆），避免 AI 误以为有大量知识可查。
并明确声明：**AGENTS.md 是否自动生效取决于客户端支持**。

---

## 五、P0-D：工具 Schema 精简

### 字符数对比

| | 修改前 | 修改后 | 变化 |
|---|---|---|---|
| 总字符 | 9303 | **7486** | **-1817（-19.5%）** |
| 估算 tokens | 3645 | **2936** | **-709** |

逐工具对比：

| 工具 | before | after | 省 |
|---|---|---|---|
| kb_memory_write | 1491 | 1169 | -322 |
| kb_memory_read | 800 | 520 | -280 |
| kb_memory_merge | 800 | 695 | -105 |
| kb_write_wiki | 563 | 485 | -78 |
| kb_search | 523 | 418 | -105 |
| kb_memory_conflicts | 523 | 380 | -143 |
| kb_write_module_yaml | 493 | 420 | -73 |
| kb_write_card | 489 | 421 | -68 |
| kb_graph_query | 482 | 417 | -65 |
| kb_write_index_yaml | 470 | 419 | -51 |
| kb_scan_project | 446 | 376 | -70 |
| kb_check_changes | 412 | 310 | -102 |
| kb_cleanup | 378 | 262 | -116 |
| kb_index | 348 | 280 | -68 |
| kb_rollback | 333 | 265 | -68 |
| kb_read_knowledge | 295 | 256 | -39 |
| kb_stats | 229 | 184 | -45 |
| kb_init | 209 | 190 | -19 |

### 删了什么（工作流说明，不是参数语义）

- `kb_memory_write`：NEEDS_REVIEW 完整流程描述、`PROJECT.md`/`GLOBAL.md` 存放位置说明、
  `#sha256` 校验的详细解释 → 压缩为一句话
- `kb_search`：实现细节「（本地 CJK 二元组哈希向量 + TF-IDF 余弦）」
- `kb_memory_conflicts`：判定逻辑的长段解释

### 保留了什么（一个都没删）

| 约束 | 状态 |
|---|---|
| `find` 必须整行唯一命中，否则整批拒绝 | ✅ 保留 |
| 命中 0 行或 ≥2 行整批拒绝并返回候选行 | ✅ 保留 |
| `edits` 传了就忽略 `topic/conclusion` | ✅ 保留 |
| 各 `op` 的含义 | ✅ 保留 |
| 所有 `inputSchema` 结构 / `required` / 枚举值 | ✅ **完全未改** |

### 顺带拆分（原 253 行超 240 死线）

| 文件 | 行数 | 内容 |
|---|---|---|
| `schema-project.mjs` | 88 | 工程类（扫描/变更检测/知识库写入） |
| `schema-memory.mjs` | 87 | 记忆类（分层读/写入/合并/冲突） |
| `schema-search.mjs` | 92 | 检索与维护（读知识/检索/索引/统计/图谱） |
| `schema.mjs` | 14 | 只做汇总导出 |

18 个工具的声明内容与**顺序完全不变**，仅文件归属变化。

---

## 六、未解决 / 需要决策

### 1. 两个既有的超死线文件（本轮未引入，也未修复）

```
[超死线] 423 行  wiki-web.js
[超标]   207 行  memory-edit.js
```

已确认这两个文件本轮**未被改动**（`git diff HEAD` 为空）。它们是既有技术债，
与 P0 无关。建议单独一轮处理，不要混进整改提交。

### 2. P1 的四个待确认项（来自 R2 核查）

| # | 事项 | 状态 |
|---|---|---|
| 1 | `required` 知识被预算排除时的行为 | 任务书已定：**返回阻断状态，不突破预算** |
| 2 | 多语言（zh/en 并存）处理 | 现有数据只有 zh，需在设计阶段定义 |
| 3 | `category → priority` 映射的跨项目适用性 | 只在 yiqi-panel 验证过 |
| 4 | `depends_on` 耦合强度标记 | 向后兼容的可选字段，非必做 |

### 3. 未做（按任务书要求推迟）

- P1 三级上下文供给架构（`kb_prepare`）—— 需先提交设计
- P2 源码函数级切块
- P3 图谱升级（当前 273 条边零 calls，830 个函数节点是死节点）
- Embedding（任务书明确：不急着做）

---

## 七、回滚方法

```bash
# 回滚单个阶段
git revert e0c328e   # P0-A 路径穿越
git revert 1741e9a   # P0-B 只读化
git revert 2634e76   # P0-C AGENTS.md
git revert 7cabee9   # P0-D schema

# 全部回滚到基线
git reset --hard 0711a00
```

四个提交相互独立，可单独回滚。**注意**：P0-D 的 schema 拆分改了文件归属，
回滚时 `lib/tools/schema-{project,memory,search}.mjs` 需一并删除。

---

## 八、验收对照

| 任务书要求 | 结果 |
|---|---|
| 所有仓库外路径均被拒绝 | ✅ 13 项测试覆盖 |
| 符号链接不能绕过校验 | ✅ realpath 层实测拦截 |
| 正常知识文档仍可读取 | ✅ 端到端 2489 bytes |
| 错误返回明确的结构化错误码 | ✅ INVALID_PATH / OUT_OF_ROOT / DISALLOWED_TYPE / NOT_FOUND |
| 增加自动化回归测试 | ✅ 13 项 |
| 只读环境下 kb_search 可正常查询 | ✅ chmod 444 后 43 条命中 |
| 查询前后数据库文件不发生修改 | ✅ hash 比对测试 |
| 检索不会自动建表/删记录/建索引 | ✅ openDbReadOnly 无任何 DDL/DML |
| 缺失索引时明确提示维护操作 | ✅ index_unavailable |
| 只读模式自检测试通过 | ✅ 6 项，含「写入必须抛错」 |
| Schema 精简保留安全约束 | ✅ find 唯一性、edits 互斥全部保留 |
| 提供修改前后字符数对比 | ✅ 见第五节 |
| 每个阶段独立提交 | ✅ 4 个提交 |
| 实际测试证据 | ✅ 44 项全绿，非「已完成」式报告 |

---

*本报告所有数字均为本机实测。临时脚本已删除。工作区干净。*
