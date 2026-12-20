// project_tool 实现 kb_project：项目初始化、识别、扫描、统计与列表。
package mcp

import (
	"context"
	"strings"

	"github.com/modelcontextprotocol/go-sdk/mcp"

	"repo-wiki/internal/incremental"

	"repo-wiki/internal/scanner"
	"repo-wiki/internal/storage"
)

func handleProject(ctx context.Context, deps Deps, in projectInput) (*mcp.CallToolResult, any, error) {
	reg, err := openRegistry(deps.Config)
	if err != nil {
		return errResult(err.Error()), nil, nil
	}
	defer reg.Close()
	switch in.Action {
	case "init":
		if deps.HTTPMode {
			return errResult("HTTP 模式下不允许客户端指定服务器文件系统路径"), nil, nil
		}
		if strings.TrimSpace(in.RepoRoot) == "" {
			return errResult("init 需要 repo_root"), nil, nil
		}
		p, err := reg.RegisterProject(in.RepoRoot)
		if err != nil {
			return errResult(err.Error()), nil, nil
		}
		return mustJSON(p), nil, nil
	case "list":
		list, err := reg.ListProjects()
		if err != nil {
			return errResult(err.Error()), nil, nil
		}
		out := make([]map[string]string, 0, len(list))
		for _, p := range list {
			item := map[string]string{"project_id": p.ProjectID, "name": p.Name}
			if !deps.HTTPMode {
				item["repo_root"] = p.RepoRoot
			}
			out = append(out, item)
		}
		return mustJSON(out), nil, nil
	case "status", "stats", "scan":
		p, store, reg2, err := openProject(deps.Config, in.ProjectID)
		if err != nil {
			return errResult(err.Error()), nil, nil
		}
		defer reg2.Close()
		defer store.Close()
		var stats scanner.Stats
		if in.Action == "scan" {
			stats, err = scanInto(ctx, deps, p, store)
			if err != nil {
				return errResult(err.Error()), nil, nil
			}
		}
		files, err := store.ListFiles()
		if err != nil {
			return errResult(err.Error()), nil, nil
		}
		docs, err := store.ListDocs()
		if err != nil {
			return errResult(err.Error()), nil, nil
		}
		out := map[string]any{"project_id": p.ProjectID, "name": p.Name, "files": len(files), "docs": len(docs)}
		if in.Action == "scan" {
			out["scan"] = stats
		}
		if !deps.HTTPMode {
			out["repo_root"] = p.RepoRoot
		}
		return mustJSON(out), nil, nil
	default:
		return errResult("未知 action: " + in.Action), nil, nil
	}
}

func scanInto(ctx context.Context, deps Deps, p storage.Project, store *storage.Store) (scanner.Stats, error) {
	previous, err := store.ListFiles()
	if err != nil {
		return scanner.Stats{}, err
	}
	entries, stats, err := newScanner(deps).ScanIncremental(ctx, p.RepoRoot, previous)
	if err != nil {
		return stats, err
	}
	_, err = incremental.Sync(store, p.RepoRoot, entries)
	return stats, err
}

func newScanner(deps Deps) *scanner.Scanner {
	return scanner.New(scanner.Options{ExtraIgnoreDirs: deps.Config.Scan.ExtraIgnoreDirs, MaxFileBytes: deps.Config.Scan.MaxFileBytes})
}

func mustJSON(v any) *mcp.CallToolResult {
	r, err := jsonResult(v)
	if err != nil {
		return errResult(err.Error())
	}
	return r
}
