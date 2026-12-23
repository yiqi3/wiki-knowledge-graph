// changes_evidence_test 覆盖 kb_changes impact 的证据写入。
package mcp

import (
	"encoding/json"
	"os"
	"os/exec"
	"path/filepath"
	"testing"

	"repo-wiki/internal/graphusage"
)

func TestChangesImpactRecordsUsageEvidence(t *testing.T) {
	cs := connectTestClient(t, Deps{Config: testConfig(t)})
	repo := t.TempDir()
	git := func(args ...string) {
		t.Helper()
		cmd := exec.Command("git", append([]string{"-c", "user.name=test", "-c", "user.email=test@example.invalid", "-c", "core.hooksPath=/dev/null"}, args...)...)
		cmd.Dir = repo
		if out, err := cmd.CombinedOutput(); err != nil {
			t.Fatalf("git %v 失败: %v %s", args, err, out)
		}
	}
	git("init", "-q")
	if err := os.WriteFile(filepath.Join(repo, "main.go"), []byte("package main\nfunc leaf() {}\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	git("add", "main.go")
	git("commit", "-q", "-m", "base")
	if err := os.WriteFile(filepath.Join(repo, "main.go"), []byte("package main\nfunc leaf() { println(1) }\n"), 0o600); err != nil {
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
	callTool(t, cs, "kb_changes", map[string]any{"project_id": proj.ProjectID, "action": "impact"})
	entries := graphusage.Read(repo)
	if len(entries) != 1 || entries[0].Tool != "kb_changes" || entries[0].Action != "impact" || len(entries[0].Files) == 0 {
		t.Fatalf("kb_changes impact 应记录证据: %+v", entries)
	}
}
