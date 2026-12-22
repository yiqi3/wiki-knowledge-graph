// graph_test 覆盖 kb_graph 的直接调用筛选与按文件汇总。
package mcp

import (
	"encoding/json"
	"os"
	"path/filepath"
	"testing"
)

func TestGraphImpactSummarizesDirectCallers(t *testing.T) {
	cs := connectTestClient(t, Deps{Config: testConfig(t)})
	repo := newGitRepo(t)
	body := "package main\nfunc leaf() {}\nfunc mid() { leaf() }\nfunc top() { mid() }\n"
	if err := os.WriteFile(filepath.Join(repo, "main.go"), []byte(body), 0o600); err != nil {
		t.Fatal(err)
	}
	initOut := callTool(t, cs, "kb_project", map[string]any{"action": "init", "repo_root": repo})
	var proj struct {
		ProjectID string `json:"project_id"`
	}
	if err := json.Unmarshal([]byte(initOut), &proj); err != nil || proj.ProjectID == "" {
		t.Fatalf("init 返回缺少 project_id: %s", initOut)
	}
	callTool(t, cs, "kb_project", map[string]any{"action": "scan", "project_id": proj.ProjectID})
	var out struct {
		Files []struct {
			Path     string `json:"path"`
			Direct   int    `json:"direct"`
			Indirect int    `json:"indirect"`
		} `json:"files"`
		Hops map[string]int `json:"hops"`
	}
	raw := callTool(t, cs, "kb_graph", map[string]any{"project_id": proj.ProjectID, "action": "impact", "node": "leaf", "direct": true})
	if err := json.Unmarshal([]byte(raw), &out); err != nil {
		t.Fatalf("图谱返回无法解析: %v %s", err, raw)
	}
	if len(out.Files) != 1 || out.Files[0].Path != "main.go" || out.Files[0].Direct != 1 || out.Files[0].Indirect != 0 {
		t.Fatalf("直接调用汇总不对: %+v", out.Files)
	}
	for id, hop := range out.Hops {
		if id != "leaf" && hop > 1 {
			t.Fatalf("direct=true 不应返回多跳节点: %s=%d", id, hop)
		}
	}
}
