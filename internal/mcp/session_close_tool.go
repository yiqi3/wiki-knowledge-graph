// session_close_tool 实现 kb_session_close：任务结束维护与知识更新建议。
package mcp

import (
	"context"

	"github.com/modelcontextprotocol/go-sdk/mcp"

	"repo-wiki/internal/lifecycle"
)

func handleSessionClose(ctx context.Context, deps Deps, in sessionCloseInput) (*mcp.CallToolResult, any, error) {
	p, store, reg, err := openProject(deps.Config, in.ProjectID, in.WorkspaceID)
	if err != nil {
		return errResult(err.Error()), nil, nil
	}
	defer reg.Close()
	defer store.Close()
	taskCtx, done, err := deps.start(ctx, p.ProjectID, "closing")
	if err != nil {
		return errResult(err.Error()), nil, nil
	}
	defer done()
	store = store.WithContext(taskCtx)

	out, err := lifecycle.CloseSession(store, p.RepoRoot, lifecycle.CloseInput{
		Query: in.Query, ChangedFiles: in.ChangedFiles, Findings: in.Findings,
		Decisions: in.Decisions, Issues: in.Issues, VerifiedResults: in.VerifiedResults, CommitHash: in.CommitHash,
	})
	if err != nil {
		return errResult(err.Error()), nil, nil
	}
	result := mustJSON(map[string]any{
		"project_id": p.ProjectID, "summary": out.Summary, "changes": out.Changes,
		"affected_docs": out.AffectedDocs, "stale_marked": out.StaleMarked,
		"suggested_actions": out.SuggestedActions, "gaps": out.Gaps,
	})
	return result, nil, nil
}
