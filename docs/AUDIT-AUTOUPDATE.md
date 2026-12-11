# 自动更新现状审计 + 机制设计（任务书第一章 + 6.1）

> **状态标记（2026-12-12 文档清点）**：本文是 2026-12-01 的历史审计留档，文中列出的 P0/G-A/G-B 缺口**均已修复并落地**（现行实现见 `lib/tools/changes.mjs`，该文件已从 `lib/tools/project.mjs` 拆出，文中行号因此失效）。仍被 `lib/move-detect.mjs`、`bin/git-hook.mjs` 引用，**路径不要改**。另：本文正文引用的 `docs/P1-DELIVERY.md` 已移到 `docs/archive/2026-12-01-P1-DELIVERY.md`（内容未改）。现状见 `docs/README.md`。

> 本阶段只做审计与设计，**不含任何实现代码**。
> 所有「现状」结论均标注代码位置（文件:行号），未经实测的推断会显式标「推断」。
> 审计基线：HEAD `1d009f0` + 工作区未提交的 P0 修复（`lib/tools/context.mjs`、`lib/tools/project.mjs`、`test/check-changes-consistency.test.mjs`），163 测试全绿，服务 PID 474（单进程长驻，RSS 221MB）。
>
> **本文档已按 P0 修复后的状态更新（第 2 版）**，修订说明见 §9。

---

## 1. 执行摘要

### 1.1 一句话结论

**现有能力够支撑「变更感知」，不够支撑「知识影响分析」；推荐方案是「Agent 主动调用为主 + kb_prepare 兜底提示 + git 仅用于 rename 配对」，明确否决 watcher 与定时器。**

### 1.2 审计要点

| 问题 | 结论 |
|---|---|
| 快照怎么建/怎么比 | 全量 stat 扫 + size/mtime 粗筛 + hash 复核（`lib/snapshot.mjs:18-64`） |
| 删除文件处理了吗 | **列表层面有**（`lib/snapshot.mjs:60-62`），**下游动作没有**——不触发清理、不标 stale |
| 文件移动识别吗 | **完全不识别**，rename 退化为 1 删除 + 1 新增，且新增那侧 `affected` 恒为空 |
| 快照并发写会坏吗 | **部分修复**。原子写已改 `tmp + rename`（`lib/tools/project.mjs:69-72`），但**仍无锁**，并发丢更新仍可能 |
| 失败能恢复吗 | **已修主路径**。索引刷新失败不再推进快照（`lib/tools/project.mjs:58-66`），但**纯新增文件走不到这条保护**（见 §2.1(h)） |

### 1.3 三条最严重的问题（修复状态已更新）

> 本节按 **P0 修复后**重写。原始审计结论保留在 §2.1 的「修复前」小节，便于对照。

#### ✅ P0-1（已修复）：快照先落盘、索引后刷新 → 永久静默失同步

**修复前**：`lib/tools/project.mjs` 先 compare 再写快照，之后才 `autoRefresh`；而 `autoRefresh` 把 `pipeline.refresh` 的 `{skipped:true}` 当成功。5 秒限频窗口内的第二次调用会让「快照前进、索引没动」，那批变更永久丢失。

**修复方式（三处联动）**：

1. `lib/tools/context.mjs:27-34`——`autoRefresh` 返回 `{ synced, skipped }`，`skipped:true` 时 `synced:false`；异常时额外带 `error`。不再吞掉限频语义。
2. `lib/tools/project.mjs:51-66`——**顺序反转**：`hasDiffEarly` 为真时先 `autoRefresh(targetPath, { force: true })`；`!synced` 时直接 `return fail(...)`，**绝不推进快照**，并在返回里写明「下次调用会重新检测到这批变更」+ `recovery` 指引。
3. `lib/tools/project.mjs:69-72`——快照改 `tmp + rename` 原子写。

**验证**：`test/check-changes-consistency.test.mjs` 新增 4 项（163 全绿）。其中「autoRefresh 必须区分刷新了与被限频跳过」直接钉死本条。

**残余风险**：保护条件只覆盖 `changed` / `removed`，**`added` 不在其中**——见 §1.5。

#### ✅ P0-2（部分修复）：快照损坏必须报告

**修复前**：`JSON.parse` 失败被 catch 成 `{}` → `isFirst=true` → 静默建基线，零错误报告。

**修复方式**：`lib/tools/project.mjs:33-42` 拆开两层 catch——内层捕 `JSON.parse` 失败写 `snapshotCorrupt`，外层捕读文件失败且**只在 `e.code !== "ENOENT"` 时**判损坏（`ENOENT` 才是真首轮）。`:103-104` 把 `snapshotCorrupt` / `warning` 附到返回对象。

**残余风险（实测确认）**：损坏分支会走到 `isFirst` 的提前 `return`（`:73-75`），而 `snapshotCorrupt` 是在 `:103-104` 才附加的——**两条路径不交叉，警告被丢弃**。实测：`{"first":true,"snapshotCorrupt":undefined,"warning":undefined}`。详见 §1.5。

#### ✅ P0-3（已修复）：快照写入非原子

**修复方式**：同 P0-1 的第 3 点（`lib/tools/project.mjs:69-72`）。配合 P0-2 的损坏检测，即使 tmp 文件残留也不会再静默退化。

> 注：原审计里「P0-3」编号被另一条问题（知识影响分析覆盖不足）占用，修复后按 lead 的编号统一为「快照非原子」。知识影响分析的缺口改称 **G-1**，见 §2.3。

### 1.4 推荐组合（详见 §4）

| 方案 | 结论 | 一句话理由 |
|---|---|---|
| Agent 主动调用 MCP | **主路径** | 已是既定用法，服务本质就是「agent 来问」 |
| Agent 启动时差异校验 | **兜底提示** | 复用 `kb_prepare` 已有的目录扫描，只加「提示」不加「检测」 |
| Git 变更检测 | **可选增强**（仅 rename 配对） | 零常驻成本，能补 §2.1(d) 的移动识别缺口 |
| 文件监听 Watcher | **否决** | 多项目共用 + 无项目注册表 + inotify 上限 + MCP 无法主动推 |
| 定时全量校验 | **否决** | 常驻资源 + 项目注册表问题 + 按需 force 重建更精确 |

**净新增组件：0 个（不引入 watcher、不引入定时器、不引入新依赖）。净新增 MCP 工具：1 个。**

### 1.5 修复后新发现的缺口（本轮复核）

P0 修复解决了主路径，但复核实测发现**两处保护没覆盖到的分支**。二者都是「变更静默丢失」，与 P0-1 同级，建议纳入 P2-A 收尾。

| 编号 | 缺口 | 实测证据 | 后果 |
|---|---|---|---|
| **G-A** | 纯新增文件不触发索引刷新 | fixture：新增 `src/b.js` → `added:["src/b.js"]`、`indexSynced:false` | 新增文件不进向量索引；且快照已推进 → 第二次检测 `added:[]` → **永久丢失** |
| **G-B** | 快照损坏警告被提前 return 丢弃 | fixture：写入坏 JSON → 返回 `{first:true, snapshotCorrupt:undefined}` | 修复代码存在但**对外不可见**，等于没修 |

**G-A 根因**：`lib/tools/project.mjs:55` 的保护条件是 `diff.changed.length > 0 || diff.removed.length > 0`，**没有 `added`**。而 `:96` 的 `hasDiff` 同样只看 `changed`/`removed`，所以 `:98` 的 `indexSynced` 也是 `false`。

**G-A 为什么危害等同 P0-1**：快照在 `:69-72` 无条件推进（新增分支不受保护），而索引没刷新。下次检测时新文件已在快照里 → `added` 为空 → 那批新增再也检测不到。这正是 P0-1 的同一个模式，只是触发条件从「限频」换成了「纯新增」。

**G-B 修法**：把 `snapshotCorrupt` 的附加移到 `isFirst` 的 return 之前，或让 `isFirst` 分支也带上它。

**建议**：两条都补测试（G-A 可直接断言 `indexSynced === true`；G-B 断言 `snapshotCorrupt === true`）。

### 1.6 「快照滞后」复核结论（P0 修复后重测）

第 1 版报告里写的「77 条快照已滞后：8 个文件 size 不符、23 个新文件未进快照」——**复核后确认全部是「正常滞后」，不是 bug**，且与 P0-1 无关。

**复核方法（只读，未对任何项目执行写操作）**：对比「文件 mtime」与「快照文件 mtime」，判断变化是否发生在快照之后。

**本仓库 `/root/wiki-knowledge-graph`**：

| 项 | 数值 | 判定 |
|---|---|---|
| 快照条目 | 77 | — |
| 快照 mtime | 2026-12-01T05:41:31Z | — |
| 磁盘源码文件 | 102 | — |
| 未进快照的新文件 | 25 | **全部 mtime 晚于快照** → 正常滞后 |
| size 不符 | 10 | **全部 mtime 晚于快照** → 正常滞后 |
| mtime 早于快照却未记录 | **0** | 无异常滞后 |

第 1 版说「23 个」是当时快照，现在是 25 个（新增 `docs/AUDIT-AUTOUPDATE.md`、`test/check-changes-consistency.test.mjs`）。

**这 25 个文件是什么**：`lib/prepare/*`（12 个）+ `test/prepare-*.test.mjs`（8 个）+ `lib/tools/prepare.mjs` + `docs/P1-DESIGN.md` + `docs/P1-DELIVERY.md` + 本轮新增 2 个。即 **P1 阶段和本轮的全部新增文件**。它们的 mtime 都晚于 05:41:31，而快照正是 05:41:31 那次检测写的 → 完全符合预期。

**其他项目只读复核**：

| 项目 | 快照条目 | 磁盘源码 | 新增 | 修改 | 删除 | 结论 |
|---|---|---|---|---|---|---|
| `/root/yiqi-panel` | 138 | 138 | 0 | 0 | 0 | **完全同步** |
| `/root/yz` | 目录不存在 | — | — | — | — | 未部署 |
| `/root/yz.yiqion.cn` | 目录不存在 | — | — | — | — | 未部署 |

**关键澄清**：yiqi-panel 的快照 138/138 完全一致，说明**修复前它也没出现 P0-1 的滞后**——因为 P0-1 只在「5 秒限频窗口内连续两次检测」时触发，而实际使用中 `kb_check_changes` 是低频人工/agent 调用，撞上限频窗口的概率很低。P0-1 是**真实存在但触发条件苛刻**的缺陷，不是高频故障。

**用「索引 vs 快照」交叉验证 P0-1 是否已消除**：

```
快照 mtime:      2026-12-01T05:41:31.062Z
索引 db mtime:   2026-12-01T05:41:31.148Z   ← 晚于快照 86ms
图谱 db mtime:   2026-12-01T05:41:33.995Z   ← 晚于快照 2.9s
快照与索引 mtime 不一致的文件数: 0
```

**索引 db 的 mtime 晚于快照**，正是修复后「先刷新索引、成功才推进快照」的正确时序。修复前是相反的。

> 注意：上述索引 db mtime 是本仓库最后一次检测留下的，只能证明**时序方向正确**，不能证明「所有历史变更都已同步」。后者靠 G-A/G-B 修完 + 一次 `kb_check_changes` 才能确证。

---

## 2. 现状审计

### 2.1 `kb_check_changes` 的真实实现

#### 调用链路（逐层）

| 层 | 位置 | 职责 |
|---|---|---|
| 工具声明 | `lib/tools/schema-project.mjs:19-30` | 只有 `targetPath` / `scope` 两个参数 |
| 处理器 | `lib/tools/project.mjs:26-72` | 47 行，含编排与索引联动 |
| 快照构建 | `lib/snapshot.mjs:18-37` | `buildSnapshot` |
| 全量 hash | `lib/snapshot.mjs:40-44` | `hashAll`（仅首轮） |
| 比对 | `lib/snapshot.mjs:46-64` | `compareSnapshots` |
| 快照路径 | `lib/paths.mjs:45-47` | `wiki/.meta/file-snapshot.json` |
| 扫描忽略 | `lib/ignore.mjs:11-26` | 20+ 目录名 |
| affected | `lib/products.mjs:71-102` | `buildSourceMap` + `mapAffected` |
| 索引刷新 | `lib/tools/context.mjs:22-24` → `pipeline.js:8-26` | 限频 + 增量 |

#### (a) 快照怎么建、怎么比对

**建**（`lib/snapshot.mjs:18-37`）：
- `fast-glob` 扫 `**/*`，`dot: true`，`onlyFiles: true`，忽略 `ignoreGlobs(["**/.git/**"])`
- 每个文件只做 `fs.stat` 取 `size` / `mtimeMs`，**不读内容**
- hash 字段**从旧快照继承**：`hash: oldSnap?.[f]?.hash ?? null`（第 33 行）
- 首轮额外调 `hashAll` 全量 sha256（第 40-44 行）

**比**（`lib/snapshot.mjs:46-64`）：
- 新增：`newSnap` 有、`oldSnap` 无 → `added`
- 变更：`old.size !== meta.size || Math.abs(old.mtime - meta.mtime) > 1` 才进入 hash 复核
- 复核豁免：旧 hash 存在且等于新算 hash **且 size 相同** → 视为 touch 抖动，不算变更（第 56 行）
- 删除：`oldSnap` 有、`newSnap` 无 → `removed`（第 60-62 行）

**已确认的两个盲区**：
1. **mtime 判据是 `> 1` 毫秒**：同一毫秒内写入同 size 的文件会被漏判。`lib/graph/build.mjs:5-10` 的注释已承认这是「刻意接受的概率性风险」。
2. **hash 继承不做校验**：未变文件直接沿用旧 hash，不验证旧 hash 是否仍匹配当前内容。若旧快照里 hash 为 `null`（迁移期），该文件此后**永远不会被内容级复核**——只要 size/mtime 不变就永远算「未变」。实测当前快照 77 条目全部有 hash，暂不触发，但这是潜在陷阱。

#### (b) `affected` 怎么算

`lib/tools/project.mjs:54-59`：

```js
const srcMap = await buildSourceMap(targetPath);
const affected = {
  changed: mapAffected(changed, srcMap),
  added:   mapAffected(added,   srcMap),
  removed: mapAffected(removed, srcMap),
};
```

- `buildSourceMap`（`lib/products.mjs:71-87`）扫三类产物：`knowledge/**/*.md`、`zh/content/**/*.md`、`en/content/**/*.md`
- 引用来源两种：卡片 front matter 的 `source_files`（`lib/products.mjs:52-59`）、页面 `<cite>` 里的 `file://`（`lib/products.mjs:24-31`）
- `mapAffected`（`lib/products.mjs:91-102`）用**双向后缀匹配**：`f === src || f.endsWith("/"+src) || src.endsWith("/"+f)`

**缺陷（方向是假阳性，不是漏报）**：`config.js` 会同时命中 `lib/config.js` 与 `src/app/config.js`。若两者都存在而只有一个变了，两个产物都会被标 affected。对「更新知识」场景可接受（多看一眼），对「只改受影响产物」场景会造成多改。**不建议现在改**——改严了会漏报，而漏报比多报危险。

#### (c) 删除的文件怎么算

**有列表，没动作。**

- `removed` 由 `lib/snapshot.mjs:60-62` 按路径集合差算出，准确。
- `removed` 也走了 `mapAffected`（`lib/tools/project.mjs:58`），所以能回答「删掉的文件被哪些产物引用过」。
- **但没有任何下游动作**：
  - 不触发 `kb_cleanup`（`lib/tools/admin.mjs:15-40`，需显式调用）；
  - 不把相关产物标 stale。`kb_prepare` 的 stale 判定用 `isShellProduct`（`lib/prepare/units.mjs:168-175`），判据是**引用全部不存在**才叫空壳（`lib/products.mjs:65-68`）。
  - 后果：**删了 1 个文件但产物还引用着另外 2 个存在的文件 → 不判空壳 → 不标 stale → 没有任何提示**。这是「知识部分悬空」这个真实场景的完整盲区。

**另一个隐患**：首次调用（`isFirst`）直接 `return`（`lib/tools/project.mjs:42-45`），不报任何变更。这是设计意图（建基线无历史可比），但与 P0-2 叠加后变成静默失败路径。

#### (d) 文件移动识别

**完全没有。**

实测：`grep 'rename|R0|--name-status|git '` 在 `lib/snapshot.mjs` / `lib/products.mjs` / `lib/tools/project.mjs` 三个文件中**零命中**。

机制上，`compareSnapshots` 只按路径集合做差，无任何 inode / hash 关联，所以 rename 必然表现为：
- `removed` 含老路径
- `added` 含新路径

后果链：
1. `affected.removed` 列出引用老路径的产物 → 被标「引用已不存在」；
2. `affected.added` 通常为 `{}`（新路径还没被任何产物引用）；
3. 产物里的 `source_files` 仍写着老路径 → 需人工改；
4. **没有任何信号告诉 agent「这是移动，不是删除+新增」**。

**可低成本改善**：快照里**已经有 hash**（`lib/snapshot.mjs:33`），所以 removed × added 中 hash 相同的即可配对成 move。**零新增数据结构**，只是没做。

#### (e) 快照存储与并发

> **状态：原子写已修复（P0-3），并发锁仍未加。**

**存储**：`wiki/.meta/file-snapshot.json`，`JSON.stringify(newSnap, null, 0)` 单行紧凑 JSON（实测 77 条目 / 10510 字节）。

**写（修复前）**：`await fs.writeFile(snapPath, ...)`（原 `lib/tools/project.mjs:41`）——**直接覆盖，非原子**。

**写（修复后）**：`lib/tools/project.mjs:69-72`

```js
const tmpSnap = snapPath + ".tmp";
await ensureDir(path.dirname(snapPath));
await fs.writeFile(tmpSnap, JSON.stringify(newSnap, null, 0), "utf8");
await fs.rename(tmpSnap, snapPath);   // 同目录 rename = 原子替换
```

与记忆写入（`memory-edit.js:28-38`）对齐了同一套做法。

**并发（未修复）**：
- HTTP 模式下每个请求独立 async 处理（`lib/http.mjs:65-82`），**仍无任何锁**。实测 `grep 'lock|mutex|flock'` 在 `lib/` 下零命中。
- 两个并发 `kb_check_changes`：都读同一份 oldSnap → 各自算 newSnap → 后写者覆盖先写者。返回结果本身正确（已返回给调用方），但基线可能倒退。
- **原子写缓解但不消除**：rename 保证「不会读到半个文件」，但「后写覆盖先写」的丢更新仍在。
- **多项目共用不串扰**：`pipeline.js:5` 的 `lastRefresh` Map 按 `targetPath` 分键；快照文件在各仓库自己的 `wiki/.meta/` 下。**并发风险只在同项目并发调用时存在**。

**并发风险实测评估（回答「多 client 并发调 kb_check_changes 的概率有多高」）**：

| 因素 | 实际情况 | 对并发概率的影响 |
|---|---|---|
| 服务进程模型 | 单进程（PID 474），Node 单线程事件循环 | 同一时刻只有一个 `kb_check_changes` 在跑 CPU 段 |
| 调用方 | DSH 单个 agent 会话，串行发起 tool call | **极低** |
| 调用语义 | 每次调用都会推进快照，第二次必然「无变更」 | 并发调用**本身无意义**（第二次白跑） |
| 限频交互 | 并发两次都会读到同一 oldSnap，但 `force:true` 绕过限频 | 两次都真刷新，第二次覆盖第一次的快照 → 丢更新 |
| 多项目 | 各项目独立快照文件 | 零串扰 |

**结论：并发锁在本项目的实际风险是「低概率 + 低危害」**——需要「同一项目、两个 client 同时调 `kb_check_changes`」才触发，而 DSH 是单 agent 串行调用。丢的也只是「一批变更的检测记录」，不会损坏知识库内容（索引由 `kb_index` 可全量重建）。

**建议降级**：并发锁从 P2-A 降到 **P2-G（可选）**。理由见 §8 的重新评估。

#### (f) 失败恢复能力（修复后状态）

| 失败场景 | 修复前 | 修复后 | 现状判定 |
|---|---|---|---|
| 快照文件损坏 | `JSON.parse` catch → `{}` → `isFirst=true` → 静默建基线 | 区分 `ENOENT` 与解析失败，后者置 `snapshotCorrupt`（`lib/tools/project.mjs:33-42`） | ⚠️ **部分修复**：警告在 `isFirst` 分支被丢弃（G-B） |
| 快照写盘失败（磁盘满/权限） | 裸 `writeFile`，可能留半截 JSON | `tmp + rename`，失败时正式快照保持旧版 | ✅ **已修复** |
| 索引刷新失败 | 快照已前进 → 下次「无变更」 | `return fail(...)` 且**不推进快照**（`:58-66`） | ✅ **已修复**（仅 `changed`/`removed`） |
| 索引刷新被限频跳过 | `skipped:true` 被当成功 | `autoRefresh` 返回 `synced:false`，触发上面那条 fail 分支 | ✅ **已修复** |
| **纯新增文件** | 快照前进、索引未刷新 | **仍如此**（`:55` 与 `:96` 都不含 `added`） | ❌ **未修复**（G-A） |
| 索引与快照不一致 | 无检测 | 无检测（`kb_index verify` 是 §5 的待建能力） | ❌ 未修 |

**修复后的恢复路径**：
- 索引刷新失败 → 工具直接 `fail`，调用方拿到 `recovery` 指引（`:64`），重试即恢复。**这是新增的自动兜底语义。**
- 快照损坏 → 仍会重建基线，但（G-B 修好后）调用方能看见警告。
- 纯新增 → 仍无保护，需 G-A。

**`kb_index`（force 全量重建）仍是最终兜底**，且现在有了更精确的替代：`kb_check_changes` 的 fail 分支会明确说「下次调用会重新检测到这批变更」。

#### (g) 索引更新是增量还是全量

| 索引 | 实现 | 增量？ | 位置 |
|---|---|---|---|
| 向量 | `ensureFresh` 按 mtime 跳过未变文件，逐条 upsert，删除消失 path | **真增量** | `vector.js:65-100` |
| 图谱 | `unchanged` 短路，有变更即全量重建 | **全量**（刻意） | `lib/graph/build.mjs:19-28` |
| `kb_index` | 向量走 `force:true` 全量重算 token | 全量 | `lib/tools/search.mjs:42-51` |

图谱全量重建是**已论证的取舍**（`lib/graph/build.mjs:5-10`：「不引入复杂增量更新」）。当前仓库规模（138 源码文件）下可接受，**不建议改**。

#### (h) P0 修复后的实现全貌（新增小节）

修复后 `kb_check_changes` 的执行顺序（`lib/tools/project.mjs:26-106`）：

```
1. 读快照：区分 ENOENT / JSON 解析失败 / 读取失败    :33-42
2. isFirst = 快照为空                                  :43
3. buildSnapshot（继承旧 hash）                        :44
4. isFirst → hashAll 全量补 hash                       :45-48
5. compareSnapshots                                    :50
6. hasDiffEarly = !isFirst && (changed>0 || removed>0) :55   ← 注意：无 added
7. hasDiffEarly → autoRefresh(force:true)              :57
8. !synced → return fail，不推进快照                    :58-66
9. 快照 tmp+rename 原子写                              :69-72
10. isFirst → return（⚠ 此处丢弃 snapshotCorrupt）      :73-75
11. scope 过滤 → buildSourceMap → affected             :77-90
12. 组装返回 + 附加 snapshotCorrupt                    :102-105
```

**两个缺口就长在第 6 步和第 10 步**：
- 第 6 步漏 `added` → G-A。
- 第 10 步早于第 12 步 return → G-B。

### 2.2 实测确认的「没有的能力」

| 能力 | 实测方法 | 结果 |
|---|---|---|
| 文件监听 | `grep 'fs\.watch|chokidar|watchFile|inotify'` 全仓 | **零命中** |
| 定时任务 | `grep 'setInterval|setTimeout|cron|schedule'` `lib/` | **零命中** |
| git hook | `ls .git/hooks/` | 14 个 `.sample`，无生效 hook |
| 项目注册表 | `grep 'KNOWN_PROJECTS|projects[:=]'` `lib/` | **零命中**（服务不知道有哪些项目要盯） |
| 锁机制 | `grep 'lock|mutex|flock'` `lib/` | **零命中** |
| 快照覆盖 `wiki/` | 解析快照 77 条目，`wiki/` 前缀 **0 条** | **知识库自身变更不进快照** |

最后一条值得强调：`lib/ignore.mjs:13` 的 `IGNORE_DIRS` 含 `"wiki"`，所以 `kb_check_changes` **永远看不到知识库自己的变化**。这意味着「人工改了卡片但索引没更新」这类不一致，快照机制天然无法发现。

### 2.3 知识影响分析（缺口编号 G-1）：三条要求，只满足一条

> 第 1 版曾把这条称为「P0-3」，与「快照非原子」编号冲突。修复后统一：**P0-3 = 快照非原子（已修）**，知识影响分析缺口改称 **G-1（未修）**。

任务书 1.3-B 的三个场景，逐条对照：

#### 场景 1：「修改配置加载逻辑 → 配置相关知识可能需要复核」

**部分满足（只到引用关系）**。

- 能做：定位到引用 `config.mjs` 的所有卡片/页面（`lib/products.mjs:91-102`）。
- 不能做：判断「知识内容是否因此过期」。
- **能力已存在但没接线**：
  - `lib/memory-expiry.mjs:129-140` 的 `assessSection` 有「依据文件缺失/变更」判定；
  - `docs/P1-DESIGN.md:853-857` 定义了 `stale_or_unverified` 的判据（源码 mtime > 知识 mtime）；
  - 但 `kb_check_changes` **完全没调用这两者**。

#### 场景 2：「新增支付接口 → 支付模块是否缺少知识说明」

**不满足。这是缺口发现，不是引用分析。**

- `affected.added` 恒为 `{}`：新增文件通常还没被任何产物引用，`mapAffected(added, srcMap)` 必然空。
- **能力已存在但没接线**：`lib/prepare/candidates.mjs:102-141` 的 `runL1` 已实现 `mappingMissing`（有源码但无产物引用），配套文案在 `lib/prepare/gap-hint.mjs:34-43`，模块反推在 `lib/prepare/gap.mjs:100-120`。**这套能力只在 `kb_prepare` 里用，没进变更检测。**

#### 场景 3：「删除核心函数 → 是否存在知识页面仍然引用它」

**部分满足（只到「曾经引用过」）**。

- 能做：`affected.removed` 列出引用过老文件的产物。
- 不能做：判断「现在还引用着吗」——需要重新扫产物现状。
- **能力已存在但没接线**：`scanProducts`（`lib/products.mjs:105-117`）+ `isShellProduct`（`lib/products.mjs:65-68`）能做，但 `kb_check_changes` 没调用。且 `isShellProduct` 判据是「全部不存在」，**部分悬空（3 个依据删了 1 个）不会触发**。

#### 小结

| 任务书要求 | 现有 `affected` | 缺什么 | 缺的能力在哪（已实现） |
|---|---|---|---|
| 引用关系变了 | **满足** | — | `lib/products.mjs:91-102` |
| 知识内容可能过期 | **不满足** | 时序判定（源码 mtime > 知识 mtime） | `docs/P1-DESIGN.md:853-857`、`lib/memory-expiry.mjs:129-140` |
| 新代码缺知识（缺口发现） | **不满足** | 反向映射 + 模块反推 | `lib/prepare/candidates.mjs:102-141`、`lib/prepare/gap.mjs:100-120` |
| 删代码后知识悬空 | **部分满足** | 部分悬空判定 + 现状复扫 | `lib/products.mjs:65-68`、`:105-117` |

**本阶段最有价值的设计结论：这三条缺的能力在仓库里全都已经实现，不需要新造算法，只需要把它们接到 `kb_check_changes` 的输出上。** 这是 §5 里「只新增 1 个工具」判断的依据。

---

## 3. 三层更新机制设计

### 3.1 A 层：源码索引自动更新（可自动执行）

#### 增量 vs 全量

**保持现状的双轨，不改。**
- 向量：真增量（`vector.js:65-100`）。
- 图谱：全量重建 + `unchanged` 短路（`lib/graph/build.mjs:19-28`）。
- **不改成图谱增量**：`lib/graph/build.mjs:5-10` 已论证这是刻意取舍；两遍处理（先注册全部节点再解析关系）的语义依赖全量，改增量需要维护跨文件的引用图增量状态，复杂度远超收益。

#### 四类变更分别怎么处理

| 变更 | 索引侧（已有） | 产物侧（设计新增） |
|---|---|---|
| 新增 | 向量 insert；图谱集合大小变化必重建 | **产出 `uncovered` 提示**（有源码无产物） |
| 修改 | 向量 upsert；图谱 mtime 变化必重建 | 产出 `referencing` + `possibly_stale` |
| 删除 | 向量 del（`vector.js:92-94`）；图谱集合不等必重建 | 产出 `orphaned`（重判 isShellProduct + 部分悬空） |
| 移动 | **当前无** | 见下 |

#### 移动的识别设计

在 `compareSnapshots` 里增加 rename 配对（**零新增数据结构**，hash 已在快照里）：

```
输入：removed[], added[], oldSnap, newSnap
规则：removed 中的 r 与 added 中的 a，若 oldSnap[r].hash === newSnap[a].hash
      且两者 hash 均非 null → 配对为 { from: r, to: a }
输出：moved[]；配对的 r 从 removed 剔除、a 从 added 剔除
```

**为什么不用 git**：hash 配对是纯快照内计算，零依赖、零子进程、对非 git 目录同样有效。git 的 `--name-status` 能识别 rename，但引入 git 依赖且只看已提交历史（agent 改完没 commit 就看不见）。**hash 配对是更合适的默认方案；git 仅作为「同名但内容也改了」的补充信号（见 §4.4）。**

**配对的边界**：
- 同一 hash 多对多时（内容相同的两个文件被同时移动）→ 按路径相似度排序配对（最长公共后缀优先），无法确定则不配对，退回 added/removed。
- hash 为 null（迁移期未算）→ 不配对。

#### 幂等性

| 组件 | 幂等机制 | 位置 |
|---|---|---|
| 向量 | `chunks.path` UNIQUE + `INSERT OR REPLACE` | `lib/vector-db.mjs:34-36` |
| 图谱 | 全量重建，重复执行结果相同 | `lib/graph/build.mjs` |
| 快照 | 全量覆盖 | `lib/tools/project.mjs:41` |

**唯一不幂等的是 refresh 限频跳过**（`pipeline.js:11`）——设计上必须改成「跳过时记 pending，下次 refresh 必须补上」，否则 §2.1(f) 的 P0-1 无法修复。

#### 中途失败恢复（设计）

**核心改动：把快照写盘从「索引刷新之前」移到「之后」，或改两阶段快照。**

推荐**两阶段快照**（对调用方透明，改动最小）：

```
阶段 1：扫描 → 比对 → 写 wiki/.meta/file-snapshot.pending.json（原子写：tmp + rename）
阶段 2：autoRefresh
阶段 3：成功 → rename(pending → file-snapshot.json)
        失败 → 保留 pending，返回 indexSynced:false + 明确恢复指令
下次调用：若 pending 存在 → 说明上次没走完 → 先补做 refresh 再继续
```

**为什么用 pending 而不是「先 refresh 再写快照」**：
- 「先 refresh 再写快照」有个窗口：refresh 成功但写快照失败 → 下次会重复报告同一批变更（幂等但吵）。
- pending 方案下，pending 存在即代表「有未完成的工作」，语义明确，且能同时解决「refresh 被限频跳过」的问题——pending 就是待办标记。

### 3.2 B 层：知识影响分析（可自动执行）

#### 数据结构

```json
{
  "affected": {
    "referencing": [
      { "source": "lib/config.mjs", "products": ["knowledge/zh/配置系统/概述.md"] }
    ],
    "possibly_stale": [
      {
        "product": "knowledge/zh/配置系统/概述.md",
        "evidence": {
          "kind": "source_newer_than_knowledge",
          "source": "lib/config.mjs",
          "sourceMtime": 1794813305909,
          "knowledgeMtime": 1794200000000
        }
      }
    ],
    "orphaned": [
      {
        "product": "knowledge/zh/支付/接入.md",
        "missingSources": ["lib/payment/old-api.mjs"],
        "stillExists": ["lib/payment/index.mjs", "lib/payment/types.mjs"],
        "shell": false
      }
    ],
    "uncovered": [
      {
        "source": "lib/payment/refund.mjs",
        "suggestedModule": "支付",
        "relatedCards": ["knowledge/zh/支付/接入.md"]
      }
    ],
    "moved": [
      { "from": "lib/old/config.mjs", "to": "lib/config/index.mjs",
        "productsNeedUpdate": ["knowledge/zh/配置系统/概述.md"] }
    ]
  }
}
```

#### 「有实际依据」怎么定义（任务书红线）

**判据只有三条，全部来自文件系统事实，禁止任何基于文件名/路径相似度的推断：**

| 分类 | 判据 | 反例（不算） |
|---|---|---|
| `possibly_stale` | 该产物的某个 `source_files` 的 `mtime > 产物自身 mtime` | 文件名里含「config」但没被 source_files 引用 → **不算** |
| `orphaned` | 该产物的 `source_files` 中**至少一个**已不存在（部分悬空），且产物至少还有一个存在 | 全部不存在 → 归 `shell: true`（已有 `isShellProduct` 判据） |
| `uncovered` | 源码文件在 `buildSourceMap` 的键里**完全查不到**（含后缀兜底） | 同名不同目录但确实被引用 → 不算 |

**明确写进实现约束的三条禁令**（对应任务书「不能仅凭文件名相似就认定过期」）：
1. 不得用文件名/目录名相似度推断知识归属。
2. 不得因为「产物很久没改」就标 stale——文档旧是常态，源码比它新才是事实。
3. 不得因为「变更的文件多」就批量标 stale——每条 `possibly_stale` 必须带 `evidence` 且 evidence 可复现（同一输入同一输出）。

#### 如何区分「引用关系变了」与「知识内容可能过期」

| 维度 | 引用关系变了 | 知识内容可能过期 |
|---|---|---|
| 性质 | **结构性**（谁引用谁） | **时序性**（谁比谁新） |
| 需要读内容吗 | 不需要（只读 front matter / cite） | 不需要（只 stat mtime） |
| 数据源 | `buildSourceMap` | 产物文件 mtime + 源码 mtime |
| 输出字段 | `referencing` / `moved` | `possibly_stale` |
| 能否自动修复 | 不能（需改 source_files，属 C 层） | 不能（需人工/AI 复核内容，属 C 层） |

**两者可以同时成立**：一个产物的依据文件既变了、又比产物新 → 同时进 `referencing` 和 `possibly_stale`。**不合并**——合并会让 agent 失去「是引用错了还是内容旧了」的区分。

### 3.3 C 层：正式知识维护（AI 草稿 + 验证后发布）

#### 草稿存哪

**`wiki/.meta/drafts/<YYYY-MM-DDTHH-mm-ss>/<原产物相对路径>`**

理由：
1. `wiki/.meta/` 已在 `.gitignore`（实测第 7 行 `wiki/.meta/`）→ 草稿不进版本控制，不污染正式知识。
2. 不覆盖 `wiki/knowledge/` 与 `wiki/<lang>/content/`——**物理隔离**，杜绝「草稿写错路径直接覆盖正式知识」。
3. 时间戳子目录天然支持「同一产物的多版草稿」，便于对比。
4. `kb_cleanup` 的 trash 已在 `wiki/.meta/trash/`（`lib/tools/admin.mjs:27`），语义一致。

#### 怎么标记「待验证」

草稿的 YAML front matter 加四个字段（**只有草稿有，正式产物没有**）：

```yaml
status: draft
draft_of: knowledge/zh/配置系统/概述.md    # 对应的正式产物
generated_at: 2026-12-01T14:40:38+08:00
evidence:                                  # 草稿生成时依据的源码状态
  - path: lib/config.mjs
    sha256: 3f2a...
```

**为什么不用路径约定来判断「是不是草稿」**：路径可能被 agent 写错（写成 `knowledge/zh/...`），靠路径判断会导致草稿被当成正式知识供给。**是否草稿只看 front matter 的 `status` 字段，不靠路径猜。**

**为什么带 `evidence.sha256`**：发布时必须能验证「草稿依据的源码从生成到现在没再变过」。否则草稿可能刚写完源码又改了，发布出去就是新的过期知识。这与 `lib/memory-expiry.mjs` 的 `#sha256` 声明同源（`:101-111`）。

#### 验证通过的流程

```
1. 读草稿 → 校验 status === "draft"（否则拒绝）
2. 校验 evidence 里每个 path 的当前 sha256 === 声明的 sha256
   → 不一致 = 源码又变了，草稿已过时 → 拒绝，返回「请重新生成草稿」
3. 走现有质量门槛：
   - 卡片：validateCard（lib/write.mjs:63-68）
   - 页面：validateWikiDoc（lib/write.mjs:47-61）
4. 走 writeProtected（lib/write.mjs:32-43）：
   - 自动 .bak 备份
   - 自动保留 <!-- human-edited --> 区块
5. 发布成功 → 删除草稿目录（或归档到 drafts/_published/）
```

**关键约束：发布是唯一能写正式知识的路径，且必须显式调用。** 不允许 `kb_check_changes` 或 `kb_prepare` 自动触发发布——自动发布等于取消了人工/agent 的复核环节，违背任务书「AI 草稿 + 验证后发布」的设计意图。

---

## 4. 变化感知方案选型

### 4.1 候选与结论

| 方案 | 结论 | 关键理由 |
|---|---|---|
| 1. Agent 主动调用 MCP | **主路径** | 已是既定用法；服务本质是「agent 来问」 |
| 4. Agent 启动时差异校验 | **兜底提示** | 复用已有目录扫描，只加提示不加检测 |
| 2. Git 变更检测 | **可选增强**（仅 rename 补充） | 零常驻成本，但只看已提交历史 |
| 3. 文件监听 Watcher | **否决** | 见 4.2 |
| 5. 定时全量校验 | **否决** | 见 4.3 |

### 4.2 为什么否决 Watcher（方案 3）

**理由 1：多项目共用 + 无项目注册表。**
服务是单进程（PID 474），`targetPath` 每次调用传入（`lib/tools/schema-project.mjs:22-29`）。实测 `grep 'KNOWN_PROJECTS|projects[:=]'` 在 `lib/` 下**零命中**——**服务根本不知道「有哪些项目要盯」**。要加 watcher 必须先引入「项目注册表 + 每项目一个 watcher 句柄 + 注册/注销生命周期」，这是**新组件**，直接违反「不引入不必要的复杂组件」硬要求。

**理由 2：inotify 资源上限。**
`fs.watch` 在 Linux 上基于 inotify，有 `max_user_watches` 上限。要递归监听就得对每个子目录单独 watch（Node 的 `recursive: true` 在 Linux 上仍有已知丢事件问题）。yiqi-panel（138 文件）+ yz + 本仓库三个项目加起来是数百个目录的 watch 句柄，常驻成本与现有 221MB RSS 的轻量定位冲突。

**理由 3：忽略规则要在事件侧重做一遍。**
本项目有 20+ 忽略目录（`lib/ignore.mjs:11-17`），watcher 必须在事件回调里重新套一遍 `ignoreGlobs` 逻辑。等于把扫描成本从「调用时一次」搬到「事件时每次」，**更不可控**（构建产物写入 `dist/` 会持续触发事件再被丢弃）。

**理由 4：收益 ≈ 方案 4，成本高一个数量级。**
监听到变更后能做的事，就是「触发一次 `kb_check_changes`」。而方案 4 在 agent 第一步就能给出同样的提示，**零常驻成本**。

**理由 5：MCP 协议层不支持服务端主动推送。**
MCP 是 client 发起 `tools/call` 的模型（`lib/http.mjs:11-38` 只处理 client 请求）。server 无法主动把「有变更了」推给 agent。watcher 检测到了也只能写个文件等 agent 下次来问——**那不如让 agent 来问时自己算**。

### 4.3 为什么否决定时全量校验（方案 5）

**理由 1：常驻定时器 = 常驻资源 + 同样的项目注册表问题。**
定时器要知道「校验哪些项目」，回到 4.2 理由 1 的同一个坑。

**理由 2：定时全量 hash 是 O(全仓读)。**
在 yiqi-panel 这类仓库上每次都读全部文件内容，与本项目「零外部依赖、轻量」定位冲突。

**理由 3：真正需要兜底的场景用按需全量重建更精确。**
「快照损坏」「索引与快照不一致」这类场景，`kb_index` 的 `force: true`（`lib/tools/search.mjs:47`）已经能精确修复，**不需要定时去猜**。

**唯一可考虑的折中（建议不做）**：不在服务代码里起定时器，而是在 `start.sh` 的 systemd unit 里加 `wiki verify --all` 的 timer。但当前 `bin/wiki.mjs` 无此子命令，且这属于运维层而非代码层，**超出本阶段范围，建议不做**。

### 4.4 为什么 Git 变更检测只作可选增强（方案 2）

**优点**：
- 天然识别 rename（`--name-status` 的 R 状态）；
- 能拿 diff 内容做更细的内容级影响分析；
- 按需跑子进程，零常驻资源。

**否决它作为主路径的理由**：

1. **不是所有 targetPath 都是 git 仓库**。`kb_check_changes` 现在不依赖 git，加依赖会让「对任意目录建知识库」这个能力退化。
2. **语义不匹配**：任务书要的是「知识库相对源码滞后」，这与 git 提交无关。**agent 改完文件没 commit，git 完全看不见，但知识确实该更新了**——这恰恰是最主要的场景。
3. **systemd 环境的 PATH 未必有 git**（`start.sh:85` 的 `ExecStart` 用的是 `command -v node`，环境变量未显式注入）。
4. **它会被 hash 配对覆盖**：§3.1 的 hash 配对能识别「内容完全相同的移动」，这是最常见的 rename；git 只在「移动的同时还改了内容」时提供额外信息。**为这个边缘场景引入 git 依赖不划算**。

**最终定位**：作为 §3.1 移动识别的**可选补充**——hash 配对失败时，**若** `git` 可用且 targetPath 是 git 仓库，用 `git status --name-status -M` 再尝试配对。失败则退回 added/removed。**默认不启用，不引入依赖，纯锦上添花。**

### 4.5 方案 4 的具体设计（Agent 启动时差异校验）

**接入点**：`kb_prepare`（agent 的既定第一步，`lib/tools/prepare.mjs`）。

**做什么**（只做提示，不做检测）：
1. 读 `wiki/.meta/file-snapshot.json` 的 mtime（一次 stat，不解析内容）；
2. 拿当前源码树的最大 mtime——**复用 `lib/prepare/units.mjs:171` 已有的 `collectSourceFiles` 结果**，零额外扫描；
3. 若 max(源码 mtime) > 快照 mtime → 在返回的 `notes` 里加一条提示。

**返回示例**（加在现有 `notes` 数组里，不改返回结构）：
```
"知识库快照可能滞后：源码树最新修改时间(2026-12-01 14:38) 晚于快照时间(2026-12-01 12:00)。
 本次供给可能未覆盖最新代码。建议先跑 kb_check_changes 获取受影响产物清单。"
```

**为什么只提示不检测**：`docs/P1-DESIGN.md:860-863` 已明确论证「`kb_prepare` 是 agent 第一个动作必须快，全库 hash 由 `kb_check_changes` 负责，两者分工不要合并」。本设计**遵守这个既有决策**——只做一次 stat 比较，不做全库 hash。

---

## 5. MCP 工具接口设计

### 5.1 判断原则

**任务书 1.5 列的 7 个候选能力，我的判断标准是三条：**
1. 所需数据是否已在某个现有工具里加载过？是 → 扩展，不新建（避免重复 I/O）。
2. 是否属于「知识库维护」职责？否 → 不建（定时/监听不是知识库的职责）。
3. 是否能用现有工具组合出来？是 → 不建（避免为凑数量造接口）。

### 5.2 最终结论：新增 1 个，扩展 2 个，否决 4 个

| 能力 | 判断 | 理由 |
|---|---|---|
| 变更影响分析 | **扩展 `kb_check_changes`** | 快照 diff / buildSourceMap / collectSourceFiles 全都已在该工具里加载 |
| 全量校验 | **扩展 `kb_index`**（加 `verify` 参数） | 本质是「索引与快照一致性检查」，属索引职责 |
| 草稿发布 | **新增 `kb_publish_draft`** | 独立动作，与变更检测无关 |
| 草稿列表 | **并入 `kb_stats`** | 为「列个目录」造接口不值得 |
| 文件监听 | **否决** | 见 §4.2 |
| 定时任务 | **否决** | 不属于知识库工具职责 |
| 独立影响分析工具 | **否决** | 与 `kb_check_changes` 数据源完全重合，重复造接口 |

### 5.3 接口详细设计

#### ① `kb_check_changes`（扩展）

**参数**（在现有基础上加 2 个）：

| 参数 | 类型 | 默认 | 说明 |
|---|---|---|---|
| `targetPath` | string | 必填 | 不变 |
| `scope` | string[] | 全仓 | 不变 |
| `analyze` | boolean | `true` | 是否做知识影响分析（false 时只返回 changed/added/removed，省 I/O） |
| `detectMoves` | boolean | `true` | 是否做 hash 配对识别移动 |

**返回**（在现有基础上加 4 个字段，**不改动已有字段**）：

```json
{
  "first": false,
  "total": 3,
  "changed": ["lib/config.mjs"],
  "added": [],
  "removed": [],
  "moved": [],
  "affected": {
    "referencing": [],
    "possibly_stale": [],
    "orphaned": [],
    "uncovered": [],
    "moved": []
  },
  "indexSynced": true,
  "pendingRefresh": false,
  "message": "..."
}
```

**与现有工具的关系**：
- `changed/added/removed` 语义不变（向后兼容）；
- 旧 `affected.changed/added/removed` **保留**（已有调用方如 AGENTS.md 的用法），新字段并行加；
- 数据来源全部复用现有模块，**不新增扫描**。

#### ② `kb_index`（扩展）

**新增参数**：`verify`（boolean，默认 false）。

**verify 模式行为**：不重建，只检查：
- 快照与向量库的路径集合是否一致（差集）；
- 快照与图谱 `snap` 表的路径集合是否一致（`lib/graph/build.mjs:19-28` 的 `unchanged` 已有这套比对）；
- 返回 `{ ok, consistent, onlyInSnapshot, onlyInVector, onlyInGraph }`。

**为什么扩展而不新建 `kb_verify`**：检查的对象就是索引本身，`kb_index` 已是索引的唯一入口；新建工具会让「索引操作」散成两个入口。

#### ③ `kb_publish_draft`（新增）

**参数**：

| 参数 | 类型 | 说明 |
|---|---|---|
| `targetPath` | string | 仓库根 |
| `draftPath` | string | 相对 `wiki/.meta/drafts/` 的路径 |
| `language` | string | zh/en，默认 zh |

**返回**：
```json
{
  "ok": true,
  "published": "knowledge/zh/配置系统/概述.md",
  "backup": true,
  "stats": { "chars": 1200 },
  "archivedDraft": "wiki/.meta/drafts/_published/2026-12-01T14-40-38/..."
}
```

**失败返回**（结构化，不抛异常）：
```json
{ "ok": false, "code": "evidence_stale",
  "message": "草稿依据的 lib/config.mjs 已变更（声明 3f2a…，当前 8b1c…），请重新生成草稿" }
```

错误码闭集：`draft_not_found` / `not_a_draft`（缺 status: draft）/ `evidence_stale` / `quality_failed`（validateCard/validateWikiDoc 不通过）/ `path_escape`（越界，复用 `lib/safe-path.mjs`）。

**与现有工具的关系**：发布后走 `writeProtected`（`lib/write.mjs:32-43`）+ `autoRefresh`，与 `kb_write_card` / `kb_write_wiki` 共用同一套写入设施与质量门槛。

#### ④ `kb_stats`（扩展）

**返回新增一个字段**：
```json
{ "drafts": { "count": 3, "items": ["2026-12-01T14-40-38/knowledge/zh/配置系统/概述.md"] } }
```

**为什么不建 `kb_draft_list`**：草稿目录就是一个 `fast-glob` 扫描，`kb_stats` 已经在做多个 glob（`lib/tools/admin.mjs:62-68`）。为它单开工具是纯凑数。

---

## 6. 一致性方案逐条

### 6.1 重复触发（幂等）

**风险**：agent 连续调用两次 `kb_check_changes`，第二次必然返回「无变更」（快照已更新）。

**方案**：
- 快照全量覆盖 → 天然幂等（第二次 diff 为空）。
- **但第二次会触发一次无谓的 `buildSourceMap`**（`lib/tools/project.mjs:54` 无条件调用）。设计上：`total === 0` 时跳过影响分析，直接返回。
- 索引侧：`pipeline.refresh` 有限频合并（`pipeline.js:8-26`），重复调用自动合并。

**测试钉死**：连续两次调用，第二次 `total === 0` 且 `affected` 全空。

### 6.2 多文件同时变化

**风险**：10 个文件同时改，`mapAffected` 逐个匹配，可能出现一个产物被多个变更文件命中。

**现状**：`mapAffected` 已经处理——`out[hit]` 是 Set，同一产物的多个命中源合并（`lib/products.mjs:96-99`），最后排序（第 100 行）。

**方案**：保持不变。**但新增字段要能追溯「是哪个变更源导致的」**——`possibly_stale` 的 `evidence.source` 就是这个作用。

**测试钉死**：3 个文件改、其中 2 个被同一产物引用 → 该产物只出现一次，且 `evidence` 指向 mtime 最新的那个源。

### 6.3 文件移动

**现状**：完全不识别（§2.1(d)）。

**方案**：hash 配对（§3.1）。配对成功后：
- 从 `removed` 剔除老路径、从 `added` 剔除新路径；
- 输出 `moved: [{from, to, productsNeedUpdate}]`；
- `productsNeedUpdate` = 引用老路径的产物（它们需要改 source_files）。

**边界**：
- hash 为 null → 不配对；
- 多对多 → 按最长公共后缀排序配对，无法确定则不配对（退回 added/removed，**宁可误报也不漏报**）。

**测试钉死**：移动一个被卡片引用的文件 → `moved` 长度 1、`removed`/`added` 均空、`productsNeedUpdate` 含该卡片。

### 6.4 文件删除

**现状**：列表有、动作无（§2.1(c)）。

**方案**：
- `removed` 里的每个文件 → 找出引用它的产物；
- 对每个产物重判：`isShellProduct(refs, exists)`（`lib/products.mjs:65-68`）
  - 全不存在 → `orphaned.shell = true`（建议 `kb_cleanup` 归档）
  - 部分存在 → `orphaned.shell = false` + `stillExists` 列表
- **不自动删除/归档**——清理是 `kb_cleanup` 的职责（dryRun 默认 true，`lib/tools/admin.mjs:16`），变更检测只报告不动作。

**测试钉死**：删一个被 3 依据卡片引用的文件 → `orphaned` 含该卡片、`shell: false`、`stillExists` 长度 2。

### 6.5 索引更新中途失败

> **现状已变**：P0-1 修复后，主路径已改为「先刷新索引、失败不推进快照」（`lib/tools/project.mjs:51-66`）。本节方案针对**修复后仍存在的两个分支**。

**已解决的部分**：`changed` / `removed` 触发的刷新失败 → 工具直接 `fail` 且不推进快照，调用方重试即恢复。**不再需要 pending 文件来兜住这条路径。**

**仍缺的部分**：

1. **G-A：`added` 不受保护**。`:55` 的 `hasDiffEarly` 不含 `added`，所以纯新增文件仍会「快照前进 + 索引未刷新」→ 永久丢失。**这是当前最该补的一条**。
2. **跨进程无持久标记**。修复后的 fail 语义依赖「快照没推进」，这正确；但若进程在 `autoRefresh` 成功后、`rename` 前崩溃，索引已新、快照仍旧 → 下次会重复刷新（幂等，无害）。**这个方向是安全的，不需要 pending。**

**方案（降级后）**：**不再需要两阶段 pending 文件**。原设计的 pending 是为了在「快照已推进」的前提下留一个待办标记；现在快照本身就是待办标记（没推进 = 还有事没做完）。**修复后的顺序反转，已经用「快照状态」替代了「pending 文件」，这是更简洁的设计。**

**保留的改进点**：
- G-A：把 `added` 纳入 `hasDiffEarly`（一行改动 + 一条测试）。
- 极端场景（内容变但 mtime/size 未变）仍由 `kb_index` 全量重建兜底，不变。

**关键不变量**：**`file-snapshot.pending.json` 存在 ⇒ 有未完成的索引刷新**。下次任何调用进来先检查 pending：
- 存在 → 先补做 `autoRefresh`，成功才 rename 成正式快照；
- 补做也失败 → 返回 `indexSynced: false` + `pendingRefresh: true`，并给出 `kb_index` 的明确指令。

**为什么这样能修 P0-1**：快照不再「提前前进」。pending 就是「我知道我还没做完」的持久化标记，跨进程重启也有效（文件在磁盘上）。

**测试钉死**：模拟 autoRefresh 抛错 → pending 文件存在、正式快照未变、返回 `indexSynced: false`；下次调用自动补做成功 → pending 消失。

### 6.6 并发更新

> **现状**：原子写已修（P0-3），**锁仍未加**。但复核后判定**优先级应降级**，理由见下。

**风险实测评估**（详见 §2.1(e) 的表格）：需要「同一项目 + 两个 client 同时调 `kb_check_changes`」才触发。而：
- DSH 是**单 agent 串行**发 tool call，不会并发；
- 第二次调用本身**语义无意义**（快照已推进，必然「无变更」）；
- 丢的只是「一批变更的检测记录」，知识库内容不损坏，`kb_index` 可全量重建。

**结论：这是「低概率 + 低危害」问题，不该占据 P2-A 的位置。** 但方案仍记录在此，等真正出现多 client 场景（如多 agent 协作、CI 集成）再实施。

**方案**：**不引入锁库，用独占创建（`wx` 标志）做轻量互斥。**

```
尝试 fs.writeFile(lockPath, pid, { flag: "wx" })
  成功 → 获得执行权，走完流程后删除 lock
  EEXIST → 读 pid，若进程已不存在（kill(pid, 0) 抛 ESRCH）→ 视为陈旧锁，删除后重试一次
          → 否则返回 { busy: true, message: "另一处变更检测正在进行，请稍后重试" }
```

**为什么不用文件锁库**：硬要求「不引入不必要复杂组件」。`wx` 是 `fs.writeFile` 的原生 flag，零依赖。

**为什么不用内存锁**：服务是单进程，内存锁本来够用——**但 pending 文件方案下，进程重启后陈旧锁需要能被识别**，`wx` + pid 检查天然支持跨重启。

**锁粒度**：按 `targetPath` 分文件（`wiki/.meta/.check.lock`），多项目互不影响。

**测试钉死**：两个并发调用 → 一个成功、一个返回 `busy: true`；陈锁（写死一个不存在的 pid）→ 能被清理并成功执行。

**降级建议**：从 P2-A 移到 **P2-G（可选，等触发条件出现）**。

### 6.7 Agent 中途退出

**风险**：agent 调到一半（比如拿到 `affected` 后崩了），快照已更新但知识没更新 → 下次检测「无变更」，那批变更再也看不见。

**方案**：
- **快照只代表「索引已同步到哪」，不代表「知识已更新到哪」**。两者必须分开记录。
- 新增 `wiki/.meta/knowledge-state.json`：记录每个产物的 `lastVerifiedAt` 与 `verifiedAgainst`（源码 hash 集合）。
- `kb_check_changes` 在 `affected` 里附带「该产物自上次 verified 以来，其依据源码是否变过」——**变过且未 verified → 仍报 stale**，即使快照已经前进。

**这条是 §6.5 的补充**：快照解决「索引与源码」的一致性，knowledge-state 解决「知识与源码」的一致性。**两个问题不能用一个快照解决**——这正是当前设计的根本缺陷。

**成本控制**：`knowledge-state.json` 只在 `kb_publish_draft` / `kb_write_card` / `kb_write_wiki` 成功时更新，不额外扫描。

### 6.8 数据库暂时不可用

**现状**：`kb_search` 有结构化降级（`lib/vector-db.mjs:44-73`），但 `kb_check_changes` 的 `autoRefresh` 失败只返回 false（`lib/tools/context.mjs:22-24` catch 成 false）。

**方案**：
- **变更检测本身不依赖数据库**（纯文件系统）→ 数据库不可用时，`changed/added/removed/moved/affected` **全部照常返回**，只有 `indexSynced: false`。
- 这是**已有的正确行为**（`lib/tools/project.mjs:65-67` 的 autoRefresh 在最后），要在文档和测试里**明确钉死**，避免后续改动把它变成「数据库挂了就整个工具失败」。
- 补充：`pendingRefresh: true` 让调用方知道「索引落后了，但变更信息是准的」。

**测试钉死**：把 `index.db` 改成只读 → `kb_check_changes` 仍返回正确的 `changed` 列表、`indexSynced: false`、`pendingRefresh: true`。

### 6.9 监听事件丢失

**本方案不引入监听器**，所以这条在架构上不成立。但**等价的场景**是「agent 一直没调用 MCP，变更攒了很多」：

**方案**：方案 4 的兜底提示（§4.5）在 `kb_prepare` 里提示「知识库可能滞后」。**提示不阻断**——`kb_prepare` 照常返回供给，只在 `notes` 里加一条。

**为什么提示而不阻断**：`docs/P1-DESIGN.md` 的核心原则之一是「阻断必须稀缺」（`lib/prepare/gap-hint.mjs:67-68` 的 advisory 注释）。如果每次滞后都阻断，agent 会学会无视这个信号。

### 6.10 Git 状态与文件状态不一致

**场景**：`git checkout` 切分支 → 大量文件 mtime 变但内容没变；或 `git stash pop` → 文件回到旧内容但 mtime 更新。

**现状**：**已正确处理**。`lib/snapshot.mjs:51-57` 的 hash 复核正是为此设计——size 相同且 hash 相同 → 豁免（只算 touch 抖动）。这是本项目做得最扎实的一处。

**残留风险**：hash 为 null 的文件（迁移期）无法豁免，会误报。**方案**：`buildSnapshot` 发现旧 hash 为 null 且 size/mtime 变了时，**强制补算 hash 并写回**（当前 `lib/snapshot.mjs:53-54` 已经在变更分支里这么做了，但只在「size 或 mtime 变了」时触发；未变但 hash 为 null 的文件永远不补）。

**设计补充**：`kb_check_changes` 在 `isFirst === false` 但检测到「hash 为 null 的条目数 > 0」时，做一次**补 hash 迁移**（只对 null 条目算 hash，不全量），并在返回里报 `hashMigrated: N`。成本可控（只算 null 的）。

---

## 7. 测试方案

### 7.1 测试基建

沿用现有模式：`node:test` + `fs.mkdtempSync(os.tmpdir())` fixture（参考 `test/prepare-integration.test.mjs:14-45`）。

新增 `test/autoupdate.test.mjs`，建议 5 个 fixture 工厂：

| fixture | 内容 | 用途 |
|---|---|---|
| `makeRepo()` | 空仓库 + wiki/ 骨架 | 基础 |
| `makeRepoWithCards()` | 3 张卡 + 2 页面，各有 source_files/cite | 影响分析 |
| `makeRepoWithSnapshot()` | 上一状态 + 预置快照 | 变更检测 |
| `makeDraft()` | 带 status:draft + evidence 的草稿 | 发布流程 |
| `makeCorruptSnapshot()` | 截断的 JSON 快照 | 恢复能力 |

### 7.2 核心用例（逐条对应任务书要求）

#### T1：改一个文件 → 索引是否更新

```
setup: makeRepoWithSnapshot()（快照含 a.mjs 的旧 size/mtime/hash）
act:   改 a.mjs 内容（size 变化）+ 调 kb_check_changes
assert:
  - result.changed === ["a.mjs"]
  - result.indexSynced === true
  - 向量库中 a.mjs 的 tokens 已更新（直接查 index.db）
  - result.affected.referencing 含引用 a.mjs 的产物
```

**边界补充 T1b**：改内容但 size 不变（如 `a` → `b`）→ 必须靠 hash 复核检出，`changed` 仍含 a.mjs。

**边界补充 T1c**：只 `touch`（mtime 变、内容不变）→ `changed` **为空**（hash 豁免，`lib/snapshot.mjs:56`）。

#### T2：删一个文件 → 索引是否清理

```
setup: 快照含 a.mjs/b.mjs，卡片 X 引用 [a.mjs, b.mjs]
act:   删 a.mjs + 调 kb_check_changes
assert:
  - result.removed === ["a.mjs"]
  - 向量库中 a.mjs 的 chunk 已删除（查 index.db）
  - result.affected.orphaned 含 X，shell === false，stillExists === ["b.mjs"]
```

**边界补充 T2b**：删 b.mjs 也删 a.mjs（全删）→ `orphaned` 里 X 的 `shell === true`（建议 kb_cleanup 归档）。

#### T3：移动一个文件 → 路径是否同步

```
setup: 快照含 lib/a.mjs（hash H），卡片 X 引用 lib/a.mjs
act:   mv lib/a.mjs lib/b.mjs（内容不变）+ 调 kb_check_changes
assert:
  - result.moved === [{ from: "lib/a.mjs", to: "lib/b.mjs" }]
  - result.added === [] 且 result.removed === []   ← 关键：不能退化为增删
  - result.moved[0].productsNeedUpdate 含 X
  - 向量库中 lib/b.mjs 存在、lib/a.mjs 不存在
```

**边界补充 T3b**：移动 + 改内容（hash 不同）→ hash 配对失败 → 退回 `added` + `removed`，**但必须给出提示**「疑似移动（路径相似但内容不同）」，不静默退化成增删。

#### T4：并发改 10 个文件 → 是否一致

```
setup: makeRepoWithSnapshot()，10 个文件各被 1 张卡引用
act:   同时改 10 个文件 + 调 kb_check_changes
assert:
  - result.changed.length === 10（一个不漏）
  - result.affected.referencing.length === 10
  - 向量库 chunks 表中这 10 个文件的 mtime 都是新的
  - 图谱 snap 表与当前文件集合一致
```

**边界补充 T4b（并发调用）**：两个 `kb_check_changes` 同时发起 → 一个成功、一个 `busy: true`；成功那个的 `changed` 完整。

#### T5：快照损坏恢复（**P0-2 修复后仍需补测**）

```
setup: 预置截断的 file-snapshot.json
act:   调 kb_check_changes
assert:
  - 不抛异常
  - result.first === true（退化为建基线）
  - result.snapshotCorrupt === true          ← 当前【失败】，见 G-B
  - result.warning 包含「解析失败」
  - 快照文件被重写为合法 JSON
```

**当前实测结果**：`{first:true, snapshotCorrupt:undefined, warning:undefined}` —— **断言不成立**。
修复代码在 `lib/tools/project.mjs:33-42` 已存在，但 `:73-75` 的 `isFirst` 提前 return 跳过了 `:103-104` 的附加。
**这条测试就是 G-B 的验收标准。**

#### T6：索引刷新失败（**P0-1 修复后的新语义**）

```
setup: 把 wiki/index/vector/v5/index.db 改成只读（chmod 444）
act:   改一个文件 + 调 kb_check_changes
assert:
  - result.isError === true                 ← 修复后返回 fail，不是 ok
  - error 文本含「快照未推进」
  - detail 字段说明原因
  - recovery 字段给出「kb_index 全量重建」指引
  - wiki/.meta/file-snapshot.json 未变（仍是旧内容）  ← 核心断言
act2:  恢复权限 + 再调一次
assert2:
  - 这次成功，result.ok
  - 正式快照已更新
  - 那批变更被重新检测到（不是「无变更」）  ← 证明没丢
```

**与第 1 版的差异**：原设计断言 `pendingRefresh: true` + `file-snapshot.pending.json` 存在。**修复后的实现不需要 pending 文件**——快照「没推进」本身就是待办标记（§6.5 已论证）。测试改为断言「返回 fail + 快照未变 + 重试能补上」。

#### T6b：纯新增文件也必须刷新索引（**G-A 验收**）

```
setup: 建基线（含 a.js），新增 b.js（不改 a.js）
act:   kb_check_changes
assert:
  - result.added === ["src/b.js"]
  - result.indexSynced === true             ← 当前【失败】
  - 向量索引含 b.js
act2:  再调一次
assert2:
  - added === []（已处理过）
  - 索引中 b.js 的 token 存在               ← 证明没丢
```

**当前实测结果**：`added:["src/b.js"]`、`indexSynced:false`，且快照已推进 → 第二次 `added:[]` → **变更永久丢失**。

#### T7：知识影响分析的三条判据

```
setup: 卡片 A 引用 src1（src1 比 A 新）→ 应进 possibly_stale
       卡片 B 引用 src2（src2 比 B 旧）→ 不进 possibly_stale
       卡片 C 引用 [src3, src4]，删 src3 → 应进 orphaned（shell:false）
       新增 src5 无任何产物引用 → 应进 uncovered
act:   kb_check_changes
assert:
  - possibly_stale 只含 A，evidence.kind === "source_newer_than_knowledge"
  - possibly_stale **不含** B（B 的依据比 B 旧，不算过期）
  - orphaned 含 C，stillExists === ["src4"]
  - uncovered 含 src5
```

**反例钉死（任务书红线）**：卡片 D 的路径名含「config」，但 source_files 没引用 config.mjs；改了 config.mjs → **D 不得出现在任何 affected 分类里**。这条测试直接防「凭文件名相似认定过期」。

#### T8：草稿发布

```
setup: 生成草稿（status:draft, evidence 含 src1 的 sha256）
act1:  改 src1 后发布 → 
assert1: ok === false, code === "evidence_stale"（源码变了，草稿过时）
act2:  不改 src1 直接发布 →
assert2: ok === true, 正式产物存在, 草稿已归档, .bak 已生成
```

### 7.3 测试与既有测试的关系

- **全部新增**，不改现有测试（`kb_check_changes` 的旧字段保留，向后兼容）。
- **当前基线 163 项**（原 159 + 本轮 P0 修复的 4 项，见 `test/check-changes-consistency.test.mjs`）。
- **已有覆盖**（P0 修复带来的）：autoRefresh 的 synced/skipped 区分、pipeline skipped 语义不被吞、快照原子写不留 tmp、索引失败时不推进快照。
- **仍需补**：T5（G-B）、T6（新 fail 语义的完整断言）、T6b（G-A）。
- 建议顺序：**先补 T6b/T5（当前失败的断言）→ T1/T2（基础）→ T3（移动）→ T7/T8（新能力）**。

> ⚠️ 注意 `test/check-changes-consistency.test.mjs:69-90`（索引刷新失败那条）的断言是**宽松的**：
> 它只断言 `synced`/`skipped` 类型正确、两者不同时为 true，并**没有**断言「快照未被推进」。
> 而「快照未推进」才是 P0-1 的真正不变量。建议把 T6 的 `file-snapshot.json 未变` 断言补进该测试。

---

## 8. 分步实施建议（**P0 修复后重新评估**）

### 8.1 重新评估：「P2-A 必须最先做」还成立吗？

**不成立了。** 第 1 版把「两阶段快照 + 原子写 + 锁 + 损坏报告」打包成 P2-A 并列为最高优先级，前提是 P0-1 未修。现在逐项重估：

| 原 P2-A 子项 | 状态 | 还需做吗 | 优先级 |
|---|---|---|---|
| 顺序反转（先刷新索引、失败不推进） | ✅ **已修**（`lib/tools/project.mjs:51-66`） | 否 | — |
| 原子写（tmp + rename） | ✅ **已修**（`:69-72`） | 否 | — |
| 损坏报告 | ⚠️ **代码已写但被提前 return 吞掉**（G-B） | 是，**1 行改动** | **P2-A′** |
| 两阶段 pending 文件 | ❌ 原计划 | **不需要**（§6.5：快照未推进已是待办标记） | 取消 |
| 并发锁 | ❌ 未做 | 是，但**低价值** | **P2-G（可选）** |
| **`added` 纳入保护（G-A）** | ❌ **修复时遗漏** | 是 | **P2-A′（最高）** |

**结论**：P2-A 从「一个大阶段」缩成 **P2-A′：两个小补丁**（G-A 一行 + G-B 一行）+ 两条测试。工作量从「新增 `lib/snapshot-io.mjs` + 拆文件」降到**两处一行改动**。

**为什么 G-A 仍应最先做**：它的危害与 P0-1 完全同级（变更永久丢失），而且**触发条件比 P0-1 宽松得多**——P0-1 要撞 5 秒限频窗口，G-A 只要是「只新增文件、不改已有文件」就触发。而「新增文件」恰恰是最常见的开发动作（新建模块、新建测试）。所以**它比原 P0-1 更容易踩到**。

### 8.2 更新后的阶段划分

| 阶段 | 内容 | 改动量 | 新增测试 | 优先级 |
|---|---|---|---|---|
| **P2-A′** | **G-A**：`hasDiffEarly`/`hasDiff` 纳入 `added`；**G-B**：`snapshotCorrupt` 附加到 `isFirst` 分支 | **2 处一行改动** | T6b、T5 | **最高** |
| **P2-B** | 移动识别（hash 配对） | `lib/snapshot.mjs`、`lib/products.mjs` | T3 | 高 |
| **P2-C** | 知识影响分析四分类（G-1） | 新增 `lib/impact.mjs`（≤200 行） | T1、T2、T7 | 高 |
| **P2-D** | knowledge-state.json | 新增 `lib/knowledge-state.mjs` | T7 补充 | 中 |
| **P2-E** | 草稿机制 + `kb_publish_draft` | 新增 `lib/draft.mjs` 等 | T8 | 中 |
| **P2-F** | `kb_prepare` 兜底提示 + `kb_index` verify | `lib/prepare/index.mjs`、`lib/tools/search.mjs` | 新增 | 低 |
| **P2-G** | 并发锁（**可选**，等触发条件出现） | `lib/tools/project.mjs` | T4b | **最低** |

### 8.3 关键约束（给实施者的提醒）

1. **P2-A′ 仍应最先做，但理由变了**：不再是「快照不可信」，而是「**G-A 的触发条件比原 P0-1 更常见**」。两处一行改动，成本极低。
2. **原「两阶段 pending 文件」方案取消**——修复后的顺序反转已用「快照状态」替代了「pending 文件」，再引入 pending 是重复建设。
2. **每阶段结束跑 `npm test`**，159 个既有测试必须保持全绿。
3. **文件 200/240 死线**。`lib/snapshot.mjs` 当前 64 行；`lib/tools/project.mjs` 已从 132 涨到 **166 行**（P0 修复加了 34 行）。加移动配对后 project.mjs 会继续涨，**建议把 `kb_check_changes` 的处理器体拆到独立模块**（如 `lib/tools/check-changes.mjs`），而不是等超 200 再拆。`snapshot-io.mjs` 的拆分建议**取消**——原子写已内联 4 行，不值得单开文件。
4. **不引入新依赖**。锁用 `fs.writeFile({flag:"wx"})`，配对用已有 hash，全部原生。
5. **`kb_check_changes` 的旧返回字段一个都不能删**。AGENTS.md §2.3 和多个 skill 已引用 `affected`。
6. **注释用中文**，与现有代码风格一致。

### 不做的事（明确记录，防后续误加）

- ❌ 不引入 watcher / chokidar / inotify
- ❌ 不引入定时器 / cron
- ❌ 不引入文件锁库（proper-lockfile 等）
- ❌ 不把图谱改成增量重建
- ❌ 不引入 git 作为变更检测主数据源
- ❌ 不让 `kb_check_changes` 自动发布知识（发布必须显式调用）
- ❌ 不新建 `kb_impact` / `kb_verify` / `kb_draft_list`（与现有工具数据源重合）
- ❌ **不引入 `file-snapshot.pending.json` 两阶段方案**（原设计，已因顺序反转而多余）

---

## 附录 A：审计证据清单（第 1 版，修复前）

| 结论 | 验证方法 | 结果 |
|---|---|---|
| 无文件监听 | `grep 'fs\.watch|chokidar|watchFile|inotify'` 全仓 | 零命中 |
| 无定时器 | `grep 'setInterval|setTimeout|cron|schedule'` lib/ | 零命中 |
| 无 git hook | `ls .git/hooks/` | 14 个 .sample，无生效 |
| 无项目注册表 | `grep 'KNOWN_PROJECTS|projects[:=]'` lib/ | 零命中 |
| 无锁 | `grep 'lock|mutex|flock'` lib/ | 零命中（只匹配无关词） |
| 快照不含 wiki/ | 解析 77 条目 | wiki/ 前缀 0 条 |
| 快照与磁盘已滞后 | 对比 size | 8 个文件不一致（AGENTS.md 5213→6402 等），23 个新文件未进快照 |
| 快照写非原子 | 读 `lib/tools/project.mjs:41` | `fs.writeFile` 直接覆盖，非 tmp+rename |
| 快照先于索引刷新 | 读 `lib/tools/project.mjs:39-41, 65-67` | compare → 写快照 → autoRefresh |
| 服务单进程长驻 | `ps -p 474` | PID 474，ELAPSED 9-10:35，RSS 221MB |
| 向量真增量 | 读 `vector.js:65-100` | mtime 跳过 + upsert + del |
| 图谱全量 | 读 `lib/graph/build.mjs:19-28` | unchanged 短路，有变更即重建 |
| 测试总数 | `grep -c '^test('` test/*.mjs | 159（修复前） |

> 本附录保留第 1 版（P0 修复前）的原始证据，用于对照。修复后的复测证据见附录 B。

---

## 附录 B：P0 修复后的复测证据

### B.1 代码核对（逐行确认修复已落地）

| 修复项 | 位置 | 核对结果 |
|---|---|---|
| autoRefresh 返回 `{synced, skipped}` | `lib/tools/context.mjs:27-34` | ✅ `synced: r.ok === true && r.skipped !== true` |
| 顺序反转（先刷新后落盘） | `lib/tools/project.mjs:51-66` | ✅ `autoRefresh(force:true)` 在 `rename` 之前 |
| 失败不推进快照 | `lib/tools/project.mjs:58-66` | ✅ `return fail(...)` 在写快照之前 |
| 快照原子写 | `lib/tools/project.mjs:69-72` | ✅ `tmp + rename` |
| 损坏区分 ENOENT | `lib/tools/project.mjs:33-42` | ✅ 外层 `e.code !== "ENOENT"` 才判损坏 |
| 损坏警告附加 | `lib/tools/project.mjs:103-104` | ⚠️ 存在但被 `:73-75` 提前 return 跳过（G-B） |

### B.2 快照滞后复测（只读，未写任何项目）

```
/root/wiki-knowledge-graph:
  快照条目 77 | 快照 mtime 2026-12-01T05:41:31Z | 磁盘源码 102
  未进快照 25 → 全部 mtime 晚于快照 → 正常滞后
  size 不符 10 → 全部 mtime 晚于快照 → 正常滞后
  mtime 早于快照却未记录: 0 → 无异常滞后

/root/yiqi-panel（只读）:
  快照条目 138 | 磁盘源码 138 | 新增 0 | 修改 0 | 删除 0 → 完全同步

/root/yz, /root/yz.yiqion.cn: 目录不存在（未部署）
```

### B.3 时序交叉验证（P0-1 已消除的直接证据）

```
快照 mtime:    2026-12-01T05:41:31.062Z
索引 db mtime: 2026-12-01T05:41:31.148Z   ← 晚于快照 86ms（正确时序）
图谱 db mtime: 2026-12-01T05:41:33.995Z   ← 晚于快照 2.9s
快照与索引 mtime 不一致的文件数: 0
```

修复前是「快照先写、索引后刷」→ 快照 mtime 应**早于**索引；现在是索引早于快照，方向已纠正。

### B.4 两个缺口的最小复现（临时 fixture，已清理）

**G-A：纯新增文件不触发索引刷新**

```
建基线（含 src/a.js）→ 新增 src/b.js → kb_check_changes
输出: added=["src/b.js"], changed=[], indexSynced=false
快照是否含 b.js: true（推进了）
索引是否含 b.js: false
第二次 kb_check_changes: added=[], changed=[]
→ 变更永久丢失
```

**G-B：快照损坏警告被丢弃**

```
写入非法 JSON 快照 → kb_check_changes
输出: {first:true, snapshotCorrupt:undefined, warning:undefined}
→ 修复代码存在，但对调用方不可见
```

### B.5 测试基线

```
grep -c '^test(' test/*.mjs → 合计 163
  check-changes-consistency.test.mjs: 4（本轮新增）
  其余 16 个文件: 159
```

### B.6 复核中发现的既有测试薄弱点

`test/check-changes-consistency.test.mjs:69-90`（「索引刷新失败时不能推进快照」）：
- 实际断言的是 `synced`/`skipped` 的类型与互斥性，**没有断言 `file-snapshot.json` 未变**。
- 而「快照未推进」才是 P0-1 的核心不变量。
- 建议把 T6 的「快照文件未变」断言补进这条测试，否则该测试改名更准确：它测的是 `autoRefresh` 语义自洽，不是快照推进保护。

---

## 9. 第 2 版修订说明

本版相对第 1 版的改动（全部基于 P0 修复后的实际代码复核，非推测）：

| 章节 | 改动 |
|---|---|
| 头部 | 基线更新为「HEAD `1d009f0` + 未提交的 P0 修复」，测试数 159 → **163** |
| §1.2 | 「快照并发写」从「会坏」改为「部分修复（原子写已加，锁未加）」；「失败能恢复」改为「已修主路径」 |
| §1.3 | 三条 P0 全部标注 ✅ 已修复，写明修复位置与方式；P0-3 编号统一为「快照非原子」 |
| **§1.5（新增）** | **G-A（纯新增不刷新索引）与 G-B（损坏警告被丢弃）两个新发现缺口** |
| **§1.6（新增）** | **快照滞后复核结论：全部为正常滞后，yiqi-panel 138/138 完全同步** |
| §2.1(e) | 补修复后代码 + 并发风险实测评估表 |
| §2.1(f) | 表格改为「修复前 / 修复后 / 现状判定」三列 |
| **§2.1(h)（新增）** | 修复后执行顺序全貌，标出两个缺口所在步骤 |
| §2.3 | 编号统一为 G-1 |
| §6.5 | 论证**两阶段 pending 方案已不需要**（快照未推进即待办标记） |
| §6.6 | 并发锁**降级为 P2-G 可选**，附风险评估 |
| §7.2 T5/T6 | 按修复后语义重写；新增 **T6b（G-A 验收）** |
| §7.3 | 基线 163；指出既有测试的断言薄弱点 |
| **§8.1（新增）** | **重新评估：「P2-A 必须最先做」不再成立**，附逐项重估表 |
| §8.2 | P2-A 缩为 **P2-A′（两处一行改动）**；新增 P2-G |
| 附录 | 拆为附录 A（修复前证据）+ **附录 B（修复后复测证据）** |

**第 1 版中被本版推翻的两个判断**（如实记录）：

1. **「两阶段 pending 文件是必需的」** —— 错。顺序反转后，「快照未推进」本身就是待办标记，pending 是重复建设。
2. **「8 个文件 size 不符、23 个新文件未进快照」是异常** —— 错。复核确认全部为正常滞后（mtime 均晚于快照），且与 P0-1 无关。

**第 1 版中被本版强化的判断**：

1. 「P0-1 是数据静默丢失」—— 正确，lead 已独立复现并修复。
2. 「P2-A 必须最先做」—— 结论仍成立，但**理由和范围都变了**：范围从「一个大阶段」缩到「两处一行」，理由从「快照不可信」变成「G-A 比原 P0-1 更易触发」。
