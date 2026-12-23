// changes_tool 实现 kb_changes：Git 变更检测与受影响知识分析。
package mcp

import (
	"context"
	"strings"

	"github.com/modelcontextprotocol/go-sdk/mcp"

	"repo-wiki/internal/gitdiff"
	"repo-wiki/internal/graphusage"
	"repo-wiki/internal/lifecycle"
	"repo-wiki/internal/model"
)

func handleChanges(ctx context.Context, deps Deps, in changesInput) (*mcp.CallToolResult, any, error) {
	p, store, reg, err := openProject(deps.Config, in.ProjectID, in.WorkspaceID)
	if err != nil {
		return errResult(err.Error()), nil, nil
	}
	defer reg.Close()
	defer store.Close()
	var changes []model.Change
	if in.Action != "" && in.Action != "detect" && in.Action != "impact" {
		return errResult("未知 action: " + in.Action), nil, nil
	}
	if strings.TrimSpace(in.Base) != "" || strings.TrimSpace(in.Target) != "" {
		changes, err = gitdiff.SinceContext(ctx, p.RepoRoot, in.Base, in.Target)
	} else {
		changes, err = gitdiff.WorkingChangesContext(ctx, p.RepoRoot)
	}
	if err != nil {
		return errResult(err.Error()), nil, nil
	}
	result := map[string]any{"project_id": p.ProjectID, "changes": changes}
	if in.Action == "impact" {
		affected, gaps, err := lifecycle.AnalyzeImpact(store.WithContext(ctx), changes)
		if err != nil {
			return errResult("分析受影响知识失败"), nil, nil
		}
		result["affected"], result["gaps"] = affected, gaps
		files := make([]string, 0, len(changes))
		for _, ch := range changes {
			files = append(files, ch.Path)
		}
		graphusage.Record(p.RepoRoot, p.ProjectID, "kb_changes", "impact", "", true, files)
	}
	return mustJSON(result), nil, nil
}
