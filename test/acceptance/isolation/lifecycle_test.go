// lifecycle_test 独立验证 Worktree、改名移动、远程地址变化与删除后重新初始化。
package isolationaccept

import (
	"os"
	"path/filepath"
	"testing"

	"repo-wiki/internal/storage"
)

func TestMultipleWorktreesShareProjectIsolatedWorkspace(t *testing.T) {
	r := newGitRepo(t, map[string]string{"main.go": "package main\nfunc Main() {}\n"})
	wt := filepath.Join(t.TempDir(), "wt")
	r.git("worktree", "add", "-q", "-b", "feature", wt)
	dataDir := t.TempDir()
	mainProj := registerProject(t, dataDir, r.dir)
	reg, err := storage.OpenRegistry(dataDir)
	if err != nil {
		t.Fatal(err)
	}
	defer reg.Close()
	// 同一仓库的 Worktree 应共享项目身份，而不是被当成另一个项目或拒绝。
	wtProj, err := reg.RegisterProject(wt)
	if err != nil {
		t.Fatalf("Worktree 应能注册并共享项目身份，实际报错: %v", err)
	}
	if wtProj.ProjectID != mainProj.id {
		t.Fatalf("Worktree 应共享主工作区 project_id: main=%s worktree=%s", mainProj.id, wtProj.ProjectID)
	}
	// 两个工作区路径应分别记录，互不覆盖。
	if err := mainProj.store.EnsureWorkspace("ws-main", r.dir); err != nil {
		t.Fatal(err)
	}
	if err := mainProj.store.EnsureWorkspace("ws-wt", wt); err != nil {
		t.Fatal(err)
	}
	if err := mainProj.store.EnsureSession("sess-main", "ws-main"); err != nil {
		t.Fatal(err)
	}
	if err := mainProj.store.EnsureSession("sess-wt", "ws-wt"); err != nil {
		t.Fatal(err)
	}
	// Worktree 写入的工作区记录不得覆盖主工作区记录；知识通过共享项目库互通。
	if err := mainProj.store.EnsureSession("sess-wt", "ws-missing"); err == nil {
		t.Fatal("会话不得绑定到不存在的工作区")
	}
	syncRepo(t, mainProj)
	writeCard(t, mainProj.store, "card:wt", "wt.md", "共享知识", "worktree 共享知识内容")
	if hits := hitKeys(t, mainProj.store, []string{"worktree"}); !contains(hits, "card:wt") {
		t.Fatalf("Worktree 共享项目库中的知识应可检索: %v", hits)
	}
	// 两个工作区都必须能被同一项目库识别，且路径各自独立。
	for _, ws := range []struct{ id, path string }{{"ws-main", mainProj.repo}, {"ws-wt", wt}} {
		if err := mainProj.store.EnsureWorkspace(ws.id, ws.path); err != nil {
			t.Fatal(err)
		}
		if err := mainProj.store.EnsureSession("sess-"+ws.id, ws.id); err != nil {
			t.Fatalf("工作区 %s 应可记录会话: %v", ws.id, err)
		}
	}
}

func TestProjectRenameOrMoveKeepsIdentity(t *testing.T) {
	parent := t.TempDir()
	oldDir := filepath.Join(parent, "old-name")
	if err := os.MkdirAll(filepath.Join(oldDir, ".git"), 0o700); err != nil {
		t.Fatal(err)
	}
	writeFile(t, oldDir, "main.go", "package main\nfunc Main() {}\n")
	dataDir := t.TempDir()
	old := registerProject(t, dataDir, oldDir)
	syncRepo(t, old)
	writeCard(t, old.store, "card:keep", "keep.md", "迁移保留", "rename 迁移知识")
	newDir := filepath.Join(parent, "new-name")
	if err := os.Rename(oldDir, newDir); err != nil {
		t.Fatal(err)
	}
	reg, err := storage.OpenRegistry(dataDir)
	if err != nil {
		t.Fatal(err)
	}
	defer reg.Close()
	// 项目身份不能仅依赖路径或目录名：移动后再次注册应返回同一 project_id。
	newProj, err := reg.RegisterProject(newDir)
	if err != nil {
		t.Fatalf("移动后的仓库应能注册: %v", err)
	}
	if newProj.ProjectID != old.id {
		t.Fatalf("项目移动后身份不应改变: old=%s new=%s", old.id, newProj.ProjectID)
	}
	if _, err := reg.ResolveProject(old.id); err != nil {
		t.Fatalf("旧 project_id 应继续可解析: %v", err)
	}
	list, err := reg.ListProjects()
	if err != nil {
		t.Fatal(err)
	}
	if len(list) != 1 {
		t.Fatalf("移动后不应多出一个项目: %+v", list)
	}
	if list[0].RepoRoot != newDir {
		t.Fatalf("项目根应更新为新位置: %s", list[0].RepoRoot)
	}
	if hits := hitKeys(t, old.store, []string{"rename"}); !contains(hits, "card:keep") {
		t.Fatalf("移动后旧知识应仍可检索: %v", hits)
	}
}

func TestRemoteURLChangeKeepsIdentityAndKnowledge(t *testing.T) {
	r := newGitRepo(t, map[string]string{"main.go": "package main\nfunc Main() {}\n"})
	r.git("remote", "add", "origin", "https://example.invalid/alpha.git")
	dataDir := t.TempDir()
	p := registerProject(t, dataDir, r.dir)
	syncRepo(t, p)
	writeCard(t, p.store, "card:remote", "remote.md", "远程地址", "remote 变更测试知识")
	r.git("remote", "set-url", "origin", "https://example.invalid/beta.git")
	r.git("remote", "add", "mirror", "https://example.invalid/gamma.git")
	reg, err := storage.OpenRegistry(dataDir)
	if err != nil {
		t.Fatal(err)
	}
	defer reg.Close()
	again, err := reg.RegisterProject(r.dir)
	if err != nil {
		t.Fatal(err)
	}
	if again.ProjectID != p.id {
		t.Fatalf("远程地址变化不应改变项目身份: %s -> %s", p.id, again.ProjectID)
	}
	if hits := hitKeys(t, p.store, []string{"remote"}); !contains(hits, "card:remote") {
		t.Fatalf("远程地址变化后知识不应丢失: %v", hits)
	}
}

func TestDeleteThenReinitializeIsClean(t *testing.T) {
	dataDir := t.TempDir()
	repo := fakeRepo(t, map[string]string{"main.go": "package main\nfunc Main() {}\n"})
	old := registerProject(t, dataDir, repo)
	syncRepo(t, old)
	writeCard(t, old.store, "card:old", "old.md", "旧知识", "deleted 旧项目内容")
	if err := old.store.Close(); err != nil {
		t.Fatal(err)
	}
	reg, err := storage.OpenRegistry(dataDir)
	if err != nil {
		t.Fatal(err)
	}
	defer reg.Close()
	if err := reg.DeleteProject(old.id); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(filepath.Join(dataDir, "projects", old.id)); !os.IsNotExist(err) {
		t.Fatalf("删除后旧项目数据目录应消失: %v", err)
	}
	if _, err := storage.OpenProjectStore(dataDir, old.id); err == nil {
		t.Fatal("删除后旧 project_id 不得再打开项目库")
	}
	fresh := registerProject(t, dataDir, repo)
	if fresh.id == old.id {
		t.Fatal("重新初始化应生成新的 project_id，避免继承旧身份")
	}
	if keys := docKeys(t, fresh.store); len(keys) != 0 {
		t.Fatalf("重新初始化后不得残留旧项目知识: %v", keys)
	}
	syncRepo(t, fresh)
	if hits := hitKeys(t, fresh.store, []string{"deleted"}); len(hits) != 0 {
		t.Fatalf("重新初始化后旧知识不应可检索: %v", hits)
	}
}
