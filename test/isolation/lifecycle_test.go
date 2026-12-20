// lifecycle_test 验证 Worktree、项目改名移动、远程地址变化与删除后重新初始化。
package isolation

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"repo-wiki/internal/storage"
)

func TestMultipleWorktreesShareProject(t *testing.T) {
	mainRepo := newGitRepo(t, "main-repo")
	wt := filepath.Join(t.TempDir(), "wt")
	gitRun(t, mainRepo, "worktree", "add", "-q", "-b", "feature", wt)
	f := newFixture(t)
	mainProj := f.register(mainRepo)
	wtProj, err := f.reg.RegisterProject(wt)
	if err != nil {
		t.Fatalf("Worktree 应能注册并共享项目身份，实际报错: %v", err)
	}
	if wtProj.ProjectID != mainProj.ProjectID {
		t.Fatalf("Worktree 应共享主工作区 project_id: main=%s worktree=%s", mainProj.ProjectID, wtProj.ProjectID)
	}
	store := f.openStore(mainProj.ProjectID)
	// 两个工作区路径分别记录，会话各自归属自己的工作区。
	if err := store.EnsureWorkspace("ws-main", mainRepo); err != nil {
		t.Fatal(err)
	}
	if err := store.EnsureWorkspace("ws-wt", wt); err != nil {
		t.Fatal(err)
	}
	if err := store.EnsureSession("sess-main", "ws-main"); err != nil {
		t.Fatal(err)
	}
	if err := store.EnsureSession("sess-wt", "ws-wt"); err != nil {
		t.Fatal(err)
	}
	db := openProjectDB(t, f.dataDir, mainProj.ProjectID)
	gotMain := queryColumn(t, db, `SELECT path FROM workspaces WHERE workspace_id = 'ws-main'`)
	gotWT := queryColumn(t, db, `SELECT path FROM workspaces WHERE workspace_id = 'ws-wt'`)
	if len(gotMain) != 1 || gotMain[0] != mainRepo || len(gotWT) != 1 || gotWT[0] != wt {
		t.Fatalf("Worktree 工作区路径记录异常: main=%v wt=%v", gotMain, gotWT)
	}
	wtSession := queryColumn(t, db, `SELECT workspace_id FROM sessions WHERE session_id = 'sess-wt'`)
	if len(wtSession) != 1 || wtSession[0] != "ws-wt" {
		t.Fatalf("Worktree 会话应归属自己的工作区: %v", wtSession)
	}
}

func TestProjectMoveKeepsIdentityAndKnowledge(t *testing.T) {
	parent := t.TempDir()
	oldDir := filepath.Join(parent, "old-name")
	if err := os.MkdirAll(filepath.Join(oldDir, ".git"), 0o700); err != nil {
		t.Fatal(err)
	}
	writeFile(t, oldDir, "main.go", "package main\nfunc Main() {}\n")
	f := newFixture(t)
	old := f.register(oldDir)
	store := f.openStore(old.ProjectID)
	scanProject(t, store, oldDir)
	writeCard(t, store, "card:keep", "keep.md", "迁移保留", "renameonly 迁移知识")
	newDir := filepath.Join(parent, "new-name")
	if err := os.Rename(oldDir, newDir); err != nil {
		t.Fatal(err)
	}
	newProj, err := f.reg.RegisterProject(newDir)
	if err != nil {
		t.Fatalf("移动后的仓库应能注册: %v", err)
	}
	if newProj.ProjectID != old.ProjectID {
		t.Fatalf("项目移动后身份不应改变: old=%s new=%s", old.ProjectID, newProj.ProjectID)
	}
	if _, err := f.reg.ResolveProject(old.ProjectID); err != nil {
		t.Fatalf("旧 project_id 应继续可解析: %v", err)
	}
	list, err := f.reg.ListProjects()
	if err != nil {
		t.Fatal(err)
	}
	if len(list) != 1 {
		t.Fatalf("移动后不应多出一个项目: %+v", list)
	}
	if hits := hitKeys(t, store, []string{"renameonly"}); !contains(hits, "card:keep") {
		t.Fatalf("移动后旧知识不应丢失: %v", hits)
	}
}

func TestRemoteURLChangeKeepsIdentity(t *testing.T) {
	repo := newGitRepo(t, "repo")
	gitRun(t, repo, "remote", "add", "origin", "https://example.invalid/alpha.git")
	f := newFixture(t)
	p := f.register(repo)
	store := f.openStore(p.ProjectID)
	scanProject(t, store, repo)
	writeCard(t, store, "card:remote", "remote.md", "远程地址", "remoteonly 变更测试知识")
	gitRun(t, repo, "remote", "set-url", "origin", "https://example.invalid/beta.git")
	gitRun(t, repo, "remote", "add", "mirror", "https://example.invalid/gamma.git")
	again, err := f.reg.RegisterProject(repo)
	if err != nil {
		t.Fatal(err)
	}
	if again.ProjectID != p.ProjectID {
		t.Fatalf("远程地址变化不应改变项目身份: %s -> %s", p.ProjectID, again.ProjectID)
	}
	if hits := hitKeys(t, store, []string{"remoteonly"}); !contains(hits, "card:remote") {
		t.Fatalf("远程地址变化后知识不应丢失: %v", hits)
	}
}

func TestDeleteThenReinitializeIsClean(t *testing.T) {
	f := newFixture(t)
	repo := newRepoDir(t, "repo")
	writeFile(t, repo, "main.go", "package main\nfunc Main() {}\n")
	old := f.register(repo)
	store := f.openStore(old.ProjectID)
	scanProject(t, store, repo)
	writeCard(t, store, "card:old", "old.md", "旧知识", "deletedonly 旧项目内容")
	if err := store.Close(); err != nil {
		t.Fatal(err)
	}
	if err := f.reg.DeleteProject(old.ProjectID); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(filepath.Join(f.dataDir, "projects", old.ProjectID)); !os.IsNotExist(err) {
		t.Fatalf("删除后旧项目数据目录应消失: %v", err)
	}
	if _, err := f.reg.ResolveProject(old.ProjectID); err == nil {
		t.Fatal("删除后旧 project_id 不得再解析")
	}
	if _, err := storage.OpenProjectStore(f.dataDir, old.ProjectID); err == nil {
		t.Fatal("删除后旧 project_id 不得再打开项目库")
	}
	fresh := f.register(repo)
	if fresh.ProjectID == old.ProjectID {
		t.Fatal("重新初始化应生成新的 project_id，避免继承旧身份")
	}
	freshStore := f.openStore(fresh.ProjectID)
	if keys := docKeys(t, freshStore); len(keys) != 0 {
		t.Fatalf("重新初始化后不得残留旧项目知识: %v", keys)
	}
	scanProject(t, freshStore, repo)
	if hits := hitKeys(t, freshStore, []string{"deletedonly"}); len(hits) != 0 {
		t.Fatalf("重新初始化后旧知识不应可检索: %v", hits)
	}
	if hits := hitKeys(t, freshStore, []string{"main"}); len(hits) == 0 {
		t.Fatalf("重新初始化后应能检索到当前源码: %v", hits)
	}
}

func TestRemoteAddressDoesNotAffectQuery(t *testing.T) {
	repo := newGitRepo(t, "repo")
	f := newFixture(t)
	p := f.register(repo)
	store := f.openStore(p.ProjectID)
	writeCard(t, store, "card:x", "x.md", "甲", "remotequery 内容")
	gitRun(t, repo, "remote", "add", "origin", "https://example.invalid/alpha.git")
	if hits := hitKeys(t, store, []string{"remotequery"}); !contains(hits, "card:x") {
		t.Fatalf("远程地址配置前写入的知识应仍可检索: %v", hits)
	}
	if !strings.Contains(p.RepoRoot, "repo") {
		t.Fatalf("项目路径记录异常: %s", p.RepoRoot)
	}
}
