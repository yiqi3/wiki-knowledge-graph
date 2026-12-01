## 快照口径迁移不得报成删除
- **结论**：过滤规则收紧后，旧快照里已有的非源码条目必须在比对前剔除（migrateSnapshot）并如实报出 snapshotMigrated，绝不能落进 removed；否则用户会看到一次「删了上万个文件」的假变更，且无法区分「真删了」与「口径变了」。
- **依据**：实测：拿新口径 newSnap 直接比对旧口径 oldSnap 时 removed 达 8803 条（全部是 runtime/ 垃圾）。改为比对前迁移后 removed 为 0，snapshotMigrated 如实报出剔除数。
- **文件**：lib/snapshot-store.mjs
- **文件**：lib/tools/changes.mjs
- **文件**：test/snapshot-migration.test.mjs
- **更新**：2026-12-01
