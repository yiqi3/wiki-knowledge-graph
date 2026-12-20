// worktree_test 独立验证真实 Git Worktree 共享项目身份且工作区、会话互不覆盖。
package identityaccept

import (
	"os"
	"path/filepath"
	"testing"

	"repo-wiki/internal/storage"
)

func TestRealWorktreesShareProjectIdentity(t *testing.T) {
	r := newGitRepo(t, map[string]string{"main.go": "package main\nfunc Main() {}\n"})
	wt1 := filepath.Join(t.TempDir(), "wt-one")
	wt2 := filepath.Join(t.TempDir(), "wt-two")
	r.git("worktree", "add", "-q", "-b", "feat-one", wt1)
	r.git("worktree", "add", "-q", "-b", "feat-two", wt2)
	dataDir := t.TempDir()
	main := registerProject(t, dataDir, r.dir)
	syncRepo(t, main)
	writeCard(t, main.store, "card:main", "main.md", "主工作区知识", "sharedworktreetoken 主工作区共享知识")
	for _, wt := range []string{wt1, wt2} {
		info, err := os.Stat(filepath.Join(wt, ".git"))
		if err != nil || info.IsDir() {
			t.Fatalf("前置条件失败：Worktree 的 .git 应为文件: %v", err)
		}
		env := registerProject(t, dataDir, wt)
		if env.id != main.id {
			t.Fatalf("Worktree 应共享主工作区 project_id: main=%s wt=%s", main.id, env.id)
		}
		if hits := hitKeys(t, env.store, []string{"sharedworktreetoken"}); !contains(hits, "card:main") {
			t.Fatalf("通过 Worktree 打开的项目库应能看到同一份知识: %v", hits)
		}
	}
	reg, err := storage.OpenRegistry(dataDir)
	if err != nil {
		t.Fatal(err)
	}
	defer reg.Close()
	resolved, err := reg.ResolveProject(main.id)
	if err != nil {
		t.Fatalf("主 project_id 应可解析: %v", err)
	}
	wantMain, err := filepath.EvalSymlinks(r.dir)
	if err != nil {
		t.Fatal(err)
	}
	if resolved.RepoRoot != wantMain {
		t.Fatalf("Worktree 注册不应覆盖主工作区路径: got=%s want=%s", resolved.RepoRoot, wantMain)
	}
	list, err := reg.ListProjects()
	if err != nil {
		t.Fatal(err)
	}
	if len(list) != 1 {
		t.Fatalf("同一仓库多个 Worktree 只应有一个项目: %+v", list)
	}
	paths := []struct{ ws, path string }{{"ws-main", r.dir}, {"ws-wt1", wt1}, {"ws-wt2", wt2}}
	for _, item := range paths {
		if err := main.store.EnsureWorkspace(item.ws, item.path); err != nil {
			t.Fatal(err)
		}
		if err := main.store.EnsureSession("sess-"+item.ws, item.ws); err != nil {
			t.Fatal(err)
		}
	}
	// 再次注册 Worktree 后工作区与会话记录仍应完整保留。
	_ = registerProject(t, dataDir, wt1)
	dbPath := filepath.Join(dataDir, "projects", main.id, "project.db")
	wsRows := queryRows(t, dbPath, "SELECT workspace_id, path FROM workspaces ORDER BY workspace_id")
	if len(wsRows) != len(paths) {
		t.Fatalf("三个 Worktree 的工作区应分别保留: %+v", wsRows)
	}
	for i, row := range wsRows {
		want, err := filepath.EvalSymlinks(paths[i].path)
		if err != nil {
			t.Fatal(err)
		}
		if row[0] != paths[i].ws || row[1] != want {
			t.Fatalf("工作区记录被覆盖或错位: got=%v want=[%s %s]", row, paths[i].ws, want)
		}
	}
	sessRows := queryRows(t, dbPath, "SELECT session_id, workspace_id FROM sessions ORDER BY session_id")
	wantSess := [][]string{{"sess-ws-main", "ws-main"}, {"sess-ws-wt1", "ws-wt1"}, {"sess-ws-wt2", "ws-wt2"}}
	if len(sessRows) != len(wantSess) {
		t.Fatalf("三个会话应分别保留: %+v", sessRows)
	}
	for i, row := range sessRows {
		if row[0] != wantSess[i][0] || row[1] != wantSess[i][1] {
			t.Fatalf("会话记录被覆盖或错位: got=%v want=%v", row, wantSess[i])
		}
	}
}

func TestWorktreeRegisteredBeforeMainKeepsMainRoot(t *testing.T) {
	r := newGitRepo(t, map[string]string{"main.go": "package main\nfunc Main() {}\n"})
	wt := filepath.Join(t.TempDir(), "wt-first")
	r.git("worktree", "add", "-q", "-b", "feat", wt)
	dataDir := t.TempDir()
	first := registerProject(t, dataDir, wt)
	writeCard(t, first.store, "card:first", "first.md", "先注册 Worktree", "wtfirsttoken 先注册知识")
	main := registerProject(t, dataDir, r.dir)
	if main.id != first.id {
		t.Fatalf("先注册 Worktree 再注册主仓库也应共享 project_id: wt=%s main=%s", first.id, main.id)
	}
	wantMain, err := filepath.EvalSymlinks(r.dir)
	if err != nil {
		t.Fatal(err)
	}
	if main.repo != wantMain {
		t.Fatalf("主工作区注册后项目根应指向主工作区: got=%s want=%s", main.repo, wantMain)
	}
	if hits := hitKeys(t, main.store, []string{"wtfirsttoken"}); !contains(hits, "card:first") {
		t.Fatalf("先注册 Worktree 写入的知识在主工作区应可见: %v", hits)
	}
	reg, err := storage.OpenRegistry(dataDir)
	if err != nil {
		t.Fatal(err)
	}
	defer reg.Close()
	list, err := reg.ListProjects()
	if err != nil {
		t.Fatal(err)
	}
	if len(list) != 1 {
		t.Fatalf("先注册 Worktree 不应产生额外项目: %+v", list)
	}
}

func TestWorktreeSubdirectoriesRejected(t *testing.T) {
	r := newGitRepo(t, map[string]string{"main.go": "package main\nfunc Main() {}\n"})
	wt := filepath.Join(t.TempDir(), "wt-sub")
	r.git("worktree", "add", "-q", "-b", "feat-sub", wt)
	reg, err := storage.OpenRegistry(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	defer reg.Close()
	for _, root := range []string{r.dir, wt} {
		sub := filepath.Join(root, "sub")
		if err := os.MkdirAll(sub, 0o700); err != nil {
			t.Fatal(err)
		}
		if _, err := reg.RegisterProject(sub); err == nil {
			t.Fatalf("仓库或 Worktree 的子目录不得被注册: %s", sub)
		}
	}
}
