// lib/tools/schema.mjs —— 18 个 MCP 工具的声明（纯数据，无逻辑）
//
// 单独成文件的理由：这是最长的一段"配置型"代码（约 260 行），
// 与工具实现分家后，改 schema 不必在大文件里定位，实现改动也不会碰到它。
// 处理器实现见 lib/tools/{project,memory,search,admin}.mjs。
export const TOOLS = [
    {
      name: "kb_scan_project",
      description: "扫描项目源码结构树（过滤 node_modules/dist 等）。返回文件相对路径列表，供规划 wiki 分类与模块划分。targetPath 为仓库根目录绝对路径；可选 include/exclude glob。",
      inputSchema: {
        type: "object",
        properties: {
          targetPath: { type: "string", description: "仓库根绝对路径" },
          include: { type: "array", items: { type: "string" }, description: "包含的 glob（默认 **/*）" },
          exclude: { type: "array", items: { type: "string" }, description: "额外排除的 glob" },
        },
        required: ["targetPath"],
      },
    },
    {
      name: "kb_check_changes",
      description: "检测代码自上次生成知识库以来的变更（hash/mtime 快照比对）。首次调用会建立快照并返回全量。之后每次调用返回 changed/added/removed 文件列表 + affected（变更源码 → 受影响的知识产物：卡片 source_files 与页面 cite 引用），据此只更新受影响的知识页。",
      inputSchema: {
        type: "object",
        properties: {
          targetPath: { type: "string", description: "仓库根绝对路径" },
          scope: { type: "array", items: { type: "string" }, description: "限定检测范围 glob，默认全仓库" },
        },
        required: ["targetPath"],
      },
    },
    {
      name: "kb_write_wiki",
      description: "写入一篇 Repo Wiki 页面（{lang}/content/…/页面.md）。写入前做质量校验：cite 溯源、mermaid、字数、章节；不达标返回错误列表让你补齐重交。保护人工编辑区块。",
      inputSchema: {
        type: "object",
        properties: {
          targetPath: { type: "string", description: "仓库根绝对路径" },
          pagePath: { type: "string", description: "相对路径，如 架构设计/路由系统.md" },
          content: { type: "string", description: "Repo Wiki 格式 markdown（含 <cite> 与 file:// 引用）" },
          language: { type: "string", description: "zh 或 en，默认 zh" },
          strict: { type: "boolean", description: "是否强制质量校验（默认 true）" },
        },
        required: ["targetPath", "pagePath", "content"],
      },
    },
    {
      name: "kb_write_card",
      description: "写入一张知识卡片（knowledge/{lang}/…/卡名.md）。带 YAML front matter（kind/name/category/scope/source_files）。写入前校验 front matter 与密度。",
      inputSchema: {
        type: "object",
        properties: {
          targetPath: { type: "string" },
          cardPath: { type: "string", description: "相对路径，如 业务术语表.md 或 模块A/架构设计.md" },
          content: { type: "string", description: "含 front matter 的完整 markdown" },
          language: { type: "string", description: "zh 或 en，默认 zh" },
        },
        required: ["targetPath", "cardPath", "content"],
      },
    },
    {
      name: "kb_write_module_yaml",
      description: "写入 _module.yaml（模块元数据：module_path/title/scope/depends_on/related_to）。",
      inputSchema: {
        type: "object",
        properties: {
          targetPath: { type: "string" },
          modulePath: { type: "string", description: "相对 knowledge/{lang} 的模块目录，如 模块A 或 模块A/子模块" },
          data: { type: "object", description: "{ module_path, title, scope:[], depends_on:[], related_to:[] }" },
          language: { type: "string", description: "zh 或 en，默认 zh" },
        },
        required: ["targetPath", "modulePath", "data"],
      },
    },
    {
      name: "kb_write_index_yaml",
      description: "写入 _index.yaml（模块树索引：schema_version/locale/branch/modules）。modules 的 key 为模块标识，含 dir_name/title/scope/children/depends_on/related_to。",
      inputSchema: {
        type: "object",
        properties: {
          targetPath: { type: "string" },
          modules: { type: "object", description: "模块树对象，根模块 key 为 ''" },
          branch: { type: "string", description: "git 分支名或标识" },
          language: { type: "string", description: "zh 或 en，默认 zh" },
        },
        required: ["targetPath", "modules"],
      },
    },
    {
      name: "kb_memory_read",
      description: "分层读取长期记忆（默认只返回目录，不灌正文）。层1 目录：不带 query 返回节列表（topic+updated+bytes+一行 summary），会话开始调它即可；层2 检索：带 query 只返回命中的节条目；层3 正文：query+topic（或 full=true）才返回整节正文。domain 指定时只读 wiki/memory/domains/<domain>.md 分片。",
      inputSchema: {
        type: "object",
        properties: {
          targetPath: { type: "string", description: "仓库根绝对路径" },
          scope: { type: "string", enum: ["project", "global", "all"], description: "读取范围，默认 all" },
          query: { type: "string", description: "关键词，只返回命中的节（层2）；缺省返回目录" },
          topic: { type: "string", description: "精确主题名，命中时返回该节完整正文（层3）；需配合 query" },
          full: { type: "boolean", description: "返回所有命中节的完整正文（层3 批量）；默认 false" },
          domain: { type: "string", description: "只读该域分片文件（wiki/memory/domains/<domain>.md），如 build / test / deploy / ui / data / api / process" },
        },
        required: ["targetPath"],
      },
    },
    {
      name: "kb_memory_write",
      description: "写入长期记忆。① 精确修改（推荐）：传 edits，只动命中的整行，未命中内容逐字节不动；find 必须整行唯一命中，否则整批拒绝并返回候选行。② 简单写入：传 topic+conclusion。同主题已有不同结论时**不再自动并存或划线**——依据文件全部消失则直接替换；依据仍在但无法证明旧结论仍成立（已变或未声明哈希）则拒写并返回 NEEDS_REVIEW，由调用方读代码后裁决。同一结论重复写入为幂等。PROJECT.md 存项目级约定；GLOBAL.md 存用户跨项目偏好（按项目命名空间）。",
      inputSchema: {
        type: "object",
        properties: {
          targetPath: { type: "string", description: "仓库根绝对路径" },
          topic: { type: "string", description: "主题标题，如 配置系统（简单写入通道必填）" },
          conclusion: { type: "string", description: "一句话可复用结论（简单写入通道必填）" },
          basis: { type: "string", description: "依据（代码位置或上下文，可选）" },
          scope: { type: "string", enum: ["project", "global"], description: "project=项目级(默认)，global=用户级" },
          project: { type: "string", description: "global 记忆的项目归属，默认取仓库目录名" },
          sources: {
            type: "array", items: { type: "string" },
            description: "依据文件（相对仓库根的路径，一条一行，写进 - **文件**： 行）。可带 #sha256=<hex> 做内容级校验：重新写入时据此判断旧结论的依据是否已变。旧依据全部消失 -> 直接替换；依据仍在但已变/未声明哈希 -> 拒写并返回 NEEDS_REVIEW 让调用方裁决",
          },
          edits: {
            type: "array",
            description: "精确修改指令（传了它就走精确通道，topic/conclusion 被忽略）。改哪几行就说哪几行，一次给全、一遍过；任一 op 不满足「整行唯一命中」则整批不落盘。",
            items: {
              type: "object",
              properties: {
                op: { type: "string", enum: ["replace", "delete", "insertBefore", "insertAfter", "append"], description: "replace=替换命中行；delete=删命中行；insertBefore/insertAfter=在命中行前/后插入；append=追加到文件末尾（新增主题用）" },
                find: { type: "string", description: "要匹配的整行原文（必须与文件里该行完全一致；append 不需要）" },
                text: { type: "string", description: "写入内容，可含多行（delete 不需要）" },
              },
              required: ["op"],
            },
          },
        },
        required: ["targetPath"],
      },
    },
    {
      name: "kb_memory_merge",
      description: "把同一主题的多条记忆收成一条（含近义主题：用 drop 点名要一并收掉的标题）。判断『留哪句』必须先由你读代码完成——本工具只执行你的裁决，不做猜测。执行后会返回被覆盖的旧结论清单，便于核对。",
      inputSchema: {
        type: "object",
        properties: {
          targetPath: { type: "string", description: "仓库根绝对路径" },
          topic: { type: "string", description: "合并后的主题（同名节与同义异写都会被收进来）" },
          conclusion: { type: "string", description: "合并后的唯一结论（应当是你读代码后确认的最新说法）" },
          basis: { type: "string", description: "依据说明（可选）" },
          sources: { type: "array", items: { type: "string" }, description: "合并后的依据文件列表" },
          drop: { type: "array", items: { type: "string" }, description: "额外要删掉的主题标题（近义标题，如『打包方案』）；拼错会被拒绝" },
          scope: { type: "string", enum: ["project", "global"], description: "默认 project" },
          domain: { type: "string", description: "project 级可选：同时写入该域分片" },
        },
        required: ["targetPath", "topic", "conclusion"],
      },
    },
    {
      name: "kb_memory_conflicts",
      description: "列出记忆里『疑似同类』的条目供你裁决（只报告，不改文件）：同主题归一化相同（kind=same-topic，如两条『构建工具』说法矛盾），或结论字面相似（kind=similar-conclusion）。每条都会带更新日期与依据文件，用来判断哪条该改、哪条该删。裁决后用 kb_memory_merge 或 kb_memory_write 的 edits 通道落地。",
      inputSchema: {
        type: "object",
        properties: {
          targetPath: { type: "string", description: "仓库根绝对路径" },
          scope: { type: "string", enum: ["project", "global", "all"], description: "检查范围，默认 all" },
          threshold: { type: "number", description: "结论字面相似度阈值，默认 0.15（只作提示，不是矛盾判定）" },
        },
        required: ["targetPath"],
      },
    },
    {
      name: "kb_read_knowledge",
      description: "读取知识库某一页/某张卡的完整内容（按需读取，避免整库注入上下文）。返回文件内容与字节数。",
      inputSchema: {
        type: "object",
        properties: {
          targetPath: { type: "string" },
          relPath: { type: "string", description: "相对 wiki/repowiki 的路径，如 zh/content/架构设计/路由系统.md" },
        },
        required: ["targetPath", "relPath"],
      },
    },
    {
      name: "kb_search",
      description: "混合检索知识库与源码（本地 CJK 二元组哈希向量 + TF-IDF 余弦）。回答任何项目问题时先调用它，返回按相关度排序的文档/文件路径与得分。scope=all 检索 wiki+卡片+记忆+源码，也可限定 wiki/knowledge/memory/source。",
      inputSchema: {
        type: "object",
        properties: {
          targetPath: { type: "string", description: "仓库根绝对路径" },
          query: { type: "string", description: "检索语句，如 登录鉴权流程" },
          topN: { type: "integer", description: "返回条数，默认 5" },
          scope: { type: "string", enum: ["all", "wiki", "knowledge", "memory", "source"], description: "限定检索范围，默认 all" },
        },
        required: ["targetPath", "query"],
      },
    },
    {
      name: "kb_index",
      description: "构建/重建向量索引与知识图谱（写入 wiki/index/vector/v5/ 与 wiki/index/graph/v4/）。一般无需手动调用：写入与搜索时会自动增量刷新。项目首次使用或需全量重建时调用。",
      inputSchema: {
        type: "object",
        properties: {
          targetPath: { type: "string", description: "仓库根绝对路径" },
          scope: { type: "string", enum: ["all", "vector", "graph"], description: "默认 all" },
        },
        required: ["targetPath"],
      },
    },
    {
      name: "kb_cleanup",
      description: "知识清理：扫描知识库产物（卡片 source_files / 页面 cite），找出引用的源码已全部不存在的空壳卡片/页面。dryRun=true（默认）只返回清单；dryRun=false 将空壳产物归档到 wiki/.meta/trash/ 并刷新索引（归档可恢复，不硬删）。",
      inputSchema: {
        type: "object",
        properties: {
          targetPath: { type: "string", description: "仓库根绝对路径" },
          dryRun: { type: "boolean", description: "仅检测返回清单（默认 true）；false 执行归档" },
        },
        required: ["targetPath"],
      },
    },
    {
      name: "kb_rollback",
      description: "版本回滚：列出知识库写入自动生成的 .bak 备份；传 relPath（相对 wiki/ 的文件路径）时从 .bak 恢复上一版。",
      inputSchema: {
        type: "object",
        properties: {
          targetPath: { type: "string", description: "仓库根绝对路径" },
          relPath: { type: "string", description: "可选；相对 wiki/ 的产物路径（如 knowledge/zh/核心架构/配置系统.md），缺省只列出备份清单" },
        },
        required: ["targetPath"],
      },
    },
    {
      name: "kb_stats",
      description: "统计视图：知识库规模（页面/卡片/记忆条数）、索引状态（向量 chunks/图谱节点边）、源码覆盖率（被知识产物引用的源码比例）。",
      inputSchema: {
        type: "object",
        properties: {
          targetPath: { type: "string", description: "仓库根绝对路径" },
        },
        required: ["targetPath"],
      },
    },
    {
      name: "kb_init",
      description: "一键初始化知识库。检测目标路径的知识库状态：若不存在则提示生成流程；若已存在则返回统计信息。",
      inputSchema: {
        type: "object",
        properties: {
          targetPath: { type: "string", description: "仓库根绝对路径" },
        },
        required: ["targetPath"],
      },
    },
    {
      name: "kb_graph_query",
      description: "查询知识图谱。不带 node 时返回图谱统计与最关联节点；带 node 时返回该节点的邻居（import/extends/implements/uses 关系），depth 控制展开层数。",
      inputSchema: {
        type: "object",
        properties: {
          targetPath: { type: "string", description: "仓库根绝对路径" },
          node: { type: "string", description: "节点名（类/接口/文件名），省略则返回统计" },
          kind: { type: "string", enum: ["class", "interface", "function", "file"], description: "限定节点类型，省略自动匹配" },
          depth: { type: "integer", description: "展开层数，默认 1" },
        },
        required: ["targetPath"],
      },
    },
];
