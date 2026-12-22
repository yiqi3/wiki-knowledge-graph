package mcp

import (
	"encoding/json"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"

	"repo-wiki/internal/storage"
)

func TestWorktreeSnapshotsAndSharedKnowledge(t *testing.T) {
	main := t.TempDir()
	git := func(args ...string) {
		t.Helper()
		cmd := exec.Command("git", args...)
		cmd.Dir = main
		if out, err := cmd.CombinedOutput(); err != nil {
			t.Fatalf("%v %s", err, out)
		}
	}
	git("init", "-q")
	source := func(root, symbol string) {
		t.Helper()
		if err := os.WriteFile(filepath.Join(root, "main.go"), []byte("package sample\nfunc "+symbol+"() {}\n"), 0600); err != nil {
			t.Fatal(err)
		}
	}
	source(main, "PrimaryOnly")
	git("add", ".")
	git("-c", "user.name=test", "-c", "user.email=test@example.invalid", "commit", "-qm", "base")
	linked := filepath.Join(t.TempDir(), "分支 1")
	git("worktree", "add", "--detach", "-q", linked)
	source(linked, "SecondaryOnly")
	cs := connectTestClient(t, Deps{Config: testConfig(t)})
	init := func(root string) storage.Project {
		var p storage.Project
		raw := callTool(t, cs, "kb_project", map[string]any{"action": "init", "repo_root": root})
		if err := json.Unmarshal([]byte(raw), &p); err != nil {
			t.Fatal(err)
		}
		return p
	}
	a, b := init(main), init(linked)
	if a.ProjectID != b.ProjectID || a.WorkspaceID == b.WorkspaceID || b.WorkspaceID == "" || init(linked).WorkspaceID != b.WorkspaceID {
		t.Fatal(a, b)
	}
	call := func(p storage.Project, name string, args map[string]any) string {
		args["project_id"] = p.ProjectID
		args["workspace_id"] = p.WorkspaceID
		return callTool(t, cs, name, args)
	}
	call(a, "kb_project", map[string]any{"action": "scan"})
	call(b, "kb_index", map[string]any{"action": "full"})
	callTool(t, cs, "kb_knowledge_write", map[string]any{"project_id": a.ProjectID, "kind": "card", "path": "shared.md", "title": "共享决策", "content": "SharedKnowledge", "status": "verified", "source_files": []string{"main.go"}, "basis": "已核实"})
	for _, item := range []struct {
		p          storage.Project
		own, other string
	}{{a, "PrimaryOnly", "SecondaryOnly"}, {b, "SecondaryOnly", "PrimaryOnly"}} {
		for _, q := range []string{item.own, item.other, "SharedKnowledge"} {
			got := call(item.p, "kb_context", map[string]any{"query": q})
			var resp struct {
				Knowledge []any `json:"knowledge"`
			}
			if json.Unmarshal([]byte(got), &resp) != nil || (len(resp.Knowledge) > 0) != (q != item.other) {
				t.Fatalf("%s %s", q, got)
			}
		}
		for _, mode := range []string{"impact", "deps"} {
			result := call(item.p, "kb_graph", map[string]any{"action": mode, "node": item.own, "full": true})
			if !strings.Contains(result, "hops") || !strings.Contains(result, item.own) || strings.Contains(result, item.other) {
				t.Fatal(result)
			}
		}
		graph := call(item.p, "kb_graph", map[string]any{"action": "neighbors", "node": item.own})
		if !strings.Contains(graph, item.own) || strings.Contains(graph, item.other) {
			t.Fatal(graph)
		}
		changes := call(item.p, "kb_changes", map[string]any{"action": "impact"})
		if strings.Contains(changes, "main.go") != (item.p.WorkspaceID == b.WorkspaceID) {
			t.Fatal(changes)
		}
	}
	if !strings.Contains(call(b, "kb_session_close", map[string]any{}), "possibly_stale") {
		t.Fatal("未命中共享来源")
	}
	git("worktree", "remove", "--force", linked)
	if !callToolRaw(t, cs, "kb_index", map[string]any{"action": "status", "project_id": a.ProjectID, "workspace_id": b.WorkspaceID}).IsError {
		t.Fatal("工作区已失效")
	}
}
