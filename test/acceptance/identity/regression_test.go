// regression_test 验证仓库根识别、路径逃逸与远程重复场景的回归安全边界。
package identityaccept

import (
	"errors"
	"os"
	"path/filepath"
	"testing"

	"repo-wiki/internal/security"
	"repo-wiki/internal/storage"
)

func dirWithGitFile(t *testing.T, content string) string {
	t.Helper()
	dir := t.TempDir()
	if err := os.WriteFile(filepath.Join(dir, ".git"), []byte(content), 0o600); err != nil {
		t.Fatal(err)
	}
	return dir
}

func TestNonRepoAndSpoofedGitFileRejected(t *testing.T) {
	repo := fakeRepo(t, map[string]string{"main.go": "package main\nfunc Main() {}\n"})
	sub := filepath.Join(repo, "sub")
	if err := os.MkdirAll(sub, 0o700); err != nil {
		t.Fatal(err)
	}
	plainDir := t.TempDir()
	missing := filepath.Join(t.TempDir(), "no-such-gitdir")
	plainTarget := t.TempDir()
	if err := os.WriteFile(filepath.Join(plainTarget, "foo"), []byte("x"), 0o600); err != nil {
		t.Fatal(err)
	}
	headOnly := t.TempDir()
	if err := os.WriteFile(filepath.Join(headOnly, "HEAD"), []byte("ref: refs/heads/main\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	cases := []struct {
		name string
		dir  string
	}{
		{"普通子目录", sub},
		{"无 .git 目录", plainDir},
		{"空 .git 文件", dirWithGitFile(t, "")},
		{"乱码 .git 文件", dirWithGitFile(t, "not-a-gitdir\n")},
		{"gitdir 指向不存在路径", dirWithGitFile(t, "gitdir: "+missing+"\n")},
		{"gitdir 指向普通目录", dirWithGitFile(t, "gitdir: "+plainTarget+"\n")},
		{"gitdir 指向无仓库元数据目录", dirWithGitFile(t, "gitdir: "+headOnly+"\n")},
	}
	reg, err := storage.OpenRegistry(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	defer reg.Close()
	for _, tc := range cases {
		if _, err := reg.RegisterProject(tc.dir); err == nil {
			t.Fatalf("%s 不得被注册为项目: %s", tc.name, tc.dir)
		}
	}
	if _, err := reg.RegisterProject(repo); err != nil {
		t.Fatalf("真实 .git 目录应可注册: %v", err)
	}
}

func TestSymlinkAliasAndEscapeBoundaries(t *testing.T) {
	dataDir := t.TempDir()
	reg, err := storage.OpenRegistry(dataDir)
	if err != nil {
		t.Fatal(err)
	}
	defer reg.Close()
	repo := fakeRepo(t, map[string]string{"main.go": "package main\nfunc Main() {}\n"})
	other := fakeRepo(t, map[string]string{"other.go": "package main\nfunc Other() {}\n"})
	p, err := reg.RegisterProject(repo)
	if err != nil {
		t.Fatal(err)
	}
	base := t.TempDir()
	alias := filepath.Join(base, "alias")
	if err := os.Symlink(repo, alias); err != nil {
		t.Skipf("当前环境不支持符号链接: %v", err)
	}
	got, err := reg.RegisterProject(alias)
	if err != nil || got.ProjectID != p.ProjectID {
		t.Fatalf("指向同一仓库的符号链接应归并到原身份: err=%v got=%+v want=%s", err, got, p.ProjectID)
	}
	if err := os.MkdirAll(filepath.Join(repo, "sub"), 0o700); err != nil {
		t.Fatal(err)
	}
	subAlias := filepath.Join(base, "sub-alias")
	if err := os.Symlink(filepath.Join(repo, "sub"), subAlias); err != nil {
		t.Fatal(err)
	}
	if _, err := reg.RegisterProject(subAlias); err == nil {
		t.Fatal("指向仓库子目录的符号链接不得注册为项目")
	}
	otherAlias := filepath.Join(base, "other-alias")
	if err := os.Symlink(other, otherAlias); err != nil {
		t.Fatal(err)
	}
	po, err := reg.RegisterProject(other)
	if err != nil {
		t.Fatal(err)
	}
	aliasOther, err := reg.RegisterProject(otherAlias)
	if err != nil || aliasOther.ProjectID != po.ProjectID {
		t.Fatalf("指向另一仓库的符号链接应归并到其自身身份: err=%v got=%+v want=%s", err, aliasOther, po.ProjectID)
	}
	if aliasOther.ProjectID == p.ProjectID {
		t.Fatal("不同仓库不得共享身份")
	}
	outside := t.TempDir()
	if err := os.WriteFile(filepath.Join(outside, "secret.md"), []byte("secret"), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(outside, filepath.Join(repo, "escape-dir")); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(filepath.Join(outside, "secret.md"), filepath.Join(repo, "escape.md")); err != nil {
		t.Fatal(err)
	}
	for _, rel := range []string{"../outside.md", "escape.md", "escape-dir/secret.md", "/etc/passwd"} {
		if _, err := security.ResolveInside(repo, rel); err == nil {
			t.Fatalf("越界读取路径必须拒绝: %s", rel)
		}
	}
	for _, rel := range []string{"../escape.md", "escape-dir/new.md", "/tmp/escape.md"} {
		if _, err := security.ResolveForWrite(repo, rel); err == nil {
			t.Fatalf("越界写入路径必须拒绝: %s", rel)
		}
	}
	if err := security.EnsureInside(repo, filepath.Join(outside, "new.md")); !errors.Is(err, security.ErrOutOfRoot) {
		t.Fatalf("根外目标路径必须拒绝: %v", err)
	}
	if _, err := security.ResolveInside(repo, "main.go"); err != nil {
		t.Fatalf("根内合法路径不应受影响: %v", err)
	}
}

func TestSeparateReposWithSameRemoteGetDistinctIdentity(t *testing.T) {
	repoA := newGitRepo(t, map[string]string{"main.go": "package main\nfunc A() {}\n"})
	repoB := newGitRepo(t, map[string]string{"main.go": "package main\nfunc B() {}\n"})
	repoC := newGitRepo(t, map[string]string{"main.go": "package main\nfunc C() {}\n"})
	sameRemote := "https://example.invalid/shared-origin.git"
	for _, r := range []*gitRepo{repoA, repoB, repoC} {
		r.git("remote", "add", "origin", sameRemote)
	}
	dataDir := t.TempDir()
	reg, err := storage.OpenRegistry(dataDir)
	if err != nil {
		t.Fatal(err)
	}
	defer reg.Close()
	ids := make([]string, 0, 3)
	for _, dir := range []string{repoA.dir, repoB.dir, repoC.dir} {
		p, err := reg.RegisterProject(dir)
		if err != nil {
			t.Fatalf("注册失败 %s: %v", dir, err)
		}
		ids = append(ids, p.ProjectID)
	}
	seen := make(map[string]bool)
	for _, id := range ids {
		if id == "" || seen[id] {
			t.Fatalf("远程地址相同但目录独立的仓库应得到各自唯一 project_id: %v", ids)
		}
		seen[id] = true
	}
	list, err := reg.ListProjects()
	if err != nil {
		t.Fatal(err)
	}
	if len(list) != 3 {
		t.Fatalf("三个独立仓库应各有项目记录: %+v", list)
	}
}

func TestDeleteProjectAfterRepoDirectoryRemoved(t *testing.T) {
	repo := fakeRepo(t, map[string]string{"main.go": "package main\nfunc Main() {}\n"})
	dataDir := t.TempDir()
	p := registerProject(t, dataDir, repo)
	syncRepo(t, p)
	writeCard(t, p.store, "card:gone", "gone.md", "待删", "gone-token")
	if err := p.store.Close(); err != nil {
		t.Fatal(err)
	}
	if err := os.RemoveAll(repo); err != nil {
		t.Fatal(err)
	}
	reg, err := storage.OpenRegistry(dataDir)
	if err != nil {
		t.Fatal(err)
	}
	defer reg.Close()
	if err := reg.DeleteProject(p.id); err != nil {
		t.Fatalf("仓库目录已不存在时删除项目仍应清理注册记录与数据: %v", err)
	}
	if _, err := reg.ResolveProject(p.id); err == nil {
		t.Fatal("删除后旧 project_id 不应可解析")
	}
	if _, err := os.Stat(filepath.Join(dataDir, "projects", p.id)); !os.IsNotExist(err) {
		t.Fatalf("删除后项目数据目录应消失: %v", err)
	}
}
