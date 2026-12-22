// identity_test 覆盖 Worktree 共享身份、移动保留身份、旧数据补标识与删除清理。
package storage

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/google/uuid"
)

func writeIdentityFile(t *testing.T, path, body string) {
	t.Helper()
	if err := os.MkdirAll(filepath.Dir(path), 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte(body), 0o600); err != nil {
		t.Fatal(err)
	}
}

// makeMainRepo 构造含最小 Git 元数据的主仓库，使 Worktree 公共目录校验可成立。
func makeMainRepo(t *testing.T) string {
	t.Helper()
	dir := t.TempDir()
	writeIdentityFile(t, filepath.Join(dir, ".git", "HEAD"), "ref: refs/heads/main\n")
	writeIdentityFile(t, filepath.Join(dir, ".git", "config"), "[core]\n")
	if err := os.MkdirAll(filepath.Join(dir, ".git", "objects"), 0o700); err != nil {
		t.Fatal(err)
	}
	return dir
}

// addFakeWorktree 在主仓库元数据下登记一个 Worktree，返回工作区路径。
func addFakeWorktree(t *testing.T, main, name string) string {
	t.Helper()
	wt := filepath.Join(t.TempDir(), name)
	if err := os.MkdirAll(wt, 0o700); err != nil {
		t.Fatal(err)
	}
	gitFile := filepath.Join(wt, ".git")
	wtDir := filepath.Join(main, ".git", "worktrees", name)
	writeIdentityFile(t, filepath.Join(wtDir, "HEAD"), "ref: refs/heads/feat\n")
	writeIdentityFile(t, filepath.Join(wtDir, "commondir"), "../..\n")
	writeIdentityFile(t, filepath.Join(wtDir, "gitdir"), gitFile+"\n")
	writeIdentityFile(t, gitFile, "gitdir: "+wtDir+"\n")
	return wt
}

func markerPath(repo string) string {
	return filepath.Join(repo, ".git", projectMarkerName)
}

func TestWorktreeSharesIdentityAndKeepsMainRoot(t *testing.T) {
	reg := openTestRegistry(t)
	main := makeMainRepo(t)
	wt := addFakeWorktree(t, main, "wt-a")
	mainProj, err := reg.RegisterProject(main)
	if err != nil {
		t.Fatal(err)
	}
	wtProj, err := reg.RegisterProject(wt)
	if err != nil {
		t.Fatalf("Worktree 应能注册: %v", err)
	}
	if wtProj.ProjectID != mainProj.ProjectID {
		t.Fatalf("Worktree 应共享身份: main=%s wt=%s", mainProj.ProjectID, wtProj.ProjectID)
	}
	if wtProj.RepoRoot != mainProj.RepoRoot {
		t.Fatalf("Worktree 注册不应覆盖主工作区路径: %s", wtProj.RepoRoot)
	}
	sub := filepath.Join(wt, "sub")
	if err := os.MkdirAll(sub, 0o700); err != nil {
		t.Fatal(err)
	}
	if _, err := reg.RegisterProject(sub); err == nil {
		t.Fatal("Worktree 子目录不得注册")
	}
}

func TestWorktreeRegisteredFirstUsesMainRoot(t *testing.T) {
	reg := openTestRegistry(t)
	main := makeMainRepo(t)
	wt := addFakeWorktree(t, main, "wt-b")
	first, err := reg.RegisterProject(wt)
	if err != nil {
		t.Fatal(err)
	}
	second, err := reg.RegisterProject(main)
	if err != nil {
		t.Fatal(err)
	}
	if first.ProjectID != second.ProjectID {
		t.Fatalf("先后注册 Worktree 与主仓库应共享身份: %s vs %s", first.ProjectID, second.ProjectID)
	}
	if second.RepoRoot != main {
		t.Fatalf("主工作区注册后项目根应指向主工作区: got=%s want=%s", second.RepoRoot, main)
	}
	list, err := reg.ListProjects()
	if err != nil || len(list) != 1 {
		t.Fatalf("同一仓库只应有一个项目: %v %+v", err, list)
	}
}

func TestMoveAndRemoteChangeKeepIdentity(t *testing.T) {
	reg := openTestRegistry(t)
	parent := t.TempDir()
	oldDir := filepath.Join(parent, "old-name")
	if err := os.MkdirAll(filepath.Join(oldDir, ".git"), 0o700); err != nil {
		t.Fatal(err)
	}
	old, err := reg.RegisterProject(oldDir)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(markerPath(oldDir)); err != nil {
		t.Fatalf("注册后应在 Git 元数据目录写入稳定标识: %v", err)
	}
	// 模拟远程地址变化：写入与路径无关的配置，身份不应受影响。
	writeIdentityFile(t, filepath.Join(oldDir, ".git", "config"), "[remote \"origin\"]\n\turl = https://example.invalid/other.git\n")
	newDir := filepath.Join(parent, "new-name")
	if err := os.Rename(oldDir, newDir); err != nil {
		t.Fatal(err)
	}
	if _, err := reg.RegisterProject(oldDir); err == nil {
		t.Fatal("移动后的旧路径不得再注册")
	}
	newProj, err := reg.RegisterProject(newDir)
	if err != nil {
		t.Fatal(err)
	}
	if newProj.ProjectID != old.ProjectID {
		t.Fatalf("移动后身份不应变化: old=%s new=%s", old.ProjectID, newProj.ProjectID)
	}
	if newProj.RepoRoot != newDir {
		t.Fatalf("主工作区移动后应更新项目根: got=%s want=%s", newProj.RepoRoot, newDir)
	}
	list, err := reg.ListProjects()
	if err != nil || len(list) != 1 {
		t.Fatalf("移动后不应多出项目: %v %+v", err, list)
	}
}

func TestDeleteClearsMarkerAndReinitGetsNewID(t *testing.T) {
	dataDir := t.TempDir()
	reg, err := OpenRegistry(dataDir)
	if err != nil {
		t.Fatal(err)
	}
	defer reg.Close()
	repo := newGitRepo(t)
	old, err := reg.RegisterProject(repo)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(markerPath(repo)); err != nil {
		t.Fatalf("注册后标识应存在: %v", err)
	}
	if err := reg.DeleteProject(old.ProjectID); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(markerPath(repo)); !os.IsNotExist(err) {
		t.Fatalf("删除项目后应清理稳定标识: %v", err)
	}
	fresh, err := reg.RegisterProject(repo)
	if err != nil {
		t.Fatal(err)
	}
	if fresh.ProjectID == old.ProjectID {
		t.Fatal("删除后重新初始化必须生成新 project_id")
	}
	if err := reg.DeleteProject(fresh.ProjectID); err != nil {
		t.Fatal(err)
	}
	// 重复删除应幂等。
	if err := reg.DeleteProject(fresh.ProjectID); err != nil {
		t.Fatalf("重复删除应幂等: %v", err)
	}
}

func TestLegacyProjectBackfillsMarkerAndWorktreeMatches(t *testing.T) {
	dataDir := t.TempDir()
	reg, err := OpenRegistry(dataDir)
	if err != nil {
		t.Fatal(err)
	}
	defer reg.Close()
	main := makeMainRepo(t)
	legacyID := uuid.NewString()
	db, err := reg.writable()
	if err != nil {
		t.Fatal(err)
	}
	if _, err := db.Exec(`INSERT INTO projects(project_id, repo_root, name, created_at) VALUES(?,?,?,?)`,
		legacyID, main, filepath.Base(main), "2026-01-01T00:00:00Z"); err != nil {
		t.Fatal(err)
	}
	// 旧数据没有标识：由 Worktree 先注册也应按主工作区路径匹配并补写标识。
	wt := addFakeWorktree(t, main, "wt-legacy")
	got, err := reg.RegisterProject(wt)
	if err != nil {
		t.Fatal(err)
	}
	if got.ProjectID != legacyID {
		t.Fatalf("旧数据应按主工作区路径复用原标识: got=%s want=%s", got.ProjectID, legacyID)
	}
	if data, err := os.ReadFile(markerPath(main)); err != nil || string(data) != legacyID+"\n" {
		t.Fatalf("应按原标识补写稳定标识: %v %q", err, string(data))
	}
	moved := filepath.Join(t.TempDir(), "legacy-moved")
	if err := os.Rename(main, moved); err != nil {
		t.Fatal(err)
	}
	again, err := reg.RegisterProject(moved)
	if err != nil {
		t.Fatal(err)
	}
	if again.ProjectID != legacyID {
		t.Fatalf("补写标识后移动应保持身份: got=%s want=%s", again.ProjectID, legacyID)
	}
}

func TestMarkerSymlinkRejectedAndStaleMarkerReplaced(t *testing.T) {
	reg := openTestRegistry(t)
	repo := newGitRepo(t)
	outside := filepath.Join(t.TempDir(), "outside-id")
	if err := os.WriteFile(outside, []byte(uuid.NewString()+"\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(outside, markerPath(repo)); err != nil {
		t.Skipf("当前环境不支持符号链接: %v", err)
	}
	if _, err := reg.RegisterProject(repo); err == nil {
		t.Fatal("指向仓库外的符号链接标识必须拒绝")
	}
	if data, err := os.ReadFile(outside); err != nil || len(data) == 0 {
		t.Fatalf("拒绝时不得改写仓库外文件: %v", err)
	}
	if err := os.Remove(markerPath(repo)); err != nil {
		t.Fatal(err)
	}
	// 标识指向已删除项目时，重新注册应生成新身份并覆盖失效标识。
	stale := uuid.NewString()
	writeIdentityFile(t, markerPath(repo), stale+"\n")
	fresh, err := reg.RegisterProject(repo)
	if err != nil {
		t.Fatal(err)
	}
	if fresh.ProjectID == stale {
		t.Fatal("失效标识不得复活为项目身份")
	}
	if data, err := os.ReadFile(markerPath(repo)); err != nil || string(data) != fresh.ProjectID+"\n" {
		t.Fatalf("应覆盖失效标识: %v %q", err, string(data))
	}
}
