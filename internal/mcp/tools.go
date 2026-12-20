// tools 注册 9 个公开工具，具体实现分布在本包各文件。
package mcp

import (
	"context"

	"github.com/modelcontextprotocol/go-sdk/mcp"
)

func registerTools(s *mcp.Server, deps Deps) {
	addGuarded(s, deps, &mcp.Tool{Name: "kb_context", Description: "组织任务上下文：任务识别、核心知识、相关文件、关系、历史、缺口与预算（七段结构）"},
		handleContext)
	addGuarded(s, deps, &mcp.Tool{Name: "kb_project", Description: "项目初始化、识别、扫描、统计与列表"},
		handleProject)
	addGuarded(s, deps, &mcp.Tool{Name: "kb_changes", Description: "Git 变更检测与知识影响分析"},
		handleChanges)
	addGuarded(s, deps, &mcp.Tool{Name: "kb_knowledge_write", Description: "写入知识卡片、页面或记忆（需校验路径与状态）"},
		handleKnowledgeWrite)
	addGuarded(s, deps, &mcp.Tool{Name: "kb_memory", Description: "读写项目级长期记忆"},
		handleMemory)
	addGuarded(s, deps, &mcp.Tool{Name: "kb_graph", Description: "知识图谱查询，impact 追溯调用方，deps 追踪被调方，node 为名称或节点 ID，depth 为 1 到 5"},
		handleGraph)
	addGuarded(s, deps, &mcp.Tool{Name: "kb_index", Description: "增量索引、全量索引、索引状态与重建"},
		handleIndex)
	addGuarded(s, deps, &mcp.Tool{Name: "kb_session_close", Description: "任务结束维护：Git 差异、受影响知识、可能过期标记与更新建议"},
		handleSessionClose)
	addGuarded(s, deps, &mcp.Tool{Name: "kb_maintenance", Description: "知识一致性检查、清理清单、冲突查询与回滚"},
		handleMaintenance)
}

type toolHandler[I any] func(context.Context, Deps, I) (*mcp.CallToolResult, any, error)

func addGuarded[I any](s *mcp.Server, d Deps, tool *mcp.Tool, fn toolHandler[I]) {
	mcp.AddTool(s, tool, func(ctx context.Context, req *mcp.CallToolRequest, in I) (*mcp.CallToolResult, any, error) {
		return invoke(ctx, d, tool.Name, req.Params.Arguments, in, fn)
	})
}
