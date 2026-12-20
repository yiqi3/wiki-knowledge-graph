package mcp

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestContextScopeFiltersSymbolsRelationsAndHistory(t *testing.T) {
	cs := connectTestClient(t, Deps{Config: testConfig(t)})
	root := newGitRepo(t)
	for _, dir := range []string{"api", "api2"} {
		if err := os.Mkdir(filepath.Join(root, dir), 0700); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(filepath.Join(root, dir, "shared.go"), []byte("package demo\nfunc ComputeTotal(){}\nfunc ApplyTotal(){ComputeTotal()}\n"), 0600); err != nil {
			t.Fatal(err)
		}
	}
	callTool(t, cs, "kb_project", map[string]any{"action": "init", "repo_root": root})
	callTool(t, cs, "kb_project", map[string]any{"action": "scan"})
	callTool(t, cs, "kb_knowledge_write", map[string]any{"kind": "card", "path": "outside.md", "title": "计费决策", "content": "ComputeTotal", "module": "billing", "source_files": []string{"api/shared.go"}, "basis": "测试来源", "status": "verified"})
	args := map[string]any{"query": "ComputeTotal", "include_relations": true, "include_history": true, "scope": "path:api,ext:go"}
	got := callTool(t, cs, "kb_context", args)
	if !strings.Contains(got, "api/shared.go") || strings.Contains(got, "api2/") || strings.Contains(got, "outside.md") {
		t.Fatal(got)
	}
	args["scope"] = "module:billing,kind:card"
	got = callTool(t, cs, "kb_context", args)
	var resp struct {
		Knowledge []struct {
			Path string `json:"path"`
		} `json:"knowledge"`
	}
	if json.Unmarshal([]byte(got), &resp) != nil || len(resp.Knowledge) != 1 || resp.Knowledge[0].Path != "card/outside.md" {
		t.Fatal(got)
	}
	args["scope"] = "path:../outside"
	if !callToolRaw(t, cs, "kb_context", args).IsError {
		t.Fatal("无效范围不得回退全库")
	}
}
