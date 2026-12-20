// other_tools 实现 kb_graph、kb_index 与 kb_maintenance。
package mcp

import (
	"context"
	"path/filepath"

	"github.com/modelcontextprotocol/go-sdk/mcp"

	"repo-wiki/internal/graph"
	"repo-wiki/internal/incremental"
	"repo-wiki/internal/lifecycle"
	"repo-wiki/internal/migrate"
	"repo-wiki/internal/model"
)

func handleGraph(_ context.Context, deps Deps, in graphInput) (*mcp.CallToolResult, any, error) {
	_, store, reg, err := openProject(deps.Config, in.ProjectID)
	if err != nil {
		return errResult(err.Error()), nil, nil
	}
	defer reg.Close()
	defer store.Close()
	switch in.Action {
	case "neighbors", "nodes", "chain":
		if in.Node == "" {
			return errResult("节点查询需要 node"), nil, nil
		}
		nodes, edges, err := graph.QueryNeighbors(store, in.Node, in.Depth)
		if err != nil {
			return errResult(err.Error()), nil, nil
		}
		return mustJSON(map[string]any{
			"built": true, "nodes": nodes, "edges": edges,
			"note": "仅返回静态分析可确认的同语言调用与定义关系，证据类型为 static_analysis，不含 confirmed 关系",
		}), nil, nil
	default:
		stats, err := graph.Stats(store)
		if err != nil {
			return errResult(err.Error()), nil, nil
		}
		stats["built"] = true
		stats["capability_notes"] = graph.CapabilityNotes()
		return mustJSON(stats), nil, nil
	}
}

func handleIndex(ctx context.Context, deps Deps, in indexInput) (*mcp.CallToolResult, any, error) {
	p, store, reg, err := openProject(deps.Config, in.ProjectID)
	if err != nil {
		return errResult(err.Error()), nil, nil
	}
	defer reg.Close()
	defer store.Close()
	switch in.Action {
	case "status":
		files, _ := store.ListFiles()
		docs, _ := store.ListDocs()
		return mustJSON(map[string]any{"project_id": p.ProjectID, "files": len(files), "docs": len(docs)}), nil, nil
	case "incremental":
		before, _ := store.ListFiles()
		stats, err := scanInto(ctx, deps, p, store)
		if err != nil {
			return errResult(err.Error()), nil, nil
		}
		after, _ := store.ListFiles()
		docs, _ := store.ListDocs()
		return mustJSON(map[string]any{"project_id": p.ProjectID, "action": in.Action, "files_before": len(before), "files": len(after), "docs": len(docs), "mode": "incremental", "scan": stats}), nil, nil
	case "full", "rebuild":
		before, _ := store.ListFiles()
		entries, err := newScanner(deps).ScanContext(ctx, p.RepoRoot)
		if err != nil {
			return errResult(err.Error()), nil, nil
		}
		rebuild, err := incremental.Rebuild(store, p.RepoRoot, entries)
		if err != nil {
			return errResult(err.Error()), nil, nil
		}
		after, _ := store.ListFiles()
		docs, _ := store.ListDocs()
		return mustJSON(map[string]any{
			"project_id": p.ProjectID, "action": in.Action, "mode": "full",
			"files_before": len(before), "files": len(after), "docs": len(docs),
			"files_removed": rebuild.Cleared.Files, "docs_removed": rebuild.Cleared.Docs,
			"graph_nodes_removed": rebuild.Cleared.GraphNodes, "graph_edges_removed": rebuild.Cleared.GraphEdges,
			"sync": rebuild.Sync,
		}), nil, nil
	default:
		return errResult("未知 action: " + in.Action), nil, nil
	}
}

func handleMaintenance(_ context.Context, deps Deps, in maintenanceInput) (*mcp.CallToolResult, any, error) {
	p, store, reg, err := openProject(deps.Config, in.ProjectID)
	if err != nil {
		return errResult(err.Error()), nil, nil
	}
	defer reg.Close()
	defer store.Close()
	switch in.Action {
	case "consistency":
		return maintenanceConsistency(deps, p.ProjectID, store)
	case "conflicts":
		list, err := lifecycle.Conflicts(store, "open")
		if err != nil {
			return errResult(err.Error()), nil, nil
		}
		return mustJSON(map[string]any{"project_id": p.ProjectID, "conflicts": list}), nil, nil
	case "resolve_conflict":
		if err := lifecycle.ResolveConflict(store, in.ConflictID, in.Resolution); err != nil {
			return errResult(err.Error()), nil, nil
		}
		return mustJSON(map[string]any{"project_id": p.ProjectID, "resolved": true}), nil, nil
	case "mark_stale":
		if in.DocKey == "" {
			return errResult("缺少 doc_key"), nil, nil
		}
		n, err := lifecycle.MarkPossiblyStale(store, []string{in.DocKey}, in.Reason)
		if err != nil {
			return errResult(err.Error()), nil, nil
		}
		return mustJSON(map[string]any{"project_id": p.ProjectID, "marked": n}), nil, nil
	case "deprecate":
		if err := lifecycle.Deprecate(store, in.DocKey, in.Reason); err != nil {
			return errResult(err.Error()), nil, nil
		}
		return mustJSON(map[string]any{"project_id": p.ProjectID, "deprecated": true}), nil, nil
	case "migrate":
		if deps.HTTPMode {
			return errResult("HTTP 模式下不允许客户端指定服务器文件系统路径"), nil, nil
		}
		if in.SourceRoot == "" {
			return errResult("migrate 需要 source_root"), nil, nil
		}
		knowledgeDir := filepath.Join(deps.Config.DataDir, "projects", p.ProjectID, "knowledge")
		if abs, err := filepath.Abs(knowledgeDir); err == nil {
			knowledgeDir = abs
		}
		rep, err := migrate.Import(store, migrate.Options{SourceRoot: in.SourceRoot, Lang: in.Lang, KnowledgeDir: knowledgeDir})
		if err != nil {
			return errResult(err.Error()), nil, nil
		}
		return mustJSON(map[string]any{"project_id": p.ProjectID, "report": rep}), nil, nil
	case "cleanup":
		candidates, err := lifecycle.CleanupCandidates(store, p.RepoRoot)
		if err != nil {
			return errResult(err.Error()), nil, nil
		}
		return mustJSON(map[string]any{"project_id": p.ProjectID, "candidates": candidates, "dry_run": true, "note": "清理仅返回清单，不删除任何内容"}), nil, nil
	case "rollback":
		if in.DocKey == "" || in.Version <= 0 {
			return errResult("回滚需要 doc_key 与正数 version"), nil, nil
		}
		out, err := lifecycle.Rollback(store, in.DocKey, in.Version)
		if err != nil {
			return errResult(err.Error()), nil, nil
		}
		return mustJSON(map[string]any{"project_id": p.ProjectID, "rolled_back": true, "doc_key": in.DocKey, "version": out.Version, "status": out.Status, "note": out.Note}), nil, nil
	case "versions":
		if in.DocKey == "" {
			return errResult("缺少 doc_key"), nil, nil
		}
		versions, err := store.ListDocVersions(in.DocKey)
		if err != nil {
			return errResult(err.Error()), nil, nil
		}
		return mustJSON(map[string]any{"project_id": p.ProjectID, "doc_key": in.DocKey, "versions": versions}), nil, nil
	default:
		return errResult("未知 action: " + in.Action), nil, nil
	}
}

func maintenanceConsistency(deps Deps, projectID string, store interface {
	ListFiles() ([]model.FileEntry, error)
	ListDocs() ([]model.Doc, error)
}) (*mcp.CallToolResult, any, error) {
	files, err := store.ListFiles()
	if err != nil {
		return errResult(err.Error()), nil, nil
	}
	docs, err := store.ListDocs()
	if err != nil {
		return errResult(err.Error()), nil, nil
	}
	missing := make([]string, 0)
	seen := make(map[string]int, len(docs))
	empty := make([]string, 0)
	for _, d := range docs {
		seen[d.Key]++
		if d.Body == "" {
			empty = append(empty, d.Key)
		}
	}
	docsDir := filepath.Join(deps.Config.DataDir, "projects", projectID, "knowledge")
	for _, d := range docs {
		if d.Kind == "file" {
			continue
		}
		if _, err := filepath.Abs(filepath.Join(docsDir, filepath.FromSlash(d.Path))); err != nil {
			missing = append(missing, d.Key)
		}
	}
	return mustJSON(map[string]any{"project_id": projectID, "files": len(files), "docs": len(docs), "duplicate_keys": duplicateKeys(seen), "empty_body": empty, "missing_sources": missing}), nil, nil
}

func duplicateKeys(seen map[string]int) []string {
	out := make([]string, 0)
	for k, n := range seen {
		if n > 1 {
			out = append(out, k)
		}
	}
	return out
}
