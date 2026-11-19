---
name: wiki-knowledge
description: 用 opencode 自己为当前代码仓库生成 Repo Wiki 知识中心——Repo Wiki、知识卡片（架构/规约/技术栈）与长期记忆。Use when the user asks to 生成/更新/重建 wiki、知识卡片、记忆、知识中心。
---

# Repo Wiki 知识中心生成器（Repo Wiki + 知识卡片 + 记忆）

本 skill 由你（AI agent）自己读代码、自己写文档，为当前仓库生成并维护 Repo Wiki 知识中心，不依赖任何付费订阅。（概念启发自 Quest 知识引擎。）

## 目标产物

在仓库根目录下生成 `wiki/`，包含三大块：

1. **Repo Wiki** — 按主题分类的结构化文档（`wiki/{lang}/content/**/*.md`）
2. **知识卡片** — 从代码提炼的高密度知识单元（`wiki/knowledge/{lang}/**`），含 `_index.yaml` / `_module.yaml` / 卡片正文
3. **长期记忆** — 项目级 + 用户级约定沉淀（`wiki/memory/`），每次会话自动加载

## 前置检查

- 必须能确定仓库根目录（`.git` 所在目录）。若当前工作目录不是根，先 `git rev-parse --show-toplevel` 找到它。本 skill 的所有输出都以**仓库根**为基准。
- 默认语言中文（`zh`）。若用户要求英文，用 `en`；两者可并存。

---

## 〇-A、主动使用模式（理解项目时，对话中自动触发）

本技能不仅是「生成/更新知识库」的流程文档，也是**理解项目的默认路径**。以下行为在每次会话中自动执行，**不等用户要求**：

1. **会话开始**：`kb_memory_read(targetPath=<仓库根>)` **只加载目录**（各节 topic + 更新日期 + 体量 + 一行摘要），继承"有哪些既往结论"；**不要**加 `full:true` 全量拉正文。真正要引用某条结论时，再带 `query`（+`topic`）读那一节——记忆按需取用，避免上下文爆炸
2. **涉及项目理解的任务**：从用户请求提取关键词（模块名 / 文件路径 / 业务概念 / 表名 / 接口名）→ `kb_search` 检索知识库 + 卡片 + 记忆 + 源码
3. **命中**：先读命中内容理解（必要时 `kb_read_knowledge` 读全文、`kb_graph_query` 查模块关系），再动手
4. **未命中 → 知识库自生长**（没有就创建，缺了就拓展）：
   - 知识库不存在（仓库无 `wiki/`）→ 主动创建：`kb_init` + `kb_scan_project` 规划模块树 → `kb_write_index_yaml` / `kb_write_module_yaml` / `kb_write_card` / `kb_write_wiki` → `kb_index` 建索引
   - 知识库存在但缺该词、且代码里有 → 增量拓展：`kb_check_changes` 定位新增/变更源码 → 只补缺失的卡片/页面（`kb_write_card` / `kb_write_wiki`），索引写入时自动刷新
   - 代码里也没有 → 不凭空创建，询问用户确认
5. **增量纪律**：单轮对单个关键词最多检索/拓展一次（MCP 有成本）；先 `kb_scan_project` 规划模块树再写入，避免碎片化；只沉淀值得复用的结论（`kb_memory_write` 去重合并），不写对话日志；以增量为主，避免每轮全量重建 `kb_index`
6. **不触发**：闲聊、纯样式微调等不涉及项目理解的任务
7. **沉淀**：产出重要架构结论/踩坑/约定 → `kb_memory_write`，供下次复用。**新旧结论冲突时走 `edits` 精确修改通道**：自己判断旧内容里哪些仍成立（留下）、哪些被推翻（删掉），用 `replace`/`delete`/`insertBefore`/`insertAfter`/`append` 一次给全、一遍过；只动命中的整行，未命中内容逐字节不动。`find` 必须与文件里该行完全一致且全文唯一，否则整批拒绝不改文件（会返回候选行让你改 find）——严禁整段/整份重写记忆文件
8. **记忆必须带依据**：写 `kb_memory_write` 时用 `sources` 声明依据文件（相对仓库根，落在 `- **文件**：` 行），可选 `#sha256=<hex>` 做内容级校验。工具只按证据做两件事：旧依据**全部消失** → 直接替换；依据仍在但**已变 / 未声明哈希** → **拒绝写入**并返回 `NEEDS_REVIEW`（附旧结论与依据状态）。这时**由你读代码裁决**：仍成立 → 用 `edits` 改写或补依据；已推翻 → 用 `edits` 的 `replace`/`delete` 改掉或删掉旧行再重写。**禁止让两条矛盾结论并存**，也不要写「已废弃」划线墓碑。多条同主题/近义主题堆积时，先用 `kb_memory_conflicts` 找出来，再用 `kb_memory_merge` 收成一条
9. **位置定位**：图谱命中为**文件/概念级**（`kb_search` 返回 path/kind/score，不含行号）；用户追问「哪个文件哪一行」时，基于命中文件用 `grep`/`read` 定位函数与行号回填——图谱是索引，源码是事实

---

## 文档导航

本技能按阶段拆分到 `guides/` 目录，**执行到对应阶段时用 read 读取对应文档**，不要一次性全部加载：

| 阶段 | 文档 | 内容 |
|------|------|------|
| 侦察与模块划分 | `guides/01-recon.md` | 项目扫描、关键文件阅读、架构判断、模块划分决策树 |
| 知识卡片 | `guides/02-cards.md` | kind 体系、_index/_module.yaml、卡片模板、横切主题卡 |
| Repo Wiki 页面 | `guides/03-wiki-pages.md` | 目录结构、单页格式、分类型写作指引、数据库/API 特殊模板 |
| 执行 & 分工 | `guides/04-execution.md` | 首次/增量/部分执行流程、多 Agent 分工、长期记忆、验证清单、人工编辑保护 |
| 质量规则 | `guides/05-quality.md` | MCP 格式校验、AI 自检清单、常见错误修复 |

## Web UI 可视化浏览（生成后可查看）

知识库生成/更新完成后，可用全局 CLI `wiki` 启动可视化页面查看图谱、统计与文档（数据源即本仓库 `wiki/`，无需额外依赖）：

- **端口约定**：MCP 端口固定 `9112`（DSH 连接不变，由常驻服务或 `wiki web` 本进程提供）；**Web UI 独立端口，缺省 `9113`**，被占时自动顺延
- **前台启动**（开发/临时查看，依赖终端，Ctrl+C 停止、关终端即退出、不留常驻进程）：
  ```bash
  wiki web                          # 在仓库根执行；Web 端口缺省 9113，被占自动顺延
  wiki web --web-port 8081          # 自定义 Web 端口
  wiki web --port 8080              # 自定义 MCP 端口（一般不需要，9112 是 DSH 固定连接）
  wiki web --target <仓库根>        # 指定展示的仓库（缺省当前目录）
  ```
- **开机自启**（常驻服务，需显式安装，systemd 管理资源与重启）：
  ```bash
  wiki service install              # 注册 systemd 服务并启动（Restart=always）
  wiki service uninstall            # 移除
  wiki service status               # 查看服务状态
  ```
- **访问**：Web UI 本机 `http://127.0.0.1:<Web端口>/`（缺省 9113），局域网 `http://<本机IP>:<Web端口>/`
- **前提**：全局命令未注册时，先在仓库根执行一次 `npm link`
- **注意**：`wiki web` 启动前会检查当前目录是否存在 `wiki/`，未生成知识库会拒绝启动——先用本 skill 的生成流程产出 `wiki/` 再启动

## 质量红线（任何产物必须满足，完整标准见 `guides/05-quality.md`）

- **Wiki 页**：≥800 字符、≥3 个 `file://` 引用、≥1 个 Mermaid 图、≥2 个必要章节
- **知识卡片**：≥200 字符、front matter 必须有 `source_files`
- **链接**：所有 `file://` 引用必须指向仓库内**真实存在**的文件
- **事实**：不编造不存在的文件，中文客观陈述

---

## 致谢

- [Quest 知识引擎](https://quest.ai/) - 灵感来源
- [Model Context Protocol](https://modelcontextprotocol.io/) - 标准规范