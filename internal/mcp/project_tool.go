// project_tool 实现 kb_project：项目初始化、识别、扫描、统计与列表。
package mcp

import (
	"context"
	"path/filepath"
	"strings"

	"github.com/modelcontextprotocol/go-sdk/mcp"

	"repo-wiki/internal/graph"
	"repo-wiki/internal/model"
	"repo-wiki/internal/retrieval"
	"repo-wiki/internal/scanner"
	"repo-wiki/internal/storage"
)

func handleProject(_ context.Context, deps Deps, in projectInput) (*mcp.CallToolResult, any, error) {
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
		if in.Action == "scan" {
			if err := scanInto(deps, p, store); err != nil {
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
		if !deps.HTTPMode {
			out["repo_root"] = p.RepoRoot
		}
		return mustJSON(out), nil, nil
	default:
		return errResult("未知 action: " + in.Action), nil, nil
	}
}

func scanInto(deps Deps, p storage.Project, store *storage.Store) error {
	sc := scanner.New(scanner.Options{
		ExtraIgnoreDirs: deps.Config.Scan.ExtraIgnoreDirs,
		MaxFileBytes:    deps.Config.Scan.MaxFileBytes,
	})
	entries, err := sc.Scan(p.RepoRoot)
	if err != nil {
		return err
	}
	if err := store.UpsertFiles(entries); err != nil {
		return err
	}
	docs, err := docsFromEntries(p.RepoRoot, entries)
	if err != nil {
		return err
	}
	if err := store.UpsertDocs(docs); err != nil {
		return err
	}
	if _, err := graph.IndexProject(store, p.RepoRoot, entries); err != nil {
		return err
	}
	return nil
}

func docsFromEntries(repoRoot string, entries []model.FileEntry) ([]model.Doc, error) {
	docs := make([]model.Doc, 0, len(entries))
	for _, e := range entries {
		full := filepath.Join(repoRoot, filepath.FromSlash(e.Path))
		body, err := readText(full)
		if err != nil {
			continue
		}
		tokens := append(retrieval.NormalizeText(e.Path), retrieval.NormalizeText(body)...)
		if len(tokens) > 256 {
			tokens = tokens[:256]
		}
		docs = append(docs, model.Doc{Key: "file:" + e.Path, Kind: "file", Path: e.Path, Title: filepath.Base(e.Path), Body: body, Tokens: tokens})
	}
	return docs, nil
}

func mustJSON(v any) *mcp.CallToolResult {
	r, err := jsonResult(v)
	if err != nil {
		return errResult(err.Error())
	}
	return r
}
