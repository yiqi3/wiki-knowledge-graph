// rebuild_cleanup_test 覆盖 kb_index 全量重建与 kb_maintenance cleanup 候选。
package mcp

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"

	gomcp "github.com/modelcontextprotocol/go-sdk/mcp"
)

func initScannedProject(t *testing.T) (*gomcp.ClientSession, string, string) {
	t.Helper()
	cfg := testConfig(t)
	cs := connectTestClient(t, Deps{Config: cfg})
	repo := newGitRepo(t)
	if err := os.WriteFile(filepath.Join(repo, "helper.go"), []byte("package main\nfunc helper() {}"), 0o600); err != nil {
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
	return cs, proj.ProjectID, repo
}

func TestIndexFullRebuildsAndKeepsKnowledge(t *testing.T) {
	cs, pid, repo := initScannedProject(t)
	card := callTool(t, cs, "kb_knowledge_write", map[string]any{
		"project_id": pid, "kind": "card", "path": "arch/main.md", "title": "入口",
		"content": "入口在 main.go", "status": "verified", "source_files": []string{"main.go"}, "basis": "读源码",
	})
	if !strings.Contains(card, `"written": true`) {
		t.Fatalf("写入知识卡失败: %s", card)
	}
	if err := os.Remove(filepath.Join(repo, "helper.go")); err != nil {
		t.Fatal(err)
	}
	for _, action := range []string{"full", "rebuild"} {
		out := callTool(t, cs, "kb_index", map[string]any{"project_id": pid, "action": action})
		if !strings.Contains(out, `"mode": "full"`) || !strings.Contains(out, `"action": "`+action+`"`) {
			t.Fatalf("%s 应返回 mode=full: %s", action, out)
		}
		if !strings.Contains(out, `"files": 1`) || !strings.Contains(out, `"docs": 2`) {
			t.Fatalf("重建后应剩 1 文件与 2 文档（含知识卡）: %s", out)
		}
	}
	status := callTool(t, cs, "kb_index", map[string]any{"project_id": pid, "action": "status"})
	if !strings.Contains(status, `"files": 1`) || !strings.Contains(status, `"docs": 2`) {
		t.Fatalf("状态应反映重建结果: %s", status)
	}
	ctx := callTool(t, cs, "kb_context", map[string]any{"project_id": pid, "query": "入口 main.go"})
	if !strings.Contains(ctx, "arch/main.md") {
		t.Fatalf("重建后用户知识应仍可被检索: %s", ctx)
	}
	graph := callTool(t, cs, "kb_graph", map[string]any{"project_id": pid, "action": "stats"})
	if !strings.Contains(graph, `"nodes": 2`) || !strings.Contains(graph, `"edges": 1`) {
		t.Fatalf("图谱应只剩重建后的 main.go 的 file 与 symbol 节点: %s", graph)
	}
}

func TestMaintenanceCleanupReturnsMissingSourcesWithoutDeleting(t *testing.T) {
	cs, pid, repo := initScannedProject(t)
	callTool(t, cs, "kb_knowledge_write", map[string]any{
		"project_id": pid, "kind": "card", "path": "arch/gone.md", "title": "旧文件",
		"content": "逻辑在 removed.go", "status": "verified", "source_files": []string{"removed.go"}, "basis": "读源码",
	})
	callTool(t, cs, "kb_knowledge_write", map[string]any{
		"project_id": pid, "kind": "card", "path": "arch/live.md", "title": "入口",
		"content": "入口在 main.go", "status": "verified", "source_files": []string{"main.go"}, "basis": "读源码",
	})
	if err := os.Remove(filepath.Join(repo, "main.go")); err != nil {
		t.Fatal(err)
	}
	out := callTool(t, cs, "kb_maintenance", map[string]any{"project_id": pid, "action": "cleanup"})
	if !strings.Contains(out, `"dry_run": true`) {
		t.Fatalf("cleanup 应声明 dry_run: %s", out)
	}
	if !strings.Contains(out, `"doc_key": "card:card/arch/gone.md"`) || !strings.Contains(out, `"removed.go"`) {
		t.Fatalf("应检出引用不存在源码的文档: %s", out)
	}
	if !strings.Contains(out, `"doc_key": "card:card/arch/live.md"`) || !strings.Contains(out, `"main.go"`) {
		t.Fatalf("main.go 被删后该卡片也应成为候选: %s", out)
	}
	if strings.Contains(out, `"doc_key": "file:main.go"`) {
		t.Fatalf("源码文件文档不应进入清理候选: %s", out)
	}
	versions := callTool(t, cs, "kb_maintenance", map[string]any{"project_id": pid, "action": "versions", "doc_key": "card:card/arch/gone.md"})
	if !strings.Contains(versions, `"version": 1`) {
		t.Fatalf("dry_run 不得删除版本记录: %s", versions)
	}
	status := callTool(t, cs, "kb_index", map[string]any{"project_id": pid, "action": "status"})
	if !strings.Contains(status, `"docs": 4`) || !strings.Contains(status, `"files": 2`) {
		t.Fatalf("dry_run 不得删除知识文档: %s", status)
	}
}
