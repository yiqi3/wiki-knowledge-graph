# 改进清单（Roadmap）—— 后续开发的关键依据

> 持续维护。每条目的格式：**现状/问题 → 方案 → 状态**。
> 新增发现（代码核验）以 📌 标记；标注「✅ 已修」的表示代码已落地并验证，状态列为 `done` 的可从清单撤下或留档。

## 优先级 🔴 高

### 1. 变更 → 知识产物无反向映射（图谱/知识库「越堆越臭」的根因之一）
- **现状/问题**：`kb_check_changes` 只返回「哪些源码文件变了」，没有任何机制告诉 agent「哪张卡片、哪个 wiki 页、哪个图谱节点受影响」。卡片声明的 `source_files` 从未建立反向索引。agent 找不到修改点时倾向**新写一张**而非更新旧的 → 知识库无限堆叠，最终只能删库重建（用户实际踩坑：越堆越多、找不到真正的修改点、只能重新新建图谱）。
- **方案**：为卡片/页面建立 `source_files → 知识产物` 反向映射（写入时自动登记，或按页面 `<cite>` 引用 + 卡片 front matter 解析），`kb_check_changes` 返回变更文件时附带「受影响产物清单」。
- **状态**：✅ 本批已修（2026-09-15 二次评审）——`kb_check_changes` 现返回 `affected`（变更源码 → 受影响卡片/页面），解析来源：卡片 front matter `source_files` + wiki 页面 `<cite>` 的 `file://` 引用；纯文件名/相对路径双向匹配；同一变更命中多产物自动合并。

### 2. 快照 scope 污染（真 bug，导致全量误报）
- **现状/问题**：`index.js kb_check_changes` 带 `scope` 时 `buildSnapshot` 只收集 scope 内文件，但**写快照时整体覆盖**基线。上次只查 `src/**` → 基线被覆盖成子集 → 下次全量查时其余文件全被报 `added` → agent 误判全库变更 → 全量重生成、堆叠。
- **方案**：基线始终全量保存；`scope` 只做「检测结果过滤」的视角，不参与快照写入。
- **状态**：✅ 本批已修（2026-09-15 二次评审）

### 3. 快照无 hash，mtime 判断脆弱
- **现状/问题**：快照只存 `{size, mtime}`（`index.js:79`），函数名叫 `hashFile` 却从不存 hash，README「hash/mtime 比对」名不副实。`git checkout`/克隆/批量 touch 整体改 mtime → 全仓误报 changed；内容变了但 mtime/size 未变（如回滚）→ 漏报。
- **方案**：快照改为存内容 hash（首轮全量 hash，之后走 mtime 粗筛 + hash 复核），或直接依赖 git diff 兜底。
- **状态**：✅ 本批已修（2026-09-15 二次评审）——快照含 `{size, mtime, hash}`：首轮建基线全量算 hash；检测时 mtime/size 变化 → 无条件重算 hash 复核（hash 相同 = touch/checkout 抖动不误报，hash 不同 = 真变更），等长修改（size 不变）也能捕获；旧快照无 hash 时平滑迁移（检测后自动补 hash 落盘）。

### 4. 记忆：topic 无归并 / 无淘汰 / 无冲突（「项目记忆打架、冗余」根因）
- **现状/问题**：`kb_memory_write` 按**精确标题** `^## topic` 去重替换；同义异写（「配置系统」vs「配置模块」vs「config 系统」）各写一节，永远合并不了。结论只增不删：旧结论「用 X」与新结论「改用 Y」并存，读记忆时互相矛盾（打架）。
- **方案**：① topic 归一化（简繁/中英/标点）后再去重；② 写入时对同主题做**结论冲突检测**（jieba/关键词重叠时提示覆盖或并存标注）；③ 记忆条目带时间戳，超期/被新结论覆盖的旧条目标记 deprecated。
- **状态**：✅ 本批已修（2026-09-15 二次评审）——① topic 归一化（全角→半角/去空白标点/小写）自动归并同义异写；② 结论冲突检测（CJK 二元组 + ASCII 整词重叠率 < 35%）时旧结论**划线废弃保留痕迹**并返回警告，相近结论直接替换（废弃行下次更新自动清理，文件不膨胀）；③ 每条结论带更新时间戳；PROJECT/GLOBAL 同规则。

### 5. 可视化浏览 UI
- **现状/问题**：只有 `kb_graph_query` API，人类用户看不到「图」。
- **方案**：轻量 Web 页读 `wiki/` 渲染 Wiki 文档 + 图谱可视化（节点=模块/类，边=import/extends/uses）。
- **状态**：✅ 本批已修（2026-09-15 二次评审）——新增 `wiki-web.js`（零框架内联 HTML/CSS/JS）：`GET /` 渲染统计摘要 + SVG 图谱（按 kind 同心圆布局、边按类型着色、点击显示 file/line/kind 与关联）+ 文件列表三列；`index.js` 挂载（WIKI_WEB_TARGET 指定展示仓库，缺省启动目录）；用「取出原 request 监听器 + 分派器」方案保证 MCP endpoint 行为完全不变（async 监听器 await 让位会触发 ERR_HTTP_HEADERS_SENT，已规避）。

### 6. 语义检索升级
- **现状/问题**：`vector.js` 是「CJK 二元组 + TF-IDF」不是真 embedding：搜「登录」匹配不到「认证」，同义词/口语/跨语言基本失效。
- **方案**：接入本地 embedding（bge-small-zh 等）或 API 替代哈希向量。
- **状态**：🟡 骨架已落地、真模型待接入（2026-09-15 二次评审）——新增 `embedding.js` 可插拔接口：`getEmbedder()` 按 onnxruntime-node（`WIKI_EMBED_MODEL`）→ transformers.js → OpenAI 兼容 API（`WIKI_EMBED_API_KEY/URL/MODEL`）顺序探测，动态 import + 容错 + 进程级缓存；`vector.js` 的 `ensureFresh/search` 返回附带 `embedding` 状态字段（纯附加、向后兼容）。本机无任何可用模型/API → 当前走降级路径（哈希向量检索零回归）；接真 embedding 后需给 chunks 加向量列 + 改打分逻辑（注意旧库平滑迁移）。

## 优先级 🟡 中

### 7. 知识清理机制
- **现状/问题**：`kb_check_changes` 已检测 removed 文件，但没有「删源码 → 自动清理对应卡片/页面/图谱节点」的流程，知识库会发霉。
- **方案**：removed 检测后给出待清理产物清单（配合 #1 反向映射），提示删除/归档。
- **状态**：✅ 本批已修（2026-09-15 二次评审）——新增 `kb_cleanup`：扫描产物引用（卡片 `source_files` / 页面 `<cite>`），识别「引用源码已全部不存在」的空壳；`dryRun` 默认仅返回清单，`dryRun=false` 归档到 `wiki/.meta/trash/<日期>/`（可恢复，不硬删）并刷新索引。与 #1 反向映射衔接：`affected.removed` 定位 + `kb_cleanup` 清理。

### 8. 版本回滚
- **现状/问题**：快照（hash/mtime 比对）无内容历史。
- **方案**：写入前备份或依赖 git 管理 `wiki/`。
- **状态**：✅ 本批已修（2026-09-15 二次评审）——所有 `kb_write_*` 写入前自动备份上一版（每文件 1 份 `.bak`，扩展名不参与扫描/索引）；新增 `kb_rollback`：无参列出备份清单，传 `relPath` 从 `.bak` 恢复（恢复前版本再次备份，可连续回滚）。

### 9. 行号粒度
- **现状/问题**：`kb_search` 返回 path/kind/score 无行号；图谱节点有 `line` 但邻居查询不返回。
- **方案**：chunk 索引存起始行号；`kb_graph_query` 邻居补 `line`。卡片模板已加「关键位置」列（规则层已补）。
- **状态**：图谱禁邻 line ✅ 已修（2026-09-15）；`kb_search` 行号 pending

### 10. GLOBAL.md 多项目共享无命名空间（跨项目记忆打架的另一半）
- **现状/问题**：`scope=global` 已集中写 `/root/wiki-memory/GLOBAL.md`（✅ 已落地，路径可 `WIKI_MEMORY_DIR` 覆盖），但所有项目共用一份、无项目命名空间：项目 A 写「前端用 Vue」、项目 B 写「前端用 React」互相覆盖/污染。
- **方案**：GLOBAL.md 条目加 `项目:` 字段或按需分区（通用偏好 / 项目专属），检索时项目专属部分仅对对应项目可见。
- **状态**：✅ 本批已修（2026-09-15 二次评审）——GLOBAL.md 条目支持 `- **项目**：<name>` 子条目命名空间：同主题按项目**并存不覆盖**（同项目更新沿用冲突划线废弃，异项目新增并存）；旧格式无项目行条目视为通用偏好（project="*"，通用保留 + 项目条目新增）；未传 `project` 默认仓库目录名；检索时返回原文含项目标注（向量文件级无法按条目过滤，GLOBAL 权重已压至 ×0.2 兜底）。另修 `kb_stats` 在 GLOBAL.md 缺失时的 ENOENT 崩溃（`secCount` 改 async/await 捕获 reject）。

### 11. 索引一致性与增量纪律
- **现状/问题**：`kb_check_changes` 快照（`wiki/.meta/`）与向量索引 mtime（`chunks.mtime`）各自独立维护，可能互相不一致（快照说没变、索引说变了，反之亦然）→「检查无变更但知识库过期」。
- **方案**：单一变更检测源（快照），向量/图谱刷新以快照结果为准；或快照与索引共用同一 mtime 记录。
- **状态**：✅ 本批已修（2026-09-15 二次评审）——`kb_check_changes` 检测到 diff（changed/removed 非空）时自动触发索引刷新（`pipeline.refresh` 限频合并防抖），返回新增 `indexSynced` 字段（首轮/无变更=false，有变更=true，失败提示 `kb_index` 全量重建兜底）；快照（hash/mtime 复核）为唯一变更检测源，向量/图谱刷新以检测结果为准。

## 优先级 🟢 低

### 12. 统计视图
- **现状/问题**：无知识库规模/模块覆盖率/未覆盖源码统计入口。
- **方案**：加 `kb_stats`。
- **状态**：✅ 本批已修（2026-09-15 二次评审）——新增 `kb_stats`：返回知识库规模（页面/卡片/记忆条数）、索引状态（向量 chunks、图谱节点/边）、源码覆盖率（被知识产物引用的源码比例，暴露「未覆盖源码」）。

### 13. 性能边界
- **现状/问题**：`vector.search` 全表读入内存打分，大仓库慢；`graph.buildGraph` 全量重建 O(全仓)。
- **方案**：向量分片/预计算 IDF/倒排索引；图谱按变更文件局部更新或维护增量。
- **状态**：✅ 本批已修（2026-09-15 二次评审）——`vector.search` 词项预筛：第一遍全库统计 df（idf 全局语义不变）+ 按「与查询共享 ≥1 词项」筛候选，第二遍仅对候选算余弦（无共同词项内积必为 0、原就不可能进 top-K，故 top-K 严格不变；10 组新旧算法对照逐条一致）；`graph.buildGraph` 无变更不重建（snap 表 rel/mtime 比对，全量重建后重写快照），实测 2182ms → 22.9ms（约 95 倍）。剩余边界：停用词查询退化全量打分（正确性不变）；graph 无变更判定走 mtime 粒度，极端漏判由快照 hash 复核兜底。

## 已落地（2026-09-15 二次评审）

1. **记忆检索权重分层**（仅影响记忆）— PROJECT.md（项目记忆）×3 最高、GLOBAL.md（全局记忆）×0.2 最低，wiki/源码 ×1 中性；`vector.js` `search` 打分时按文件名加权。项目结论优先命中、跨项目偏好只兜底，缓解「多项目内容打架挤占结果」。
2. **全局记忆入索引** — GLOBAL.md（仓库外 `/root/wiki-memory`，可 `WIKI_MEMORY_DIR` 覆盖）此前**根本不在向量索引里**，`kb_search scope=memory` 搜不到；现与 `index.js` 的 `kb_memory_read/write` 同源、统一入索引。
3. **修复 memory 双索引** — `add("wiki")` 递归已含 `wiki/memory`，原实现把 PROJECT.md 索引两份（kind=wiki + kind=memory）；现 wiki 扫描排除 `memory/index/.meta`，记忆只经独立入口索引一份。
4. **修复 wiki/source 双索引** — `vector.js` `IGNORE` 只有 `wiki/index`、`wiki/memory` 漏了 `wiki` 本身，导致 `add(".")` 扫源码时把 `wiki/zh/content/**` 又收一遍（kind=source 重复）；`IGNORE` 补 `"wiki"`。
5. **修复 `kb_search` scope=wiki/knowledge 失效** — 原 kind 映射只认识 memory/source，wiki/knowledge 落为 null 实际搜全库；现 wiki/knowledge 归 `kind=wiki`（卡片位于 `wiki/knowledge/**`，索引上同属 wiki）。
6. **修复 `kb_check_changes` 快照 scope 污染** — 基线始终全量保存，scope 仅过滤检测结果，不再污染基线（见 🔴 #2）。
7. **修复图谱邻居查询丢行号** — `queryGraph` 邻居链接补 `line`（见 🟡 #9）。
8. **修复 `chunks.path` 无唯一约束导致的重复入索引** — `INSERT OR REPLACE` 需唯一键才幂等，否则同一文件被插多行（实测 `kb_index` 双 force 产生同 path 双份）。现开库时清理历史重复并建 `UNIQUE INDEX`；同时 `kb_index` 改为按 scope 精确控制、各自只执行一次。
9. **修复图谱顺序依赖 bug** — `buildGraph` 原为单遍处理，跨文件引用（`extends/implements/uses`）依赖 fast-glob 返回顺序：目标类文件靠后时 `findNodeId` 找不到、边被静默丢弃（实测 `App extends Support` 缺边）。现改为**两遍处理**：先注册全部节点，再解析关系。
10. 行号对策：卡片模板加「关键位置（函数/行号）」列；规则写明「图谱是索引，源码是事实」，追问行号用 grep/read 定位
11. 主动使用模式：对话中按需检索 + 知识库自生长（没有就创建、缺了就拓展）+ 增量纪律
12. 技能拆分：638 行 → 总纲 67 行 + guides/ 5 份

## 验证记录（2026-09-15 二次评审）

端到端验证：真实启动 HTTP MCP 服务（`WIKI_MCP_PORT` + `WIKI_MEMORY_DIR`），临时测试项目 `/tmp/wkg-mem-test` + `/tmp/wkg-global`（测试后已删除）。

| 验证点 | 结果 |
|---|---|
| 首次建立基线（源码 3 个文件） | ✅ `first=true, indexed=3` |
| `scope=src/**` 只报新文件 | ✅ `added=[src/new.js]` |
| scope 检测后再全量查：只报第二个新文件（基线未污染） | ✅ `total=1, added=[src/another.js]` |
| `scope=wiki` 无重复且仅 wiki 文档 | ✅ 单条 `概述.md` |
| 记忆权重排序 + 单条索引 | ✅ PROJECT 0.858 第一、GLOBAL 0.085 最后，各一条（约 10:1） |
| 图谱邻居含 `extends` 边且带 `line` 字段 | ✅ `App extends Support` 正常出边 |
| 反向映射：改 `config.js` 命中卡片(source_files)+页面(cite) | ✅ 两种引用来源均命中并合并 |
| 反向映射：改/删 `auth.js` 命中卡片 | ✅ changed 与 removed 均附带受影响产物 |
| 反向映射：无关文件变更不误报 | ✅ `affected` 为空 |
| 快照 hash：touch 文件不误报（mtime 抖动排除） | ✅ `total=0` |
| 快照 hash：等长改内容（size 不变）捕获 | ✅ `changed=[src/config.js]` |
| 快照 hash：旧格式快照平滑迁移并自动补 hash | ✅ 报变更 + `hash` 落盘 |
| 快照 hash：迁移后 touch 不误报 | ✅ 复核生效 |
| 记忆：结论冲突 → 划线废弃 + 警告 | ✅ 旧「YAML」vs 新「k8s ConfigMap」判定冲突 |
| 记忆：同义异写（「配置 系统！」vs「配置系统」）归并单节 | ✅ `sections=1` |
| 记忆：相近结论直接替换、废弃行清理 | ✅ 无残留 |
| 记忆：PROJECT/GLOBAL 均带时间戳 | ✅ |
| GLOBAL：多项目同主题并存不覆盖（Vue/React） | ✅ 两个子条目 |
| GLOBAL：同项目更新替换 + 冲突划线废弃 | ✅ |
| 索引联动：变更检测后 indexSynced=true | ✅ |
| 性能：新旧算法 10 组查询逐条一致 | ✅ 0 差异 |
| 性能：图谱无变更 2182ms → 22.9ms | ✅ 约 95 倍 |
| Web UI：GET / 200 含图谱 JSON + 统计 + 列表 | ✅ 9787 bytes |
| 合并回归：kb_index/kb_search/记忆/统计/联动/UI | ✅ 8 项全绿 |

## 已落地（2026-10-10）

1. **记忆精确修改通道（`kb_memory_write` 的 `edits`）** — 此前记忆写入是「把整份文件内容在内存里重新生成，再整体写回」：文件越长越容易连累无关主题，且记忆落盘走裸 `fs.writeFile`（连 wiki 页面用的 `.bak` 都没有）。现新增 `memory-edit.js` 精确行编辑引擎：像改文档一样只动命中的整行（`replace` / `delete` / `insertBefore` / `insertAfter` / `append`），**未命中的内容逐字节不动**；闸门是「`find` 必须与文件里该行完全一致且全文唯一命中」——命中 0 行（`NOT_FOUND`，返回相似候选行）或 ≥2 行（`AMBIGUOUS`，返回命中行号）一律**整批拒绝、不落盘、不猜不模糊匹配**；任一 op 失败则整批回滚。落盘统一为**原子写**（临时文件 → `rename`）+ 写前 `.bak`，并返回「改了/删了/加了哪几行」的变更清单供人审。
2. **冲突处理从「划线墓碑」改为「语义整合」** — 新旧结论冲突时，由调用方（AI）读新旧后自己判断：旧内容里仍成立的留下、被推翻的删掉，一条 `edits` 给全、一遍过；不再依赖机械的 `- **已废弃**：~~…~~` 墓碑（旧实现只能留一代痕迹，且墓碑文本仍留在文件里参与检索打分）。老通道（`topic` + `conclusion` + 划线废弃）保留向后兼容，并同样改走原子写 + `.bak`。

## 验证记录（2026-10-10）

引擎单测 19 项 + stdio MCP 端到端 9 项全绿（临时目录 `/tmp/mem-edit-probe`、`/tmp/mem-tool-probe`，测后即删；测试脚本已删除）。

| 验证点 | 结果 |
|---|---|
| 精确改行：只动命中行，其它主题段落逐字节一致 | ✅ |
| 大文件（5000 行）改 1 行：改前区段 sha256 一致、行数不变 | ✅ 前方 88897 字节哈希一致 |
| `find` 找不到 → `NOT_FOUND` + 候选行，文件零改动 | ✅ |
| `find` 命中多行 → `AMBIGUOUS` + 行号列表，文件零改动 | ✅ |
| 批量中途失败（第 2 个 op 找不到）→ 整批不落盘 | ✅ |
| 写前生成 `.bak`（等于旧版）且无 `.tmp-*` 残留 | ✅ |
| 非法输入（空数组 / 非法 op / 缺 find / 缺 text）全部拒绝 | ✅ NO_OPS / BAD_OP / NO_FIND / EMPTY_TEXT |
| 文件存在但读不出来（EISDIR）→ `READ_FAILED` 中止，未被当成空文件覆盖 | ✅ 目标仍是目录 |
| 工具 schema 暴露 `edits`，`required` 仅 `targetPath` | ✅ |
| 端到端：一次 `edits` 完成「留有用的 + 删没用的」整合 | ✅ |
| 老通道（topic+conclusion）仍可用且落 `.bak` | ✅ |