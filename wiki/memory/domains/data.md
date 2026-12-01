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
