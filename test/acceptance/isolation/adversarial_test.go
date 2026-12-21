// adversarial_test 用越界路径、未知项目标识与符号链接目录验证隔离边界。
package isolationaccept

import (
	"os"
	"path/filepath"
	"testing"

	"repo-wiki/internal/storage"
)

func TestUnknownProjectIDRejected(t *testing.T) {
	dataDir := t.TempDir()
	client := newMCPClient(t, dataDir)
	known := initMCPProject(t, client, fakeRepo(t, map[string]string{"main.go": "package main\nfunc A() {}\n"}))
	_ = known
	unknown := "00000000-0000-4000-8000-000000000001"
	for _, tc := range []struct {
		name string
		args map[string]any
	}{
		{"kb_context", map[string]any{"project_id": unknown, "query": "main"}},
		{"kb_project", map[string]any{"action": "status", "project_id": unknown}},
		{"kb_graph", map[string]any{"project_id": unknown, "action": "nodes", "node": "main"}},
		{"kb_knowledge_write", map[string]any{"project_id": unknown, "kind": "card", "path": "x.md", "title": "t", "content": "c"}},
		{"kb_memory", map[string]any{"project_id": unknown, "action": "read"}},
		{"kb_index", map[string]any{"project_id": unknown, "action": "status"}},
	} {
		if _, isErr := client.call(tc.name, tc.args); !isErr {
			t.Fatalf("%s 对未注册项目必须报错", tc.name)
		}
	}
	for _, bad := range []string{"../etc", "not-a-uuid"} {
		if _, isErr := client.call("kb_context", map[string]any{"project_id": bad, "query": "main"}); !isErr {
			t.Fatalf("非法项目标识 %q 必须报错", bad)
		}
	}
}

func TestKnowledgeWriteCannotEscapeProjectDir(t *testing.T) {
	dataDir := t.TempDir()
	client := newMCPClient(t, dataDir)
	repoA := fakeRepo(t, map[string]string{"main.go": "package main\nfunc A() {}\n"})
	repoB := fakeRepo(t, map[string]string{"main.go": "package main\nfunc B() {}\n"})
	idA := initMCPProject(t, client, repoA)
	idB := initMCPProject(t, client, repoB)
	client.mustCall("kb_knowledge_write", map[string]any{
		"project_id": idA, "kind": "card", "path": "secret.md", "title": "甲机密", "content": "alpha-secret-token",
	})
	escapePath := "../../" + idA + "/knowledge/card/evil.md"
	if out, isErr := client.call("kb_knowledge_write", map[string]any{
		"project_id": idB, "kind": "card", "path": escapePath, "title": "越界", "content": "beta-escape-token",
	}); !isErr {
		// 若未拒绝，也必须落回 B 自己的目录内，绝不能改动 A 的知识文件。
		t.Logf("越界写入返回成功，需进一步确认落盘位置: %s", out)
	}
	secretA := filepath.Join(storage.ProjectKnowledgeDir(repoA), "card", "secret.md")
	if body := readFile(t, secretA); body != "alpha-secret-token" {
		t.Fatalf("B 项目写入改动了 A 项目的知识文件: %s", body)
	}
	// 在 B 的根内也不得出现指向 A 数据目录的逃逸文件。
	if _, err := os.Stat(filepath.Join(storage.ProjectKnowledgeDir(repoA), "card", "evil.md")); !os.IsNotExist(err) {
		t.Fatalf("A 项目目录被 B 项目写入越界文件: %v", err)
	}
}

func TestDeleteProjectRejectsSymlinkDataDir(t *testing.T) {
	dataDir := t.TempDir()
	repo := fakeRepo(t, map[string]string{"main.go": "package main\nfunc A() {}\n"})
	p := registerProject(t, dataDir, repo)
	if err := p.store.Close(); err != nil {
		t.Fatal(err)
	}
	outside := t.TempDir()
	marker := filepath.Join(outside, "keep.txt")
	if err := os.WriteFile(marker, []byte("do-not-delete"), 0o600); err != nil {
		t.Fatal(err)
	}
	projectDir := filepath.Join(repo, "wiki")
	if err := os.RemoveAll(projectDir); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(outside, projectDir); err != nil {
		t.Skipf("当前环境不支持符号链接: %v", err)
	}
	reg, err := storage.OpenRegistry(dataDir)
	if err != nil {
		t.Fatal(err)
	}
	defer reg.Close()
	if err := reg.DeleteProject(p.id); err == nil {
		t.Fatal("项目目录被替换成符号链接时，删除必须拒绝而不是跟随链接清理外部目录")
	}
	if _, err := os.Stat(marker); err != nil {
		t.Fatalf("外部目录被 DeleteProject 误删: %v", err)
	}
}
