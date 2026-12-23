// Package mcp 通过官方 Go SDK 暴露 Repo Wiki 的 MCP 工具、资源与提示词。
package mcp

import (
	"context"
	"encoding/json"
	"fmt"
	"log/slog"
	"os"

	"github.com/modelcontextprotocol/go-sdk/mcp"

	"repo-wiki/internal/config"
)

// Deps 是服务运行所需的配置；HTTPMode 为 true 时禁止客户端指定服务器文件系统路径。
type Deps struct {
	logger     *slog.Logger
	cache      *contextCache
	tasks      *scheduler
	Config     config.Config
	ConfigPath string
	HTTPMode   bool
}

// serverInstructions 是随 MCP initialize 下发的使用说明，属于协议层，
// 任何 MCP 客户端都会收到，不依赖某个 AI 工具的预设或插件。
const serverInstructions = "仓库知识库工具。回答问题、改代码或排查问题前，先由你判断是否需要查知识库：理解现有实现、定位代码、问「为什么」用 kb_context；问调用链、依赖或改动会影响谁用 kb_graph；不知道项目标识或库是否已建立时先用 kb_project。查不到再读源码或 grep；不要把知识库工具当固定流程逐个调用，只选能回答当前问题的那个。"

// NewServer 注册 9 个公开工具、Resources 与 Prompts。
func NewServer(deps Deps) (*mcp.Server, error) {
	s := mcp.NewServer(&mcp.Implementation{Name: "repo-wiki", Version: "2.0.0"}, &mcp.ServerOptions{Instructions: serverInstructions})
	if deps.logger == nil {
		var level slog.Level
		if deps.Config.LogLevel != "" {
			if err := level.UnmarshalText([]byte(deps.Config.LogLevel)); err != nil {
				return nil, fmt.Errorf("日志级别无效")
			}
		}
		deps.logger = slog.New(slog.NewJSONHandler(os.Stderr, &slog.HandlerOptions{Level: level}))
	}
	deps.cache = &contextCache{}
	deps.tasks = newScheduler(deps.Config.MaxConcurrency)
	registerTools(s, deps)
	registerResources(s, deps)
	registerPrompts(s)
	return s, nil
}

// RunStdio 以标准输入输出方式运行 MCP 服务。
func RunStdio(ctx context.Context, cfg config.Config, configPath string) error {
	s, err := NewServer(Deps{Config: cfg, ConfigPath: configPath})
	if err != nil {
		return err
	}
	return s.Run(ctx, &mcp.StdioTransport{})
}

// jsonResult 把任意结果序列化为 JSON 文本返回，便于客户端直接读取结构化内容。
func jsonResult(v any) (*mcp.CallToolResult, error) {
	data, err := json.MarshalIndent(v, "", "  ")
	if err != nil {
		return nil, fmt.Errorf("序列化结果失败: %w", err)
	}
	return &mcp.CallToolResult{Content: []mcp.Content{&mcp.TextContent{Text: string(data)}}}, nil
}

// errResult 返回可读错误文本；MCP 工具业务错误用文本返回而非协议错误，避免整条调用中断。
func errResult(msg string) *mcp.CallToolResult {
	return &mcp.CallToolResult{
		IsError: true,
		Content: []mcp.Content{&mcp.TextContent{Text: msg}},
	}
}

func registerPrompts(s *mcp.Server) {
	prompts := []struct{ name, desc, text string }{
		{"init-knowledge", "初始化知识库的工作流程", "按以下顺序初始化知识库：调用 kb_project 的 scan 与 stats，调用 kb_index 的 incremental，再对核心模块调用 kb_context 汇总缺口，最后用 kb_knowledge_write 写入带来源的卡片。"},
		{"dev-task", "开发任务工作流程", "先调用 kb_context 获取任务上下文，阅读核心知识与缺口；只有缺口要求时才读源码；完成后调用 kb_changes 与 kb_index 同步。知识补全的顺序：先用内置静态分析与索引（kb_index、kb_changes），内置分析已覆盖的结构性内容不要重复写；只有内置分析覆盖不到或无法修正、仍缺业务规则与约定时，才由 AI 介入：先查现有卡片（kb_context scope kind:card 或 affected），有对应主题就沿用原路径用 kb_knowledge_write 更新并纠正过期内容，不要不断新增重复卡片；确实没有对应卡片时才新建，格式沿用现有卡片（front matter 的 kind/status/basis/source_files + 正文）。默认 pending_verification，带 source_files 与依据；已有 verified 知识冲突时保留原文。"},
		{"session-close", "任务结束后的知识维护", "调用 kb_changes 获取本轮差异，检查受影响知识与 gaps；内置静态分析已覆盖且可修正的先按内置流程处理，只有内置分析覆盖不到或无法修正的部分才由 AI 介入：affected 中过期的原卡片优先在原路径更新（kb_knowledge_write 覆盖同 path），不要另建新卡；gap 中的文件或覆盖不完整时，先确认没有对应卡片再新建，格式与现有卡片一致，带来源与状态；用 kb_memory 写入项目约定，调用 kb_index 同步，并报告仍未补全的缺口。"},
	}
	for _, p := range prompts {
		text := p.text
		s.AddPrompt(&mcp.Prompt{Name: p.name, Description: p.desc,
			Arguments: []*mcp.PromptArgument{{Name: "project_id", Description: "项目标识", Required: false}}},
			func(_ context.Context, req *mcp.GetPromptRequest) (*mcp.GetPromptResult, error) {
				if req.Params.Name != p.name {
					return nil, fmt.Errorf("未知提示词: %s", req.Params.Name)
				}
				return promptResult(text), nil
			})
	}
}

func promptResult(text string) *mcp.GetPromptResult {
	return &mcp.GetPromptResult{
		Description: "Repo Wiki 工作流提示词",
		Messages:    []*mcp.PromptMessage{{Role: "user", Content: &mcp.TextContent{Text: text}}},
	}
}
