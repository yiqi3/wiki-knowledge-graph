package mcp

import (
	"context"
	"github.com/modelcontextprotocol/go-sdk/mcp"
	"repo-wiki/internal/incremental"
)

func handleIndex(ctx context.Context, deps Deps, in indexInput) (*mcp.CallToolResult, any, error) {
	p, store, reg, err := openProject(deps.Config, in.ProjectID, in.WorkspaceID)
	if err != nil {
		return errResult(err.Error()), nil, nil
	}
	defer reg.Close()
	defer store.Close()
	store = store.WithContext(ctx)
	if in.Action != "status" {
		var done func()
		ctx, done, err = deps.start(ctx, p.ProjectID, "scanning")
		if err != nil {
			return errResult(err.Error()), nil, nil
		}
		defer done()
		store = store.WithContext(ctx)
	}
	switch in.Action {
	case "status":
		files, docs, err := store.IndexCounts()
		if err != nil {
			return errResult("读取索引状态失败"), nil, nil
		}
		return mustJSON(map[string]any{"workspace_id": p.WorkspaceID, "project_id": p.ProjectID, "files": files, "docs": docs, "task": deps.tasks.status(p.ProjectID)}), nil, nil
	case "incremental":
		before, _, err := store.IndexCounts()
		if err != nil {
			return errResult("读取索引状态失败"), nil, nil
		}
		stats, err := scanInto(ctx, deps, p, store)
		if err != nil {
			return errResult(err.Error()), nil, nil
		}
		after, docs, err := store.IndexCounts()
		if err != nil {
			return errResult("读取索引状态失败"), nil, nil
		}
		return mustJSON(map[string]any{"workspace_id": p.WorkspaceID, "project_id": p.ProjectID, "action": in.Action, "files_before": before, "files": after, "docs": docs, "mode": "incremental", "scan": stats}), nil, nil
	case "full", "rebuild":
		before, _, err := store.IndexCounts()
		if err != nil {
			return errResult("读取索引状态失败"), nil, nil
		}
		entries, err := newScanner(deps).ScanContext(ctx, p.RepoRoot)
		if err != nil {
			return errResult(err.Error()), nil, nil
		}
		deps.tasks.phase(p.ProjectID, "rebuilding")
		rebuild, err := incremental.Rebuild(store, p.RepoRoot, entries)
		if err != nil {
			return errResult(err.Error()), nil, nil
		}
		after, docs, err := store.IndexCounts()
		if err != nil {
			return errResult("读取索引状态失败"), nil, nil
		}
		return mustJSON(map[string]any{
			"workspace_id": p.WorkspaceID, "project_id": p.ProjectID, "action": in.Action, "mode": "full",
			"files_before": before, "files": after, "docs": docs,
			"files_removed": rebuild.Cleared.Files, "docs_removed": rebuild.Cleared.Docs,
			"graph_nodes_removed": rebuild.Cleared.GraphNodes, "graph_edges_removed": rebuild.Cleared.GraphEdges,
			"sync": rebuild.Sync,
		}), nil, nil
	default:
		return errResult("未知 action: " + in.Action), nil, nil
	}
}
