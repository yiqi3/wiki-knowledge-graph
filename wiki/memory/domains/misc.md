## 源码集合的单一来源
- **结论**：「什么算源码」只允许 lib/source-set.mjs 一处定义（目录忽略 + 扩展名白名单 + 敏感路径），snapshot 与 products 的 collectSourceFiles 都必须调 collectSourceSet；vector-collect 的 skipReason 是「能否进检索库」的额外规则，不可与「是否源码」合并。
- **依据**：api.yiqion.cn 2026-12-01 实测：三处各维护一套口径，snapshot 与 products 缺扩展名/敏感过滤，runtime/.gocache 的 7857 个 Go 编译缓存进了基线与覆盖率分母（8804 条里真实源码 882 条），覆盖率 1.3% 而真实 12.6%。收成单一来源后两处逐位一致。
- **文件**：lib/source-set.mjs
- **文件**：lib/snapshot.mjs
- **文件**：lib/products.mjs
- **文件**：lib/vector-collect.mjs
- **更新**：2026-12-01

## 写文件必须保持属主
- **结论**：服务以 root 运行而项目目录属主是 www 时，任何写路径（writeProtected / atomicWrite / writeSnapshot）都必须在落盘时保持原属主，否则文件变 root:root，www 读不到也改不了；atomicWrite 必须在 rename 之前给 tmp 设属主，rename 后再 chown 是白做。
- **依据**：2026-12-02 实测：kb_memory_write 后 api.yiqion.cn 的 wiki/memory/PROJECT.md 变 root:root 而 .bak 仍是 www，两条写路径各自为政。三条路径统一改走 lib/owner.mjs 后正文/bak/domains 全部保持 www:www。
- **文件**：lib/owner.mjs
- **文件**：lib/write.mjs
- **文件**：memory-edit.js
- **文件**：lib/snapshot-store.mjs
- **更新**：2026-12-01

## 属主恢复验证
- **结论**：临时条目：验证工具仓库属主恢复为 root 后，写入逻辑仍沿用原属主不变。
- **依据**：自动化验证。
- **更新**：2026-12-01
