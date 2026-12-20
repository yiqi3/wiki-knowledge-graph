// context_tool 实现 kb_context，把请求转给任务上下文引擎。
package mcp

import (
	"context"
	"strings"

	"github.com/modelcontextprotocol/go-sdk/mcp"

	ctxeng "repo-wiki/internal/context"
)

func handleContext(ctx context.Context, deps Deps, in contextInput) (*mcp.CallToolResult, any, error) {
	if strings.TrimSpace(in.Query) == "" {
		return errResult("query 不能为空"), nil, nil
	}
	p, store, reg, err := openProject(deps.Config, in.ProjectID, in.WorkspaceID)
	if err != nil {
		return errResult(err.Error()), nil, nil
	}
	defer reg.Close()
	defer store.Close()
	store = store.WithContext(ctx)
	if ctx.Err() != nil {
		return errResult("查询已取消"), nil, nil
	}
	revision, err := store.Revision()
	if err != nil {
		return errResult("读取索引版本失败"), nil, nil
	}
	key := contextKey{p.ProjectID, p.WorkspaceID, in, revision}
	if cached := deps.cache.get(key); cached != nil {
		return cached, nil, nil
	}
	opts := ctxeng.DefaultOptions()
	opts.MaxItems = pickInt(deps.Config.MaxItems, opts.MaxItems)
	opts.DefaultBudget = pickInt(deps.Config.TokenBudget, opts.DefaultBudget)
	opts.MaxItemTokens = pickInt(deps.Config.MaxItemTokens, opts.MaxItemTokens)
	if deps.Config.Retrieval.MinScore > 0 {
		opts.MinScore = deps.Config.Retrieval.MinScore
	}
	e := ctxeng.New(store, opts)
	resp, err := e.Build(ctx, ctxeng.Request{
		ProjectID: in.ProjectID, Query: in.Query, TaskType: in.TaskType, Scope: in.Scope,
		MaxItems: in.MaxItems, TokenBudget: in.TokenBudget, MaxItemTokens: in.MaxItemTokens,
		IncludeRelations: in.IncludeRelations, IncludeHistory: in.IncludeHistory,
	})
	if err != nil {
		return errResult(err.Error()), nil, nil
	}
	r, err := jsonResult(resp)
	if err != nil {
		return errResult(err.Error()), nil, nil
	}
	// 查询期间若有提交，本次结果不进入缓存。
	if after, err := store.Revision(); err == nil && after == revision && ctx.Err() == nil {
		deps.cache.put(key, r.Content[0].(*mcp.TextContent).Text)
	}
	return r, nil, nil
}

func pickInt(v, fallback int) int {
	if v > 0 {
		return v
	}
	return fallback
}
