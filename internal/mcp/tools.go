// tools 注册 9 个公开工具，具体实现分布在本包各文件。
package mcp

import (
	"context"

	"github.com/modelcontextprotocol/go-sdk/mcp"
)

func registerTools(s *mcp.Server, deps Deps) {
	addGuarded(s, deps, &mcp.Tool{Name: "kb_context", Description: "理解任务、定位代码或排查问题前先查项目知识：返回核心知识、相关文件、关系、历史与缺口（七段结构）。适合问「这个功能在哪实现」「为什么这样写」「某模块是做什么的」；未命中再读源码或用 grep。"},
		handleContext)
	addGuarded(s, deps, &mcp.Tool{Name: "kb_project", Description: "查看或初始化项目知识库：action=list 确认当前仓库的 project_id，init/scan 建立或重组项目知识库，stats 看统计。第一次接触仓库、不知道 project_id 或知识库是否已初始化时用。"},
		handleProject)
	addGuarded(s, deps, &mcp.Tool{Name: "kb_changes", Description: "检查本轮 Git 变更涉及哪些知识、哪些受影响：任务收尾或提交前确认哪些知识需要更新。只查「改了哪些文件/影响了哪些知识」时用，不分析调用链。"},
		handleChanges)
	addGuarded(s, deps, &mcp.Tool{Name: "kb_knowledge_write", Description: "写入或更新知识卡片、页面：需要带 source_files 与状态，写前先确认没有冲突。完成一项发现需要沉淀为项目知识时用，不是检索工具。"},
		handleKnowledgeWrite)
	addGuarded(s, deps, &mcp.Tool{Name: "kb_memory", Description: "读写项目级长期记忆（偏好、约定、决定）：会话开始时 action=read，有长期约定要记时 action=write。与知识卡片不同，这里放跨任务仍需记住的结论。"},
		handleMemory)
	addGuarded(s, deps, &mcp.Tool{Name: "kb_graph", Description: "查静态调用链与依赖链：谁调用这个函数、改这个符号会波及谁、依赖链有多深。action=impact 看调用方，deps 看被调方，depth 1-3。知道符号名、要判断影响面时用。"},
		handleGraph)
	addGuarded(s, deps, &mcp.Tool{Name: "kb_index", Description: "维护索引：status 看索引状态，incremental 增量更新，full/rebuild 重建。写完知识或改完源码需要让检索和全文索引生效时用。"},
		handleIndex)
	addGuarded(s, deps, &mcp.Tool{Name: "kb_session_close", Description: "任务结束收尾检查：看本轮 Git 差异、受影响知识、可能过期的知识并给出更新建议。任务做完、提交前用，不要用 kb_changes 重复查。"},
		handleSessionClose)
	addGuarded(s, deps, &mcp.Tool{Name: "kb_maintenance", Description: "知识库维护：一致性检查、冲突查询与解决、标记过期、回滚历史版本。知识出现冲突或需要修复一致性时用。"},
		handleMaintenance)
}

type toolHandler[I any] func(context.Context, Deps, I) (*mcp.CallToolResult, any, error)

func addGuarded[I any](s *mcp.Server, d Deps, tool *mcp.Tool, fn toolHandler[I]) {
	mcp.AddTool(s, tool, func(ctx context.Context, req *mcp.CallToolRequest, in I) (*mcp.CallToolResult, any, error) {
		return invoke(ctx, d, tool.Name, req.Params.Arguments, in, fn)
	})
}
