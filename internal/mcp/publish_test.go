package mcp

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"repo-wiki/internal/storage"
)

func TestPublishFailurePreservesKnowledge(t *testing.T) {
	cfg := testConfig(t)
	cs := connectTestClient(t, Deps{Config: cfg})
	repo := newGitRepo(t)
	raw := callTool(t, cs, "kb_project", map[string]any{"action": "init", "repo_root": repo})
	var p struct {
		ID string `json:"project_id"`
	}
	if err := json.Unmarshal([]byte(raw), &p); err != nil || p.ID == "" {
		t.Fatal(raw)
	}
	target := filepath.Join(storage.ProjectKnowledgeDir(repo), "card", "blocked.md")
	if err := os.MkdirAll(target, 0700); err != nil {
		t.Fatal(err)
	}
	args := map[string]any{"project_id": p.ID, "kind": "card", "path": "blocked.md", "title": "决策", "content": "不可发布"}
	if res := callToolRaw(t, cs, "kb_knowledge_write", args); !res.IsError {
		t.Fatal("文件发布应失败")
	}
	if err := os.Remove(target); err != nil {
		t.Fatal(err)
	}
	var out struct {
		Version int `json:"version"`
	}
	if got := callTool(t, cs, "kb_knowledge_write", args); json.Unmarshal([]byte(got), &out) != nil || out.Version != 1 {
		t.Fatal(got)
	}
}

func TestRollbackPublishesVersionAndPreservesOtherTopics(t *testing.T) {
	cfg := testConfig(t)
	cs := connectTestClient(t, Deps{Config: cfg})
	repo := newGitRepo(t)
	var p struct {
		ID string `json:"project_id"`
	}
	if err := json.Unmarshal([]byte(callTool(t, cs, "kb_project", map[string]any{"action": "init", "repo_root": repo})), &p); err != nil {
		t.Fatal(err)
	}
	for _, body := range []string{"旧正文", "新正文"} {
		callTool(t, cs, "kb_knowledge_write", map[string]any{"project_id": p.ID, "kind": "card", "path": "design.md", "title": "决策", "content": body, "basis": "项目记录"})
		callTool(t, cs, "kb_memory", map[string]any{"project_id": p.ID, "action": "write", "topic": "决策", "content": body})
	}
	callTool(t, cs, "kb_memory", map[string]any{"project_id": p.ID, "action": "write", "topic": "其他", "content": "保留约定"})
	for _, key := range []string{"card:card/design.md", "memory:决策"} {
		callTool(t, cs, "kb_maintenance", map[string]any{"project_id": p.ID, "action": "rollback", "doc_key": key, "version": 1})
	}
	root := storage.ProjectDataDir(repo)
	data, err := os.ReadFile(filepath.Join(root, "knowledge", "card", "design.md"))
	if err != nil || string(data) != "旧正文" {
		t.Fatalf("%s %v", data, err)
	}
	data, err = os.ReadFile(filepath.Join(root, "memory", "PROJECT.md"))
	if err != nil || !strings.Contains(string(data), "保留约定") || !strings.HasSuffix(strings.TrimSpace(string(data)), "旧正文") {
		t.Fatalf("%s %v", data, err)
	}
}
