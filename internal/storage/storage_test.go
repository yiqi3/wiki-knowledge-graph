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

func TestDocsUpsertSearchDelete(t *testing.T) {
	dataDir := t.TempDir()
	reg, err := OpenRegistry(dataDir)
	if err != nil {
		t.Fatal(err)
	}
	defer reg.Close()
	p, err := reg.RegisterProject(newGitRepo(t))
	if err != nil {
		t.Fatal(err)
	}
	s, err := OpenProjectStore(dataDir, p.ProjectID)
	if err != nil {
		t.Fatal(err)
	}
	defer s.Close()
	docs := []model.Doc{
		{Key: "c1", Kind: "card", Path: "wiki/a.md", Title: "额度计算", Body: "tokenplan 额度 计算", Tokens: []string{"额度", "计算", "tokenplan"}},
		{Key: "c2", Kind: "page", Path: "wiki/b.md", Title: "部署说明", Body: "端口 启动 脚本", Tokens: []string{"端口", "启动"}},
	}
	if err := s.UpsertDocs(docs); err != nil {
		t.Fatal(err)
	}
	hits, err := s.SearchDocs([]string{"额度", "计算"}, 5)
	if err != nil || len(hits) != 1 || hits[0].Key != "c1" {
		t.Fatalf("应命中 c1: %v %+v", err, hits)
	}
	if hits[0].Score <= 0 {
		t.Fatalf("相关度应为正分: %f", hits[0].Score)
	}
	if err := s.UpsertDocs([]model.Doc{{Key: "c1", Kind: "card", Path: "wiki/a.md", Title: "额度计算", Body: "新内容 计费", Tokens: []string{"额度", "计费"}}}); err != nil {
		t.Fatal(err)
	}
	old, err := s.SearchDocs([]string{"tokenplan"}, 5)
	if err != nil || len(old) != 0 {
		t.Fatalf("更新后旧词不应再命中: %v %+v", err, old)
	}
	if err := s.DeleteDocs([]string{"c1"}); err != nil {
		t.Fatal(err)
	}
	after, err := s.SearchDocs([]string{"额度"}, 5)
	if err != nil || len(after) != 0 {
		t.Fatalf("删除后不应命中: %v %+v", err, after)
	}
}

func TestSearchDocsRejectsInjection(t *testing.T) {
	dataDir := t.TempDir()
	reg, err := OpenRegistry(dataDir)
	if err != nil {
		t.Fatal(err)
	}
	defer reg.Close()
	p, err := reg.RegisterProject(newGitRepo(t))
	if err != nil {
		t.Fatal(err)
	}
	s, err := OpenProjectStore(dataDir, p.ProjectID)
	if err != nil {
		t.Fatal(err)
	}
	defer s.Close()
	if err := s.UpsertDocs([]model.Doc{{Key: "k", Kind: "file", Path: "a.go", Title: "main", Body: "func main", Tokens: []string{"main"}}}); err != nil {
		t.Fatal(err)
	}
	inputs := [][]string{
		{`\" OR 1=1 --`},
		{`foo=bar`, `) NOT (`, `*`},
		{`"`, `'`, `-`, `+`, `:`},
		{},
	}
	for _, in := range inputs {
		if _, err := s.SearchDocs(in, 5); err != nil {
			t.Fatalf("恶意输入不应报 FTS 语法错误 %v: %v", in, err)
		}
	}
}

func TestFilesAndMoves(t *testing.T) {
	dataDir := t.TempDir()
	reg, err := OpenRegistry(dataDir)
	if err != nil {
		t.Fatal(err)
	}
	defer reg.Close()
	p, err := reg.RegisterProject(newGitRepo(t))
	if err != nil {
		t.Fatal(err)
	}
	s, err := OpenProjectStore(dataDir, p.ProjectID)
	if err != nil {
		t.Fatal(err)
	}
	defer s.Close()
	files := []model.FileEntry{{Path: "a.go", Hash: "h1", Size: 10, ModTime: 100, Language: "Go"}}
	if err := s.UpsertFiles(files); err != nil {
		t.Fatal(err)
	}
	f, ok, err := s.GetFile("a.go")
	if err != nil || !ok || f.Hash != "h1" {
		t.Fatalf("读取文件不对: %v %v %+v", err, ok, f)
	}
	if err := s.MoveFile("a.go", "b.go"); err != nil {
		t.Fatal(err)
	}
	if _, ok, _ := s.GetFile("a.go"); ok {
		t.Fatal("旧路径应已消失")
	}
	if f, ok, _ := s.GetFile("b.go"); !ok || f.Hash != "h1" {
		t.Fatalf("新路径应保留记录: %+v", f)
	}
	if err := s.DeleteFiles([]string{"b.go"}); err != nil {
		t.Fatal(err)
	}
	all, err := s.ListFiles()
	if err != nil || len(all) != 0 {
		t.Fatalf("删除后列表应为空: %v %d", err, len(all))
	}
}

func TestReopenAndMigrationIdempotent(t *testing.T) {
	dataDir := t.TempDir()
	reg, err := OpenRegistry(dataDir)
	if err != nil {
		t.Fatal(err)
	}
	defer reg.Close()
	p, err := reg.RegisterProject(newGitRepo(t))
	if err != nil {
		t.Fatal(err)
	}
	s1, err := OpenProjectStore(dataDir, p.ProjectID)
	if err != nil {
		t.Fatal(err)
	}
	if err := s1.UpsertDocs([]model.Doc{{Key: "x", Kind: "memory", Path: "m.md", Title: "记忆", Body: "内容", Tokens: []string{"记忆"}}}); err != nil {
		t.Fatal(err)
	}
	s1.Close()
	s2, err := OpenProjectStore(dataDir, p.ProjectID)
	if err != nil {
		t.Fatal(err)
	}
	defer s2.Close()
	hits, err := s2.SearchDocs([]string{"记忆"}, 5)
	if err != nil || len(hits) != 1 {
		t.Fatalf("重开后数据应保留: %v %+v", err, hits)
	}
	if err := s2.EnsureWorkspace("w1", "/tmp/repo"); err != nil {
		t.Fatal(err)
	}
	if err := s2.EnsureSession("s1", "w1"); err != nil {
		t.Fatal(err)
	}
	if err := s2.EnsureSession("s2", "missing"); err == nil {
		t.Fatal("不存在的工作区应报错")
	}
}

func TestDeleteProjectRemovesDataDir(t *testing.T) {
	dataDir := t.TempDir()
	reg, err := OpenRegistry(dataDir)
	if err != nil {
		t.Fatal(err)
	}
	defer reg.Close()
	p, err := reg.RegisterProject(newGitRepo(t))
	if err != nil {
		t.Fatal(err)
	}
	s, err := OpenProjectStore(dataDir, p.ProjectID)
	if err != nil {
		t.Fatal(err)
	}
	s.Close()
	if err := reg.DeleteProject(p.ProjectID); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(filepath.Join(dataDir, "projects", p.ProjectID)); !os.IsNotExist(err) {
		t.Fatalf("项目目录应被清理: %v", err)
	}
	if _, err := reg.ResolveProject(p.ProjectID); err == nil {
		t.Fatal("注册记录应被删除")
	}
	if err := reg.DeleteProject(p.ProjectID); err != nil {
		t.Fatalf("重复删除应幂等: %v", err)
	}
}

func TestSchemaUsesWALandFTS5(t *testing.T) {
	dataDir := t.TempDir()
	reg, err := OpenRegistry(dataDir)
	if err != nil {
		t.Fatal(err)
	}
	defer reg.Close()
	p, err := reg.RegisterProject(newGitRepo(t))
	if err != nil {
		t.Fatal(err)
	}
	s, err := OpenProjectStore(dataDir, p.ProjectID)
	if err != nil {
		t.Fatal(err)
	}
	defer s.Close()
	var mode string
	if err := s.db.QueryRow(`PRAGMA journal_mode`).Scan(&mode); err != nil || !strings.EqualFold(mode, "wal") {
		t.Fatalf("日志模式应为 WAL: %v %q", err, mode)
	}
	var opts string
	if err := s.db.QueryRow(`SELECT group_concat(compile_options, ',') FROM pragma_compile_options WHERE compile_options LIKE '%FTS5%'`).Scan(&opts); err != nil || opts == "" {
		t.Fatalf("SQLite 必须启用 FTS5: %v %q", err, opts)
	}
}
