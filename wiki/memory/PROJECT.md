## 知识库版本跟踪
- **结论**：wiki/ 内容（content/knowledge/memory）是长期积累的经验习惯，必须纳入 git 跟踪，禁止按运行/安装产物排除；仅 wiki/index/ 派生索引可视噪音决定忽略。
- **依据**：项目约定：AGENTS.md 项目约束 + wiki-knowledge 技能「版本跟踪规约」+ code-review 第〇步例外条款
- **更新**：2026-09-20

## 端口分流与 80 端口红线
- **结论**：服务器局域网 IP 下多项目靠端口分流，80 端口已有归属项目；开发/测试只准用项目专属端口访问，禁止把开发项目绑到 80 或其他被占端口。
- **依据**：用户口述环境事实：局域网同一 IP 多项目靠端口分流，80 属于既有项目，开发绑 80 会顶掉原项目
- **更新**：2026-09-22

## 记忆写入必须精确修改
- **要点**：记忆改写一律走 `kb_memory_write` 的 edits 精确修改通道——只动命中的整行、未命中内容逐字节不动、原子写 + 写前 .bak + 返回变更清单；禁止整段/整份重写记忆文件
- **要点**：新旧结论冲突由调用方 AI 自行整合（旧内容里仍成立的留下、被推翻的删掉），一次 edits 给全、一遍过；不再依赖「已废弃」划线墓碑
- **要点**：find 必须整行完全一致且全文唯一；命中 0 行/≥2 行整批拒绝并返回候选行。一个主题下用多行 `- **要点**：` 展开；GLOBAL 每个项目条目只保留一行 `- **结论**：`（多行会被多项目解析当成新条目）
- **依据**：memory-edit.js + index.js kb_memory_write（2026-10-10）
- **更新**：2026-10-10

## 记忆格式契约
- **结论**：记忆条目是「## 主题」块：块内 - **结论** / - **依据** / - **文件**（相对仓库根，一行一个，可选 #sha256=）/ - **标签** / - **更新**。过期只按依据文件判：全不存在才替换，仍在则冲突并存，无依据声明则拒写并返回 NEEDS_REVIEW。禁止写「已废弃」划线墓碑。
- **文件**：lib/memory-expiry.mjs
- **文件**：lib/memory.mjs
- **更新**：2026-11-17

## 源码集合的单一来源
- **结论**：「什么算源码」只允许 lib/source-set.mjs 一处定义（目录忽略 + 扩展名白名单 + 敏感路径），snapshot 与 products 的 collectSourceFiles 都必须调 collectSourceSet；vector-collect 的 skipReason 是「能否进检索库」的额外规则，不可与「是否源码」合并。
- **依据**：api.yiqion.cn 2026-12-01 实测：三处各维护一套口径，snapshot 与 products 缺扩展名/敏感过滤，runtime/.gocache 的 7857 个 Go 编译缓存进了基线与覆盖率分母（8804 条里真实源码 882 条），覆盖率 1.3% 而真实 12.6%。收成单一来源后两处逐位一致。
- **文件**：lib/source-set.mjs
- **文件**：lib/snapshot.mjs
- **文件**：lib/products.mjs
- **文件**：lib/vector-collect.mjs
- **更新**：2026-12-01

## 快照口径迁移不得报成删除
- **结论**：过滤规则收紧后，旧快照里已有的非源码条目必须在比对前剔除（migrateSnapshot）并如实报出 snapshotMigrated，绝不能落进 removed；否则用户会看到一次「删了上万个文件」的假变更，且无法区分「真删了」与「口径变了」。
- **依据**：实测：拿新口径 newSnap 直接比对旧口径 oldSnap 时 removed 达 8803 条（全部是 runtime/ 垃圾）。改为比对前迁移后 removed 为 0，snapshotMigrated 如实报出剔除数。
- **文件**：lib/snapshot-store.mjs
- **文件**：lib/tools/changes.mjs
- **文件**：test/snapshot-migration.test.mjs
- **更新**：2026-12-01

## 过滤口径收紧必须清理存量索引
- **结论**：skipReason/过滤规则收紧后，增量索引必须主动清理「已存在但按当前口径不该索引」的存量条目；只删「本次点名且已消失」会让未被点名的脏数据永久污染检索，且表现为指标假降（MRR 0.767→0.658）而非报错。
- **依据**：test/fixtures/eval-queries.json 在 456690d 加 test_fixture 规则后仍留在索引里（增量只删点名且消失的条目）。删该 chunk 后 MRR 立刻从 0.658 恢复 0.767，证明指标失真源自存量脏数据。已在 vector-index.mjs 补幂等清理并单列 staleSkipped 计数。
- **文件**：lib/vector-index.mjs
- **文件**：lib/vector-collect.mjs
- **文件**：test/index-stale-cleanup.test.mjs
- **更新**：2026-12-01
