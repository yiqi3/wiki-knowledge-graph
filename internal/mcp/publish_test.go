package mcp

import (
	"encoding/json"
	"os"
	"path/filepath"

	"testing"
)

func TestPublishFailurePreservesKnowledge(t *testing.T) {
	cfg := testConfig(t)
	cs := connectTestClient(t, Deps{Config: cfg})
	raw := callTool(t, cs, "kb_project", map[string]any{"action": "init", "repo_root": newGitRepo(t)})
	var p struct {
		ID string `json:"project_id"`
	}
	if err := json.Unmarshal([]byte(raw), &p); err != nil || p.ID == "" {
		t.Fatal(raw)
	}
	target := filepath.Join(cfg.DataDir, "projects", p.ID, "knowledge", "card", "blocked.md")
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
