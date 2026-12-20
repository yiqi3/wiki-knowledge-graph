package mcp

import (
	"encoding/json"
	"strings"
	"testing"

	"repo-wiki/internal/storage"
	"repo-wiki/internal/usage"
)

func TestStatsReportsOnlyExplicitUsage(t *testing.T) {
	cfg := testConfig(t)
	cs := connectTestClient(t, Deps{Config: cfg})
	initOut := callTool(t, cs, "kb_project", map[string]any{"action": "init", "repo_root": newGitRepo(t)})
	var p storage.Project
	if err := json.Unmarshal([]byte(initOut), &p); err != nil {
		t.Fatal(err)
	}
	stats := func() *usage.Summary {
		t.Helper()
		out := callTool(t, cs, "kb_project", map[string]any{"action": "stats", "project_id": p.ProjectID})
		var r struct {
			Summary *usage.Summary `json:"task_usage"`
		}
		if err := json.Unmarshal([]byte(out), &r); err != nil || !strings.Contains(out, "task_usage") || strings.Contains(out, "client-key") || strings.Contains(out, "task_key") {
			t.Fatal(out, err)
		}
		return r.Summary
	}
	callTool(t, cs, "kb_context", map[string]any{"query": "sample", "project_id": p.ProjectID})
	callTool(t, cs, "kb_session_close", map[string]any{"changed_files": []string{"main.go"}, "project_id": p.ProjectID})
	if stats() != nil {
		t.Fatal("不得通过请求数猜测使用行为")
	}
	s, err := storage.OpenProjectStore(cfg.DataDir, p.ProjectID)
	if err != nil {
		t.Fatal(err)
	}
	defer s.Close()
	if _, err := s.RecordTaskUsage(usage.Record{ID: "client-key", Context: true, Searched: true, Gap: true}); err != nil {
		t.Fatal(err)
	}
	if m := stats(); m == nil || m.Total != 1 || m.Context != 1 || m.Searched != 1 || m.Gaps != 1 || m.ContextOnly != 0 {
		t.Fatal(m)
	}
}
