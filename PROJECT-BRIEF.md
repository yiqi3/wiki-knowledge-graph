# Repo Wiki 项目交接说明（给其他 AI 的详细版）

## 一、这是什么

Repo Wiki 是一个本地 MCP 服务器，为代码仓库生成并持续维护知识库，供 AI 编码代理检索。
关键词：Repo Wiki、wiki 知识图谱、kb_* 工具、知识卡片、长期记忆、知识图谱、混合检索。

它不调用外部 AI 服务，所有逻辑都在本机 Node 进程里。

## 二、运行形态

- 仓库根：/root/wiki-knowledge-graph
- 入口：server.mjs，也可 stdio 方式由 MCP 客户端拉起
- 当前运行方式：systemd 服务 wiki-web，监听 0.0.0.0:9112（MCP HTTP endpoint /mcp）
- 另有一个 Web UI 命令：wiki web（跟随项目目录前台启动）
- Node：v26.13.0（package.json 声明 >=22）
- 主要依赖：@modelcontextprotocol/sdk、@huggingface/transformers、fast-glob、js-yaml；向量库用 node:sqlite
- 测试：node --test，共 68 个测试文件、389 项

## 三、知识库数据布局

- wiki/knowledge/zh/**：知识卡片（带 source_files 溯源）
- wiki/zh/content/**：Repo Wiki 页面
- wiki/memory/PROJECT.md 和全局记忆：项目级/用户级长期记忆
- wiki/index/vector/：向量索引（可重建的派生产物）
- wiki/index/graph/：知识图谱（可重建的派生产物）
- .cache/hf/：语义模型缓存（bge-small-zh-v1.5，91MB，不入库）

## 四、工具清单（19 个 MCP 工具）

- 项目/知识写入：kb_init、kb_scan_project、kb_write_card、kb_write_wiki、kb_write_index_yaml、kb_write_module_yaml、kb_check_changes
- 检索/索引：kb_search、kb_prepare、kb_read_knowledge、kb_index、kb_graph_query、kb_stats、kb_cleanup、kb_rollback
- 长期记忆：kb_memory_read、kb_memory_write、kb_memory_conflicts、kb_memory_merge

## 五、核心设计思路

1. 图谱是索引，源码是事实：检索告诉你「去看哪里」，行号要用 grep/read 回填确认。
2. 写入类工具会触发索引刷新；当前有重活闸门（lib/concurrency.mjs 的 heavyGate），同一项目同一时刻只跑一个刷新/建图/kb_index 整次执行，前一个失败也不堵后面的等待者。
3. 语义检索是可降级增强：embedder 加载失败或向量不齐时退回纯词袋，主流程不报错。
4. 向量统一二进制存储 + 预计算词频；分批提交（16 条一批）实现断点接续。
5. 快照比对负责变更检测，索引刷新以检测结果为准，快照推进前必须先确认刷新成功。
6. 知识产物（卡片/页面/记忆）与派生产物（wiki/index）分开；卡片用 source_files 反向映射受影响产物。

## 六、最近一轮改动（2026-12-19，提交 023dfdb、f65eb5b）

背景：用户反馈大项目一执行功能后 AI 卡死。排查发现三层问题：

1. 语义模型在 transformers.js 下默认占满所有 CPU 核，16 核机器上批量向量化会把整台机器拖满。
2. 多个工具调用会同时触发索引刷新和建图，互相叠加。
3. 每次检索都会打一行「检索增强已就绪」，看起来像反复初始化。

已做改动：

- embedding.js：加载 pipeline 时传 session_options，intraOpNumThreads 限制为 2（WIKI_EMBED_THREADS 可调），interOpNumThreads 为 1。
- lib/concurrency.mjs：新增 heavyGate(targetPath)，按项目根串行排队，前一个任务失败不会堵死等待链。
- pipeline.js：refresh 整次（向量刷新 + 建图）进同一道闸门。
- lib/tools/search.mjs：kb_index 整次执行也进同一道闸门。
- lib/tools/schema-search.mjs：补上 kb_index 的 confirm 参数声明（此前代码在用但 schema 未声明）。
- vector.js：就绪日志只在 embedder 首次加载成功时打一次。
- 同步更新 4 张受影响知识卡片，并新增 2 条闸门测试。

明确未做到「一劳永逸」：闸门只保证同一项目的重活不叠加；同机其他项目/服务仍可能争抢资源。

## 七、已知测试状态

- 定向测试（冒烟、预检、刷新、一致性、图谱完整性）全部通过。
- 全量 389 项中 388 项通过，1 项失败：检索质量基线 MRR 实际 0.695、低于 0.7。
- 该失败在改动前 HEAD 上同样能复现，不是本次改动引入；按规则没有下调测试门槛。

## 八、目前已遇到的坑/约束（改之前必须先理解）

1. 不要把语义向量当必需：模型缺失/下载失败/向量不齐都必须降级为纯词袋，不能报错中断。
2. 向量不齐时整次放弃语义融合，不做部分融合，否则 hitRate 会从 0.9 掉到 0.1。
3. 语义只负责在词袋存活集内重排，不拥有否决权；顺序是先 applyScoreFloor，再 mixSemantic。
4. 快照推进前必须先确认索引刷新成功；否则下一次检测会认为没有变更，变更永久丢失。
5. 旧快照可能混着旧口径的运行时垃圾，比对前必须先 migrateSnapshot，否则会报成大量假变更。
6. 大库返回体必须截断清单：DEFAULT_LIMIT 和 DRIFT_LIST_LIMIT 都是 50，总数用 *Total 字段如实给出。
7. 路径安全：涉及用户输入的路径要 path.resolve + path.relative + fs.realpath 三重校验，防越界和符号链接逃逸。
8. 文件行数上限：目标 200 行、死线 240 行；单段连续注释不超过 5 行。
9. Windows 兼容：模型缓存路径必须用 fileURLToPath；路径统一归一化成正斜杠；属主类测试在 Windows 会跳过。
10. 没有文件 watcher：变更检测靠 git hook、写入类工具或客户端调用 kb_check_changes，不会主动盯盘。

## 九、推测可能遇到的问题（接手前先想清楚）

1. **线程数配置不当**：WIKI_EMBED_THREADS 设太大仍会占满 CPU；设太小语义批量向量化会变慢。改参数要先测。
2. **闸门排队过久**：同一项目的刷新/建图/kb_index 串行后，如果前一个卡住（例如模型下载卡死、磁盘慢），后面调用会一直等待，表现像无响应。需要确认超时和取消策略。
3. **长任务不释放锁**：heavyGate 只按项目根排队，没有超时断开；异常路径如果走到不释放的 Promise，会让该项目后续重活一直排队。
4. **跨项目资源争抢**：闸门是按项目的，多个项目同时跑仍可能把整机 CPU 占满，AI 仍会感觉卡。
5. **全量刷新性能**：1500 个文件的仓库首次建库约 90 秒；期间 stdio/HTTP 客户端可能超时，需要客户端侧超时足够长，或派子代理。
6. **模型重复加载**：embedding.js 只缓存成功结果，失败会重探；如果网络持续波动，会出现反复探测日志。
7. **知识库漂移检测开销**：detectDrift 挂在每次 kb_search 上，大仓库每次检索都会做一遍源码收集和快照比对，需关注耗时。
8. **覆盖率分母口径**：两个集合分别用于空壳判定和覆盖率统计，不能合并；合并会让统计或空壳判定出错。
9. **测试基线脆弱**：检索质量基线受模型和语料影响，当前 MRR 已经差 0.005 未达 0.7；新改动可能让这条先挂，需要先确认是不是回归。
10. **Windows 与 Linux 差异**：路径分隔符、属主检查 skip、npm.ps1、符号链接权限、模型缓存路径都是历史踩过的坑。
11. **预处理文档可能过期**：README、AGENTS.md、IMPROVEMENTS.md、适配报告.md、docs/ 是不同时间写的；与源码冲突时以源码和测试为准。

## 十、关键文件入口

- server.mjs：MCP 注册与 HTTP/stdio 启动
- lib/http.mjs：JSON-RPC 请求处理与端口监听
- vector.js：检索入口与 ensureFresh 转发
- embedding.js：embedder 探测和线程上限
- pipeline.js：刷新编排（闸门在这里）
- lib/concurrency.mjs：mapPool + heavyGate
- lib/tools/：各域工具处理器
- lib/prepare/：kb_prepare 的编排、候选、预算、gap、drift
- lib/graph/：知识图谱收集/抽取/建图/查询
- lib/vector-*.mjs：向量存储、索引、打分、语义融合
- lib/source-set.mjs：源码集合与覆盖率分母的唯一来源
- lib/paths.mjs：知识库目录布局的单一来源
- test/*.test.mjs：68 个测试文件

## 十一、常用命令

```bash
cd /root/wiki-knowledge-graph
npm test                         # 全量测试
node --test test/xxx.test.mjs   # 单文件测试
node --check 文件名              # 语法检查
git log --oneline -10           # 最近提交
systemctl status wiki-web       # MCP 服务状态
journalctl -u wiki-web -n 20    # 服务日志
ss -tln | grep 9112             # 端口监听
```
