// graph_test 覆盖 kb_graph 的默认精简输出、显式完整输出与直接调用筛选。
package mcp

import (
	"encoding/json"
	"os"
	"path/filepath"
	"testing"

	"repo-wiki/internal/graphusage"
)

func TestGraphImpactCompactAndFull(t *testing.T) {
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
	type impactOut struct {
		Files []struct {
			Path     string `json:"path"`
			Direct   int    `json:"direct"`
			Indirect int    `json:"indirect"`
		} `json:"files"`
		Summary struct {
			Nodes    int `json:"nodes"`
			Edges    int `json:"edges"`
			Files    int `json:"files"`
			Direct   int `json:"direct"`
			Indirect int `json:"indirect"`
		} `json:"summary"`
		Nodes []struct {
			ID   string `json:"id"`
			Name string `json:"name"`
		} `json:"nodes"`
		Edges []json.RawMessage `json:"edges"`
		Hops  map[string]int    `json:"hops"`
	}
	decode := func(args map[string]any) (string, impactOut) {
		t.Helper()
		raw := callTool(t, cs, "kb_graph", args)
		var out impactOut
		if err := json.Unmarshal([]byte(raw), &out); err != nil {
			t.Fatalf("图谱返回无法解析: %v %s", err, raw)
		}
		return raw, out
	}
	raw, out := decode(map[string]any{"project_id": proj.ProjectID, "action": "impact", "node": "leaf"})
	if len(out.Files) != 1 || out.Files[0].Path != "main.go" || out.Files[0].Direct != 1 || out.Files[0].Indirect != 1 {
		t.Fatalf("文件汇总不对: %+v", out.Files)
	}
	if out.Summary.Nodes != 3 || out.Summary.Edges != 2 || out.Summary.Files != 1 || out.Summary.Direct != 1 || out.Summary.Indirect != 1 {
		t.Fatalf("命中摘要不对: %+v", out.Summary)
	}
	var top map[string]json.RawMessage
	if err := json.Unmarshal([]byte(raw), &top); err != nil {
		t.Fatal(err)
	}
	for _, field := range []string{"nodes", "edges", "hops"} {
		if _, ok := top[field]; ok {
			t.Fatalf("默认精简输出不应含 %s: %s", field, raw)
		}
	}
	_, full := decode(map[string]any{"project_id": proj.ProjectID, "action": "impact", "node": "leaf", "full": true})
	if len(full.Nodes) != 3 || len(full.Edges) != 2 {
		t.Fatalf("full=true 应返回完整节点、边与跳数: nodes=%d edges=%d hops=%v", len(full.Nodes), len(full.Edges), full.Hops)
	}
	for _, n := range full.Nodes {
		want := map[string]int{"leaf": 0, "mid": 1, "top": 2}[n.Name]
		if full.Hops[n.ID] != want {
			t.Fatalf("full=true 跳数不对: %s=%d", n.Name, full.Hops[n.ID])
		}
	}
	_, direct := decode(map[string]any{"project_id": proj.ProjectID, "action": "impact", "node": "leaf", "direct": true})
	if direct.Summary.Nodes != 2 || direct.Summary.Edges != 1 || len(direct.Files) != 1 || direct.Files[0].Direct != 1 || direct.Files[0].Indirect != 0 {
		t.Fatalf("direct=true 汇总不对: %+v %+v", direct.Files, direct.Summary)
	}
	if len(direct.Nodes) != 0 || len(direct.Edges) != 0 || len(direct.Hops) != 0 {
		t.Fatalf("direct=true 默认仍应为精简输出: %+v", direct)
	}
}

func TestGraphImpactRecordsUsageEvidence(t *testing.T) {
	cs := connectTestClient(t, Deps{Config: testConfig(t)})
	repo := newGitRepo(t)
	body := "package main\nfunc leaf() {}\nfunc top() { leaf() }\n"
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
	callTool(t, cs, "kb_graph", map[string]any{"project_id": proj.ProjectID, "action": "impact", "node": "leaf"})
	entries := graphusage.Read(repo)
	if len(entries) != 1 || entries[0].Tool != "kb_graph" || entries[0].Action != "impact" || entries[0].Node != "leaf" {
		t.Fatalf("kb_graph impact 应记录证据: %+v", entries)
	}
}
