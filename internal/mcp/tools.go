// tools 注册 9 个公开工具，具体实现分布在本包各文件。
package mcp

import (
	"context"

	"github.com/modelcontextprotocol/go-sdk/mcp"
)

func registerTools(s *mcp.Server, deps Deps) {
	addGuarded(s, deps, &mcp.Tool{Name: "kb_context", Description: "检索项目知识：核心知识、相关文件、关系、历史与缺口。适合「在哪实现」「为什么这样」「这个模块做什么」类问题。"},
		handleContext)
	addGuarded(s, deps, &mcp.Tool{Name: "kb_project", Description: "项目知识库的列表、初始化、扫描与统计；不知道 project_id 或库是否已建立时用。"},
		handleProject)
	addGuarded(s, deps, &mcp.Tool{Name: "kb_changes", Description: "本轮 Git 变更涉及哪些知识、影响哪些知识。"},
		handleChanges)
	addGuarded(s, deps, &mcp.Tool{Name: "kb_knowledge_write", Description: "写入知识卡片、页面（需带来源文件与状态）。仅在内置静态分析覆盖不到或无法修正时补写；已有对应卡片时用同一 path 更新原卡，不要重复新增。"},
		handleKnowledgeWrite)
	addGuarded(s, deps, &mcp.Tool{Name: "kb_memory", Description: "读写项目级长期记忆：跨任务仍需记住的约定与结论。"},
		handleMemory)
	addGuarded(s, deps, &mcp.Tool{Name: "kb_graph", Description: "查静态调用链与依赖：谁调用它、改这个符号会波及谁、依赖链多深。"},
		handleGraph)
	addGuarded(s, deps, &mcp.Tool{Name: "kb_index", Description: "维护索引：增量、全量、重建与状态。"},
		handleIndex)
	addGuarded(s, deps, &mcp.Tool{Name: "kb_session_close", Description: "任务收尾：Git 差异、受影响知识、可能过期标记与更新建议；gaps 表示有变更文件未被知识覆盖，需补写卡片。"},
		handleSessionClose)
	addGuarded(s, deps, &mcp.Tool{Name: "kb_maintenance", Description: "知识库维护：一致性检查、冲突查询与解决、标记过期、回滚历史版本。"},
		handleMaintenance)
}

type toolHandler[I any] func(context.Context, Deps, I) (*mcp.CallToolResult, any, error)

func addGuarded[I any](s *mcp.Server, deps Deps, tool *mcp.Tool, fn toolHandler[I]) {
	mcp.AddTool(s, tool, func(ctx context.Context, req *mcp.CallToolRequest, in I) (*mcp.CallToolResult, any, error) {
		return invoke(ctx, deps, tool.Name, req.Params.Arguments, in, fn)
	})
}
