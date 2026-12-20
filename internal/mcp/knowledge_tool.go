// knowledge_tool 实现 kb_knowledge_write：路径安全校验、文件写入与文档索引更新。
package mcp

import (
	"context"
	"os"
	"path/filepath"
	"strings"

	"github.com/modelcontextprotocol/go-sdk/mcp"

	"repo-wiki/internal/model"
	"repo-wiki/internal/retrieval"
	"repo-wiki/internal/security"
)

var validKinds = map[string]bool{"card": true, "page": true, "memory": true}

func knowledgeRoot(cfgDataDir, projectID string) (string, error) {
	abs, err := filepath.Abs(cfgDataDir)
	if err != nil {
		return "", err
	}
	return filepath.Join(abs, "projects", projectID, "knowledge"), nil
}

func handleKnowledgeWrite(_ context.Context, deps Deps, in knowledgeWriteInput) (*mcp.CallToolResult, any, error) {
	if !validKinds[in.Kind] {
		return errResult("kind 必须是 card、page 或 memory"), nil, nil
	}
	if strings.TrimSpace(in.Title) == "" || strings.TrimSpace(in.Content) == "" {
		return errResult("title 与 content 不能为空"), nil, nil
	}
	status := in.Status
	if status == "" {
		status = "pending_verification"
	}
	if status != "pending_verification" && status != "verified" {
		return errResult("status 只能是 pending_verification 或 verified"), nil, nil
	}
	if status == "verified" && len(in.SourceFiles) == 0 {
		return errResult("标记为 verified 必须提供 source_files"), nil, nil
	}
	p, store, reg, err := openProject(deps.Config, in.ProjectID)
	if err != nil {
		return errResult(err.Error()), nil, nil
	}
	defer reg.Close()
	defer store.Close()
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
	if err := os.MkdirAll(filepath.Dir(target), 0o700); err != nil {
		return errResult("创建知识子目录失败"), nil, nil
	}
	if err := os.WriteFile(target, []byte(in.Content), 0o600); err != nil {
		return errResult("写入知识文件失败"), nil, nil
	}
	doc := model.Doc{
		Key: in.Kind + ":" + rel, Kind: in.Kind, Path: rel, Title: in.Title, Body: in.Content,
		Tokens: append(retrieval.NormalizeText(in.Title), retrieval.NormalizeText(in.Content)...),
	}
	if len(doc.Tokens) > 256 {
		doc.Tokens = doc.Tokens[:256]
	}
	if err := store.UpsertDocs([]model.Doc{doc}); err != nil {
		return errResult("更新检索索引失败"), nil, nil
	}
	return mustJSON(map[string]any{
		"project_id": p.ProjectID, "kind": in.Kind, "path": rel, "status": status,
		"source_files": in.SourceFiles, "basis": in.Basis,
	}), nil, nil
}
