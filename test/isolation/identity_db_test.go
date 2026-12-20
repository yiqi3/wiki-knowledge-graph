// identity_db_test 验证唯一 project_id、每项目独立数据库与未知项目拒绝。
package isolation

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/google/uuid"

	"repo-wiki/internal/storage"
)

func TestProjectIDsUniqueAndDatabasesIndependent(t *testing.T) {
	f := newFixture(t)
	repoA := newRepoDir(t, "alpha")
	repoB := newRepoDir(t, "beta")
	writeFile(t, repoA, "main.go", "package main\nfunc A() {}\n")
	writeFile(t, repoB, "main.go", "package main\nfunc B() {}\n")
	a := f.register(repoA)
	b := f.register(repoB)
	if a.ProjectID == b.ProjectID {
		t.Fatalf("两个仓库必须得到不同 project_id: %s", a.ProjectID)
	}
	for _, p := range []storage.Project{a, b} {
		if _, err := uuid.Parse(p.ProjectID); err != nil {
			t.Fatalf("project_id 必须是合法 UUID: %q %v", p.ProjectID, err)
		}
	}
	if again := f.register(repoA); again.ProjectID != a.ProjectID {
		t.Fatalf("同一路径重复注册应返回原身份: %s vs %s", again.ProjectID, a.ProjectID)
	}
	list, err := f.reg.ListProjects()
	if err != nil {
		t.Fatal(err)
	}
	if len(list) != 2 {
		t.Fatalf("注册表应只有两个项目: %+v", list)
	}
	if _, err := statFile(filepath.Join(f.dataDir, "registry.db")); err != nil {
		t.Fatalf("注册表库应在数据目录根部: %v", err)
	}
	storeA := f.openStore(a.ProjectID)
	storeB := f.openStore(b.ProjectID)
	seenDB := map[string]bool{}
	for _, p := range []storage.Project{a, b} {
		dbPath := filepath.Join(f.dataDir, "projects", p.ProjectID, "project.db")
		if _, err := statFile(dbPath); err != nil {
			t.Fatalf("项目独立库不存在: %v", err)
		}
		if seenDB[dbPath] {
			t.Fatalf("不同项目不得共用数据库: %s", dbPath)
		}
		seenDB[dbPath] = true
	}
	writeCard(t, storeA, "card:a", "a.md", "甲项目", "alphaonly 甲项目内容")
	writeCard(t, storeB, "card:b", "b.md", "乙项目", "betaonly 乙项目内容")
	dbA := openProjectDB(t, f.dataDir, a.ProjectID)
	dbB := openProjectDB(t, f.dataDir, b.ProjectID)
	keysA := queryColumn(t, dbA, `SELECT key FROM docs ORDER BY key`)
	keysB := queryColumn(t, dbB, `SELECT key FROM docs ORDER BY key`)
	if !contains(keysA, "card:a") || contains(keysA, "card:b") {
		t.Fatalf("A 项目库文档列表串库: %v", keysA)
	}
	if !contains(keysB, "card:b") || contains(keysB, "card:a") {
		t.Fatalf("B 项目库文档列表串库: %v", keysB)
	}
	if got := queryColumn(t, dbA, `SELECT body FROM docs WHERE key = 'card:a'`); len(got) != 1 || got[0] == "" {
		t.Fatalf("A 项目库缺少自己的卡片正文: %v", got)
	}
	if hits := hitKeys(t, storeB, []string{"alphaonly"}); len(hits) != 0 {
		t.Fatalf("B 项目库不应检索到 A 项目内容: %v", hits)
	}
	if hits := hitKeys(t, storeA, []string{"betaonly"}); len(hits) != 0 {
		t.Fatalf("A 项目库不应检索到 B 项目内容: %v", hits)
	}
}

func TestUnknownOrInvalidProjectIDRejected(t *testing.T) {
	f := newFixture(t)
	reg := f.reg
	if _, err := reg.ResolveProject("not-a-uuid"); err == nil {
		t.Fatal("非法 project_id 必须被拒绝")
	}
	unknown := uuid.NewString()
	if _, err := reg.ResolveProject(unknown); err == nil {
		t.Fatal("未注册 project_id 必须被拒绝")
	}
	if _, err := storage.OpenProjectStore(f.dataDir, unknown); err == nil {
		t.Fatal("未注册项目不得打开项目库")
	}
}

func TestRegisterRejectsNonRepoAndSubdir(t *testing.T) {
	f := newFixture(t)
	plain := t.TempDir()
	if _, err := f.reg.RegisterProject(plain); err == nil {
		t.Fatal("没有 .git 的普通目录不得注册为项目")
	}
	repo := newRepoDir(t, "repo")
	writeFile(t, repo, "main.go", "package main\n")
	sub := filepath.Join(repo, "sub")
	if err := os.MkdirAll(sub, 0o700); err != nil {
		t.Fatal(err)
	}
	if _, err := f.reg.RegisterProject(sub); err == nil {
		t.Fatal("仓库子目录不得注册为独立项目")
	}
}
