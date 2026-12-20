// changes_tool 实现 kb_changes：Git 变更检测与受影响知识分析。
package mcp

import (
	"context"
	"strings"

	"github.com/modelcontextprotocol/go-sdk/mcp"

	"repo-wiki/internal/gitdiff"

	"repo-wiki/internal/model"
)

func handleChanges(_ context.Context, deps Deps, in changesInput) (*mcp.CallToolResult, any, error) {
	p, store, reg, err := openProject(deps.Config, in.ProjectID)
	if err != nil {
		return errResult(err.Error()), nil, nil
	}
	defer reg.Close()
	defer store.Close()
	var changes []model.Change
	switch in.Action {
	case "detect", "":
		if strings.TrimSpace(in.Base) != "" || strings.TrimSpace(in.Target) != "" {
			changes, err = gitdiff.Since(p.RepoRoot, in.Base, in.Target)
		} else {
			changes, err = gitdiff.WorkingChanges(p.RepoRoot)
		}
		if err != nil {
			return errResult(err.Error()), nil, nil
		}
		return mustJSON(map[string]any{"project_id": p.ProjectID, "changes": changes}), nil, nil
	case "impact":
		changes, err = gitdiff.WorkingChanges(p.RepoRoot)
		if err != nil {
			return errResult(err.Error()), nil, nil
		}
		docs, err := store.ListDocs()
		if err != nil {
			return errResult(err.Error()), nil, nil
		}
		affected := make([]map[string]any, 0)
		for _, ch := range changes {
			for _, d := range docs {
				if d.Path == ch.Path || (ch.OldPath != "" && d.Path == ch.OldPath) {
					affected = append(affected, map[string]any{
						"change": ch.Path, "status": ch.Status, "doc_key": d.Key,
						"doc_path": d.Path, "doc_kind": d.Kind,
						"basis": "文件路径直接匹配（推测，需确认）",
					})
				}
			}
		}
		return mustJSON(map[string]any{"project_id": p.ProjectID, "changes": changes, "affected": affected}), nil, nil
	default:
		return errResult("未知 action: " + in.Action), nil, nil
	}
}
