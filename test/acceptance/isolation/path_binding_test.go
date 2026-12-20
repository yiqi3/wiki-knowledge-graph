// path_binding_test 验证路径绑定、歧义项目选择与符号链接别名不会造成串库。
package isolationaccept

import (
	"os"
	"path/filepath"
	"testing"

	"repo-wiki/internal/storage"
)

func TestAmbiguousProjectSelectionRejected(t *testing.T) {
	dataDir := t.TempDir()
	client := newMCPClient(t, dataDir)
	initMCPProject(t, client, fakeRepo(t, map[string]string{"main.go": "package main\nfunc A() {}\n"}))
	initMCPProject(t, client, fakeRepo(t, map[string]string{"main.go": "package main\nfunc B() {}\n"}))
	// 多项目环境下不指定 project_id 必须报错，不能默默选中某一个项目。
	for _, tc := range []struct {
		name string
		args map[string]any
	}{
		{"kb_context", map[string]any{"query": "main"}},
		{"kb_project", map[string]any{"action": "status"}},
		{"kb_knowledge_write", map[string]any{"kind": "card", "path": "a.md", "title": "t", "content": "c"}},
		{"kb_memory", map[string]any{"action": "read"}},
	} {
		if _, isErr := client.call(tc.name, tc.args); !isErr {
			t.Fatalf("%s 在多项目下省略 project_id 必须报错", tc.name)
		}
	}
}

func TestSubdirAndSymlinkBinding(t *testing.T) {
	dataDir := t.TempDir()
	repoA := fakeRepo(t, map[string]string{"sub/inner.go": "package sub\nfunc Inner() {}\n"})
	repoB := fakeRepo(t, map[string]string{"main.go": "package main\nfunc B() {}\n"})
	reg, err := storage.OpenRegistry(dataDir)
	if err != nil {
		t.Fatal(err)
	}
	defer reg.Close()
	pA, err := reg.RegisterProject(repoA)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := reg.RegisterProject(filepath.Join(repoA, "sub")); err == nil {
		t.Fatal("仓库子目录不得被注册成独立项目")
	}
	// 指向同一仓库的符号链接必须解析到同一 project_id，不得产生第二个身份。
	link := filepath.Join(t.TempDir(), "alias")
	if err := os.Symlink(repoA, link); err != nil {
		t.Skipf("当前环境不支持符号链接: %v", err)
	}
	alias, err := reg.RegisterProject(link)
	if err != nil {
		t.Fatalf("符号链接别名应可解析: %v", err)
	}
	if alias.ProjectID != pA.ProjectID {
		t.Fatalf("符号链接别名不应生成新项目: %s vs %s", alias.ProjectID, pA.ProjectID)
	}
	pB, err := reg.RegisterProject(repoB)
	if err != nil {
		t.Fatal(err)
	}
	if pB.ProjectID == pA.ProjectID {
		t.Fatal("不同仓库必须得到不同 project_id")
	}
}
