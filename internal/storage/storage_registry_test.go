// storage_registry_test 覆盖项目注册表与项目库隔离。
package storage

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"repo-wiki/internal/model"
)

func newGitRepo(t *testing.T) string {
	t.Helper()
	dir := t.TempDir()
	if err := os.MkdirAll(filepath.Join(dir, ".git"), 0o700); err != nil {
		t.Fatal(err)
	}
	return dir
}

func openTestRegistry(t *testing.T) *Registry {
	t.Helper()
	reg, err := OpenRegistry(t.TempDir())
	if err != nil {
		t.Fatalf("打开注册表失败: %v", err)
	}
	t.Cleanup(func() { reg.Close() })
	return reg
}

func TestRegistryPathEscaping(t *testing.T) {
	dir := filepath.Join(t.TempDir(), "目录 #100% & data")
	reg, err := OpenRegistry(dir)
	if err != nil {
		t.Fatal(err)
	}
	defer reg.Close()
	if _, err := reg.RegisterProject(newGitRepo(t)); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(filepath.Join(dir, "registry.db")); err != nil {
		t.Fatalf("数据库必须保存在指定目录: %v", err)
	}
}

func TestRegisterProjectIdempotent(t *testing.T) {
	reg := openTestRegistry(t)
	repo := newGitRepo(t)
	p1, err := reg.RegisterProject(repo)
	if err != nil {
		t.Fatalf("注册失败: %v", err)
	}
	p2, err := reg.RegisterProject(repo)
	if err != nil {
		t.Fatalf("重复注册失败: %v", err)
	}
	if p1.ProjectID != p2.ProjectID || p1.ProjectID == "" {
		t.Fatalf("重复注册应返回同一身份: %+v %+v", p1, p2)
	}
	if !strings.HasSuffix(p1.RepoRoot, filepath.Base(p1.RepoRoot)) {
		_ = p1
	}
	list, err := reg.ListProjects()
	if err != nil || len(list) != 1 {
		t.Fatalf("列表不对: %v %d", err, len(list))
	}
	got, err := reg.ResolveProject(p1.ProjectID)
	if err != nil || got.Name != p1.Name {
		t.Fatalf("解析项目不对: %v %+v", err, got)
	}
}

func TestRegisterRejectsNonGitDir(t *testing.T) {
	reg := openTestRegistry(t)
	if _, err := reg.RegisterProject(t.TempDir()); err == nil {
		t.Fatal("非 Git 目录必须拒绝")
	}
}

func TestResolveUnknownProject(t *testing.T) {
	reg := openTestRegistry(t)
	if _, err := reg.ResolveProject("00000000-0000-0000-0000-000000000000"); err == nil {
		t.Fatal("未注册项目必须报错")
	}
	if _, err := reg.ResolveProject("../etc"); err == nil {
		t.Fatal("非法项目标识必须报错")
	}
}

func TestProjectsAreIsolated(t *testing.T) {
	dataDir := t.TempDir()
	reg, err := OpenRegistry(dataDir)
	if err != nil {
		t.Fatal(err)
	}
	defer reg.Close()
	pa, _ := reg.RegisterProject(newGitRepo(t))
	pb, _ := reg.RegisterProject(newGitRepo(t))
	sa, err := OpenProjectStore(dataDir, pa.ProjectID)
	if err != nil {
		t.Fatal(err)
	}
	defer sa.Close()
	sb, err := OpenProjectStore(dataDir, pb.ProjectID)
	if err != nil {
		t.Fatal(err)
	}
	defer sb.Close()
	if err := sa.UpsertDocs([]model.Doc{{Key: "k1", Kind: "card", Path: "a.md", Title: "登录流程", Body: "用户 登录 校验 密码", Tokens: []string{"登录", "密码"}}}); err != nil {
		t.Fatal(err)
	}
	hitsA, err := sa.SearchDocs([]string{"登录"}, 5)
	if err != nil || len(hitsA) != 1 {
		t.Fatalf("项目 A 应命中 1 条: %v %d", err, len(hitsA))
	}
	hitsB, err := sb.SearchDocs([]string{"登录"}, 5)
	if err != nil {
		t.Fatal(err)
	}
	if len(hitsB) != 0 {
		t.Fatalf("项目 B 不得看到项目 A 的知识: %d", len(hitsB))
	}
}

func TestOpenUnregisteredProjectStoreFails(t *testing.T) {
	dataDir := t.TempDir()
	if _, err := OpenProjectStore(dataDir, "00000000-0000-0000-0000-000000000000"); err == nil {
		t.Fatal("未注册项目不得打开项目库")
	}
}
