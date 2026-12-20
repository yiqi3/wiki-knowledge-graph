// tools 注册 8 个公开工具，具体实现分布在本包各文件。
package mcp

import (
	"context"

	"github.com/modelcontextprotocol/go-sdk/mcp"
)

func registerTools(s *mcp.Server, deps Deps) {
	mcp.AddTool(s, &mcp.Tool{Name: "kb_context", Description: "组织任务上下文：任务识别、核心知识、相关文件、关系、历史、缺口与预算（七段结构）"},
		func(ctx context.Context, _ *mcp.CallToolRequest, in contextInput) (*mcp.CallToolResult, any, error) {
			return handleContext(ctx, deps, in)
		})
	mcp.AddTool(s, &mcp.Tool{Name: "kb_project", Description: "项目初始化、识别、扫描、统计与列表"},
		func(ctx context.Context, _ *mcp.CallToolRequest, in projectInput) (*mcp.CallToolResult, any, error) {
			return handleProject(ctx, deps, in)
		})
	mcp.AddTool(s, &mcp.Tool{Name: "kb_changes", Description: "Git 变更检测与知识影响分析"},
		func(ctx context.Context, _ *mcp.CallToolRequest, in changesInput) (*mcp.CallToolResult, any, error) {
			return handleChanges(ctx, deps, in)
		})
	mcp.AddTool(s, &mcp.Tool{Name: "kb_knowledge_write", Description: "写入知识卡片、页面或记忆（需校验路径与状态）"},
		func(ctx context.Context, _ *mcp.CallToolRequest, in knowledgeWriteInput) (*mcp.CallToolResult, any, error) {
			return handleKnowledgeWrite(ctx, deps, in)
		})
	mcp.AddTool(s, &mcp.Tool{Name: "kb_memory", Description: "读写项目级长期记忆"},
		func(ctx context.Context, _ *mcp.CallToolRequest, in memoryInput) (*mcp.CallToolResult, any, error) {
			return handleMemory(ctx, deps, in)
		})
	mcp.AddTool(s, &mcp.Tool{Name: "kb_graph", Description: "知识图谱查询（调用链、依赖链、影响分析）"},
		func(ctx context.Context, _ *mcp.CallToolRequest, in graphInput) (*mcp.CallToolResult, any, error) {
			return handleGraph(ctx, deps, in)
		})
	mcp.AddTool(s, &mcp.Tool{Name: "kb_index", Description: "增量索引、全量索引、索引状态与重建"},
		func(ctx context.Context, _ *mcp.CallToolRequest, in indexInput) (*mcp.CallToolResult, any, error) {
			return handleIndex(ctx, deps, in)
		})
	mcp.AddTool(s, &mcp.Tool{Name: "kb_session_close", Description: "任务结束维护：Git 差异、受影响知识、可能过期标记与更新建议"},
		func(ctx context.Context, _ *mcp.CallToolRequest, in sessionCloseInput) (*mcp.CallToolResult, any, error) {
			return handleSessionClose(ctx, deps, in)
		})
	mcp.AddTool(s, &mcp.Tool{Name: "kb_maintenance", Description: "知识一致性检查、清理清单、冲突查询与回滚"},
		func(ctx context.Context, _ *mcp.CallToolRequest, in maintenanceInput) (*mcp.CallToolResult, any, error) {
			return handleMaintenance(ctx, deps, in)
		})
}
