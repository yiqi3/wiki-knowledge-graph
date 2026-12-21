// layout_test 验证项目数据落在仓库 wiki、旧数据迁移与删除清理边界。
package storage

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"repo-wiki/internal/model"
)

func writeLayoutFile(t *testing.T, path, body string) {
	t.Helper()
	if err := os.MkdirAll(filepath.Dir(path), 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte(body), 0o600); err != nil {
		t.Fatal(err)
	}
}

func TestProjectDataStoredInRepoWiki(t *testing.T) {
	dataDir := t.TempDir()
	reg, err := OpenRegistry(dataDir)
	if err != nil {
		t.Fatal(err)
	}
	defer reg.Close()
	repo := newGitRepo(t)
	p, err := reg.RegisterProject(repo)
	if err != nil {
		t.Fatal(err)
	}
	s, err := OpenProjectStore(dataDir, p.ProjectID)
	if err != nil {
		t.Fatal(err)
	}
	s.Close()
	if _, err := os.Stat(filepath.Join(repo, "wiki", "project.db")); err != nil {
		t.Fatalf("项目库应在仓库 wiki 下: %v", err)
	}
	if _, err := os.Stat(filepath.Join(dataDir, "projects", p.ProjectID)); !os.IsNotExist(err) {
		t.Fatalf("不应在服务端数据目录建项目数据: %v", err)
	}
}

func TestOpenProjectStoreMigratesLegacyData(t *testing.T) {
	dataDir := t.TempDir()
	reg, err := OpenRegistry(dataDir)
	if err != nil {
		t.Fatal(err)
	}
	defer reg.Close()
	repo := newGitRepo(t)
	p, err := reg.RegisterProject(repo)
	if err != nil {
		t.Fatal(err)
	}
	legacy := filepath.Join(dataDir, "projects", p.ProjectID)
	if err := os.MkdirAll(legacy, 0o700); err != nil {
		t.Fatal(err)
	}
	legacyStore, err := openDatabase(filepath.Join(legacy, "project.db"), p.ProjectID)
	if err != nil {
		t.Fatal(err)
	}
	if err := legacyStore.UpsertDocs([]model.Doc{{Key: "card:old", Kind: "card", Path: "card/old.md", Title: "旧卡片", Body: "迁移保留内容", Tokens: []string{"迁移保留"}}}); err != nil {
		t.Fatal(err)
	}
	if err := legacyStore.Close(); err != nil {
		t.Fatal(err)
	}
	writeLayoutFile(t, filepath.Join(legacy, "knowledge", "card", "old.md"), "旧卡片")
	writeLayoutFile(t, filepath.Join(legacy, "memory", "PROJECT.md"), "旧记忆")
	writeLayoutFile(t, filepath.Join(repo, "wiki", "knowledge", "card", "old.md"), "已有卡片")
	writeLayoutFile(t, filepath.Join(repo, "wiki", "README.md"), "整库导出")
	s, err := OpenProjectStore(dataDir, p.ProjectID)
	if err != nil {
		t.Fatal(err)
	}
	defer s.Close()
	if _, err := os.Stat(filepath.Join(legacy)); !os.IsNotExist(err) {
		t.Fatalf("迁移后旧目录应被清理: %v", err)
	}
	if _, err := os.Stat(filepath.Join(repo, "wiki", "project.db")); err != nil {
		t.Fatalf("迁移后项目库应在仓库 wiki: %v", err)
	}
	hits, err := s.SearchDocs([]string{"迁移保留"}, 5)
	if err != nil || len(hits) != 1 || hits[0].Key != "card:old" {
		t.Fatalf("旧库数据应保留: %v %+v", err, hits)
	}
	got, err := os.ReadFile(filepath.Join(repo, "wiki", "knowledge", "card", "old.md"))
	if err != nil || string(got) != "已有卡片" {
		t.Fatalf("迁移不得覆盖已有文件: %q %v", got, err)
	}
	got, err = os.ReadFile(filepath.Join(repo, "wiki", "memory", "PROJECT.md"))
	if err != nil || string(got) != "旧记忆" {
		t.Fatalf("旧记忆应迁移到仓库 wiki: %q %v", got, err)
	}
}

func TestDeleteProjectKeepsExportUnderWiki(t *testing.T) {
	dataDir := t.TempDir()
	reg, err := OpenRegistry(dataDir)
	if err != nil {
		t.Fatal(err)
	}
	defer reg.Close()
	repo := newGitRepo(t)
	p, err := reg.RegisterProject(repo)
	if err != nil {
		t.Fatal(err)
	}
	writeLayoutFile(t, filepath.Join(repo, "wiki", "README.md"), "整库导出")
	writeLayoutFile(t, filepath.Join(repo, "wiki", "graph.json"), "{}")
	writeLayoutFile(t, filepath.Join(repo, "wiki", "knowledge", "zh", "模块.md"), "导出知识")
	writeLayoutFile(t, filepath.Join(repo, "wiki", "knowledge", "card", "c.md"), "项目卡片")
	writeLayoutFile(t, filepath.Join(repo, "wiki", "memory", "PROJECT.md"), "记忆")
	s, err := OpenProjectStore(dataDir, p.ProjectID)
	if err != nil {
		t.Fatal(err)
	}
	s.Close()
	if err := reg.DeleteProject(p.ProjectID); err != nil {
		t.Fatal(err)
	}
	for _, rel := range []string{"project.db", filepath.Join("knowledge", "card")} {
		if _, err := os.Stat(filepath.Join(repo, "wiki", rel)); !os.IsNotExist(err) {
			t.Fatalf("删除项目应清理运行数据 %s: %v", rel, err)
		}
	}
	for _, rel := range []string{"README.md", "graph.json", filepath.Join("knowledge", "zh", "模块.md")} {
		if _, err := os.Stat(filepath.Join(repo, "wiki", rel)); err != nil {
			t.Fatalf("删除项目不得清理整库导出 %s: %v", rel, err)
		}
	}
}

func TestWorktreeSnapshotStoredInMainWiki(t *testing.T) {
	dataDir := t.TempDir()
	reg, err := OpenRegistry(dataDir)
	if err != nil {
		t.Fatal(err)
	}
	defer reg.Close()
	main := makeMainRepo(t)
	wt := addFakeWorktree(t, main, "wt-snap")
	p, err := reg.RegisterWorkspace(wt)
	if err != nil {
		t.Fatal(err)
	}
	if p.WorkspaceID == "" || p.WorkspaceID == p.ProjectID {
		t.Fatalf("Worktree 应有独立工作区标识: %+v", p)
	}
	_, snapshot, err := OpenWorkspace(dataDir, p.ProjectID, p.WorkspaceID)
	if err != nil {
		t.Fatal(err)
	}
	defer snapshot.Close()
	name := "snapshot-" + p.WorkspaceID + ".db"
	if _, err := os.Stat(filepath.Join(main, "wiki", name)); err != nil {
		t.Fatalf("快照应在主仓库 wiki 下: %v", err)
	}
	if _, err := os.Stat(filepath.Join(wt, "wiki", name)); !os.IsNotExist(err) {
		t.Fatalf("快照不应写进 Worktree 独立目录: %v", err)
	}
	if entries, err := os.ReadDir(filepath.Join(dataDir, "projects")); err == nil && len(entries) > 0 {
		t.Fatalf("服务端数据目录不应保存项目数据: %v", entries)
	}
}

func TestProjectDirectoriesStayInsideRepo(t *testing.T) {
	repo := newGitRepo(t)
	p := Project{ProjectID: "x", RepoRoot: repo}
	if !strings.HasPrefix(p.DataDir(), repo) || !strings.HasSuffix(p.KnowledgeDir(), filepath.Join("wiki", "knowledge")) || !strings.HasSuffix(p.MemoryDir(), filepath.Join("wiki", "memory")) {
		t.Fatalf("项目路径异常: %s %s %s", p.DataDir(), p.KnowledgeDir(), p.MemoryDir())
	}
}
