# Wiki Knowledge Graph MCP Server

Quest 知识引擎开源替代：Qoder 格式 wiki/知识卡片/记忆 + 变更检测

## 目录结构

```
├── mcp-servers/
│   └── wiki/
│       ├── index.js          # 主服务器
│       ├── graph.js          # 知识图谱
│       ├── vector.js         # 向量搜索
│       ├── pipeline.js       # 管道处理
│       └── package.json      # 依赖配置
└── skills/
    └── qoder-knowledge/
        └── SKILL.md          # Skill配置
```

## 使用方法

1. 启动MCP服务器：
```bash
cd mcp-servers/wiki
node index.js
```

2. 在ZCode中配置MCP服务器路径

3. Skill文件放置在：`~/.config/opencode/skills/qoder-knowledge/SKILL.md`
