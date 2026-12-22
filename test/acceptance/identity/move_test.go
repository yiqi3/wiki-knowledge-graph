// move_test 独立验证项目改名、移动、远程地址变化后的身份保持与旧知识可达。
package identityaccept

import (
	"os"
	"path/filepath"
	"testing"

	"repo-wiki/internal/storage"
)

func moveDir(t *testing.T, from, to string) {
	t.Helper()
	if err := os.MkdirAll(filepath.Dir(to), 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.Rename(from, to); err != nil {
		t.Fatalf("移动目录失败 %s -> %s: %v", from, to, err)
	}
}

func TestRenameAndMoveKeepsIdentityAndKnowledge(t *testing.T) {
	r := newGitRepo(t, map[string]string{"main.go": "package main\nfunc Main() {}\n"})
	dataDir := t.TempDir()
	old := registerProject(t, dataDir, r.dir)
	syncRepo(t, old)
	writeCard(t, old.store, "card:move", "move.md", "移动保留", "movekeeptoken 移动后仍应可检索")
	parent := filepath.Dir(r.dir)
	renamed := filepath.Join(parent, "renamed-repo")
	moveDir(t, r.dir, renamed)
	if _, err := os.Stat(r.dir); !os.IsNotExist(err) {
		t.Fatalf("旧路径应已不存在: %v", err)
	}
	if _, err := registerProjectRaw(dataDir, r.dir); err == nil {
		t.Fatal("已移动的旧路径不应还能注册成功")
	}
	reg, err := storage.OpenRegistry(dataDir)
	if err != nil {
		t.Fatal(err)
	}
	defer reg.Close()
	// 改名后再次注册必须复用原身份。
	p, err := reg.RegisterProject(renamed)
	if err != nil {
		t.Fatalf("改名后的仓库应可注册: %v", err)
	}
	if p.ProjectID != old.id {
		t.Fatalf("改名后 project_id 不应变化: old=%s new=%s", old.id, p.ProjectID)
	}
	resolved, err := reg.ResolveProject(old.id)
	if err != nil {
		t.Fatalf("旧 project_id 应继续可解析: %v", err)
	}
	wantRenamed, err := filepath.EvalSymlinks(renamed)
	if err != nil {
		t.Fatal(err)
	}
	if resolved.RepoRoot != wantRenamed {
		t.Fatalf("解析结果应指向新路径: got=%s want=%s", resolved.RepoRoot, wantRenamed)
	}
	assertSingleProject(t, reg)
	// 移动到另一个父目录后仍保持身份。
	moved := filepath.Join(t.TempDir(), "moved-again")
	moveDir(t, renamed, moved)
	p2, err := reg.RegisterProject(moved)
	if err != nil {
		t.Fatalf("跨目录移动后应可注册: %v", err)
	}
	if p2.ProjectID != old.id {
		t.Fatalf("跨目录移动后 project_id 不应变化: old=%s new=%s", old.id, p2.ProjectID)
	}
	assertSingleProject(t, reg)
	// 旧知识仍可检索，且在新路径重新同步后依然存在。
	fresh, err := storage.OpenProjectStore(dataDir, old.id)
	if err != nil {
		t.Fatalf("按旧标识打开项目库失败: %v", err)
	}
	defer fresh.Close()
	if hits := hitKeys(t, fresh, []string{"movekeeptoken"}); !contains(hits, "card:move") {
		t.Fatalf("移动后旧知识不可检索: %v", hits)
	}
	syncRepo(t, projectEnv{id: old.id, repo: moved, store: fresh})
	if hits := hitKeys(t, fresh, []string{"movekeeptoken"}); !contains(hits, "card:move") {
		t.Fatalf("新路径同步后旧知识丢失: %v", hits)
	}
	if hits := hitKeys(t, fresh, []string{"main"}); !contains(hits, "file:main.go") {
		t.Fatalf("新路径同步应重新索引源码: %v", hits)
	}
}

func TestFakeRepoRenameKeepsIdentity(t *testing.T) {
	parent := t.TempDir()
	oldDir := filepath.Join(parent, "old-name")
	if err := os.MkdirAll(filepath.Join(oldDir, ".git"), 0o700); err != nil {
		t.Fatal(err)
	}
	writeFile(t, oldDir, "main.go", "package main\nfunc Main() {}\n")
	dataDir := t.TempDir()
	old := registerProject(t, dataDir, oldDir)
	newDir := filepath.Join(parent, "new-name")
	moveDir(t, oldDir, newDir)
	reg, err := storage.OpenRegistry(dataDir)
	if err != nil {
		t.Fatal(err)
	}
	defer reg.Close()
	p, err := reg.RegisterProject(newDir)
	if err != nil {
		t.Fatalf("改名后的仓库应可注册: %v", err)
	}
	if p.ProjectID != old.id {
		t.Fatalf("改名后 project_id 不应变化: old=%s new=%s", old.id, p.ProjectID)
	}
	if _, err := reg.ResolveProject(old.id); err != nil {
		t.Fatalf("旧 project_id 应可解析: %v", err)
	}
	assertSingleProject(t, reg)
}

func TestRemoteURLChangeDoesNotChangeIdentity(t *testing.T) {
	r := newGitRepo(t, map[string]string{"main.go": "package main\nfunc Main() {}\n"})
	r.git("remote", "add", "origin", "https://example.invalid/alpha.git")
	dataDir := t.TempDir()
	p := registerProject(t, dataDir, r.dir)
	syncRepo(t, p)
	writeCard(t, p.store, "card:remote", "remote.md", "远程地址", "remotetoken 远程变化知识")
	r.git("remote", "set-url", "origin", "https://example.invalid/beta.git")
	r.git("remote", "add", "mirror", "https://example.invalid/gamma.git")
	r.git("remote", "add", "upstream", "git@example.invalid:team/delta.git")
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
	if hits := hitKeys(t, p.store, []string{"remotetoken"}); !contains(hits, "card:remote") {
		t.Fatalf("远程地址变化后知识不应丢失: %v", hits)
	}
	assertSingleProject(t, reg)
}

func TestLegacyRegisteredProjectWithoutMarkerKeepsIdentity(t *testing.T) {
	r := newGitRepo(t, map[string]string{"main.go": "package main\nfunc Main() {}\n"})
	dataDir := t.TempDir()
	realRoot, err := filepath.EvalSymlinks(r.dir)
	if err != nil {
		t.Fatal(err)
	}
	// 模拟旧版注册表：只有 repo_root 记录，仓库元数据里没有稳定标识。
	db, err := storage.OpenRegistry(dataDir)
	if err != nil {
		t.Fatal(err)
	}
	if err := db.Close(); err != nil {
		t.Fatal(err)
	}
	legacyID := "11111111-2222-4333-8444-555555555555"
	conn := rawDB(t, filepath.Join(dataDir, "registry.db"))
	if _, err := conn.Exec(`CREATE TABLE IF NOT EXISTS projects(
		project_id TEXT PRIMARY KEY,
		repo_root TEXT NOT NULL UNIQUE,
		name TEXT NOT NULL,
		created_at TEXT NOT NULL)`); err != nil {
		t.Fatal(err)
	}
	if _, err := conn.Exec(`INSERT INTO projects(project_id, repo_root, name, created_at) VALUES(?,?,?,?)`,
		legacyID, realRoot, filepath.Base(realRoot), "2026-01-01T00:00:00Z"); err != nil {
		t.Fatal(err)
	}
	reg, err := storage.OpenRegistry(dataDir)
	if err != nil {
		t.Fatal(err)
	}
	defer reg.Close()
	p, err := reg.RegisterProject(r.dir)
	if err != nil {
		t.Fatalf("旧项目按路径匹配应成功: %v", err)
	}
	if p.ProjectID != legacyID {
		t.Fatalf("无稳定标识的旧项目应按 repo_root 复用原标识: got=%s want=%s", p.ProjectID, legacyID)
	}
	// 首次注册后应补写稳定标识，移动目录仍可复用旧身份。
	moved := filepath.Join(t.TempDir(), "legacy-moved")
	moveDir(t, r.dir, moved)
	p2, err := reg.RegisterProject(moved)
	if err != nil {
		t.Fatalf("旧项目移动后应可注册: %v", err)
	}
	if p2.ProjectID != legacyID {
		t.Fatalf("旧项目补写标识后移动应保持身份: got=%s want=%s", p2.ProjectID, legacyID)
	}
	assertSingleProject(t, reg)
}

func registerProjectRaw(dataDir, repo string) (storage.Project, error) {
	reg, err := storage.OpenRegistry(dataDir)
	if err != nil {
		return storage.Project{}, err
	}
	defer reg.Close()
	return reg.RegisterProject(repo)
}

func assertSingleProject(t *testing.T, reg *storage.Registry) {
	t.Helper()
	list, err := reg.ListProjects()
	if err != nil {
		t.Fatal(err)
	}
	if len(list) != 1 {
		t.Fatalf("同一项目改名/移动后列表不应增项: %+v", list)
	}
}
