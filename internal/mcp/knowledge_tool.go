// knowledge_tool 实现 kb_knowledge_write：证据校验、冲突保留、文件落盘与索引更新。
package mcp

import (
	"context"
	"os"
	"path/filepath"

	"github.com/modelcontextprotocol/go-sdk/mcp"

	"repo-wiki/internal/lifecycle"
	"repo-wiki/internal/security"
	"repo-wiki/internal/storage"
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
	if !filepath.IsLocal(in.Path) || filepath.Clean(in.Path) == "." {
		return errResult("知识路径不合法或超出允许目录"), nil, nil
	}
	rel := in.Kind + "/" + filepath.ToSlash(filepath.Clean(in.Path))
	target, err := security.ResolveForWrite(root, rel)
	if err != nil {
		return errResult("知识路径不合法或超出允许目录"), nil, nil
	}
	out, err := saveKnowledgeFile(store, lifecycle.WriteInput{
		DocKey: in.Kind + ":" + rel, Path: rel, Kind: in.Kind, Title: in.Title, Body: in.Content,
		Status: status, Basis: in.Basis, SourceFiles: in.SourceFiles, Module: in.Module, Symbols: in.Symbols, Summary: in.Summary, Actor: "ai",
	}, target, []byte(in.Content))
	if err != nil {
		return errResult("知识写入失败，请检查路径、内容、状态和源码证据 source_files"), nil, nil
	}
	if !out.Written {
		return mustJSON(map[string]any{
			"project_id": p.ProjectID, "kind": in.Kind, "path": rel, "written": false,
			"conflict_recorded": out.ConflictRecorded, "status": out.Status, "note": out.Note,
		}), nil, nil
	}
	return mustJSON(map[string]any{
		"project_id": p.ProjectID, "kind": in.Kind, "path": rel, "written": true,
		"status": out.Status, "version": out.Version, "source_files": in.SourceFiles, "basis": in.Basis,
	}), nil, nil
}

// 先写同目录临时文件。文件发布失败时数据库回滚，冲突不会修改磁盘原文。
func saveKnowledgeFile(store *storage.Store, in lifecycle.WriteInput, target string, data []byte) (lifecycle.WriteOutcome, error) {
	var out lifecycle.WriteOutcome
	err := store.Transaction(func(tx *storage.Store) error {
		var err error
		out, err = lifecycle.WriteKnowledge(tx, in, "")
		if err != nil || !out.Written {
			return err
		}
		return publishFile(tx, target, data)

	})
	if err != nil {
		return lifecycle.WriteOutcome{}, err
	}
	return out, nil
}

func publishFile(tx *storage.Store, target string, data []byte) error {
	dir := filepath.Dir(target)
	if err := os.MkdirAll(dir, 0700); err != nil {
		return err
	}
	f, err := os.CreateTemp(dir, ".knowledge-*")
	if err != nil {
		return err
	}
	defer os.Remove(f.Name())
	_, err = f.Write(data)
	closeErr := f.Close()
	if err != nil {
		return err
	}
	if closeErr != nil {
		return closeErr
	}
	if err := tx.Context().Err(); err != nil {
		return err
	}
	return os.Rename(f.Name(), target)
}
