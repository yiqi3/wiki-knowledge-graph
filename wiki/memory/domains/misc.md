## 源码集合的单一来源
- **结论**：「什么算源码」只允许 lib/source-set.mjs 一处定义（目录忽略 + 扩展名白名单 + 敏感路径），snapshot 与 products 的 collectSourceFiles 都必须调 collectSourceSet；vector-collect 的 skipReason 是「能否进检索库」的额外规则，不可与「是否源码」合并。
- **依据**：api.yiqion.cn 2026-12-01 实测：三处各维护一套口径，snapshot 与 products 缺扩展名/敏感过滤，runtime/.gocache 的 7857 个 Go 编译缓存进了基线与覆盖率分母（8804 条里真实源码 882 条），覆盖率 1.3% 而真实 12.6%。收成单一来源后两处逐位一致。
- **文件**：lib/source-set.mjs
- **文件**：lib/snapshot.mjs
- **文件**：lib/products.mjs
- **文件**：lib/vector-collect.mjs
- **更新**：2026-12-01
