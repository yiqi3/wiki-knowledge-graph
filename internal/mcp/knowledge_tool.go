// knowledge_tool 实现 kb_knowledge_write：证据校验、冲突保留、文件落盘与索引更新。
package mcp

import (
	"context"
	"os"
	"path/filepath"

	"github.com/modelcontextprotocol/go-sdk/mcp"

	"repo-wiki/internal/lifecycle"
	"repo-wiki/internal/security"
)

func knowledgeRoot(cfgDataDir, projectID string) (string, error) {
	abs, err := filepath.Abs(cfgDataDir)
	if err != nil {
		return "", err
	}
	return filepath.Join(abs, "projects", projectID, "knowledge"), nil
}

func handleKnowledgeWrite(ctx context.Context, deps Deps, in knowledgeWriteInput) (*mcp.CallToolResult, any, error) {
	status := in.Status
	if status == "" {
		status = "pending_verification"
	}
	p, store, reg, err := openProject(deps.Config, in.ProjectID)
	if err != nil {
		return errResult(err.Error()), nil, nil
	}
	defer reg.Close()
	defer store.Close()
	taskCtx, done, err := deps.start(ctx, p.ProjectID, "writing")
	if err != nil {
		return errResult(err.Error()), nil, nil
	}
	defer done()
	store = store.WithContext(taskCtx)

	root, err := knowledgeRoot(deps.Config.DataDir, p.ProjectID)
	if err != nil {
		return errResult(err.Error()), nil, nil
	}
	if err := os.MkdirAll(root, 0o700); err != nil {
		return errResult("创建知识目录失败"), nil, nil
	}
	rel := in.Kind + "/" + filepath.ToSlash(in.Path)
	target, err := security.ResolveForWrite(root, rel)
	if err != nil {
		return errResult("知识路径不合法或超出允许目录"), nil, nil
	}
	out, err := lifecycle.WriteKnowledge(store, lifecycle.WriteInput{
		DocKey: in.Kind + ":" + rel, Path: rel, Kind: in.Kind, Title: in.Title, Body: in.Content,
		Status: status, Basis: in.Basis, SourceFiles: in.SourceFiles, Module: in.Module, Symbols: in.Symbols, Summary: in.Summary, Actor: "ai",
	}, "")
	if err != nil {
		return errResult(err.Error()), nil, nil
	}
	if !out.Written {
		return mustJSON(map[string]any{
			"project_id": p.ProjectID, "kind": in.Kind, "path": rel, "written": false,
			"conflict_recorded": out.ConflictRecorded, "status": out.Status, "note": out.Note,
		}), nil, nil
	}
	if err := os.MkdirAll(filepath.Dir(target), 0o700); err != nil {
		return errResult("创建知识子目录失败"), nil, nil
	}
	if err := os.WriteFile(target, []byte(in.Content), 0o600); err != nil {
		return errResult("写入知识文件失败"), nil, nil
	}
	return mustJSON(map[string]any{
		"project_id": p.ProjectID, "kind": in.Kind, "path": rel, "written": true,
		"status": out.Status, "version": out.Version, "source_files": in.SourceFiles, "basis": in.Basis,
	}), nil, nil
}
