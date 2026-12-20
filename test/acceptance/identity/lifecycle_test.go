// lifecycle_test 独立验证删除项目会清理稳定标识，重新初始化得到新身份且无旧知识。
package identityaccept

import (
	"os"
	"path/filepath"
	"testing"

	"repo-wiki/internal/storage"
)

func TestDeleteClearsMarkerAndReinitGetsNewIdentity(t *testing.T) {
	for _, tc := range []struct {
		name string
		make func(*testing.T) string
	}{
		{"real-git", func(t *testing.T) string {
			r := newGitRepo(t, map[string]string{"main.go": "package main\nfunc Main() {}\n"})
			return r.dir
		}},
		{"fake-git-dir", func(t *testing.T) string {
			return fakeRepo(t, map[string]string{"main.go": "package main\nfunc Main() {}\n"})
		}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			repo := tc.make(t)
			dataDir := t.TempDir()
			old := registerProject(t, dataDir, repo)
			syncRepo(t, old)
			writeCard(t, old.store, "card:old", "old.md", "旧知识", "oldtoken 删除后不应残留")
			if err := old.store.EnsureWorkspace("ws-old", repo); err != nil {
				t.Fatal(err)
			}
			if err := old.store.Close(); err != nil {
				t.Fatal(err)
			}
			reg, err := storage.OpenRegistry(dataDir)
			if err != nil {
				t.Fatal(err)
			}
			defer reg.Close()
			if err := reg.DeleteProject(old.id); err != nil {
				t.Fatalf("删除项目失败: %v", err)
			}
			if _, err := os.Stat(filepath.Join(dataDir, "projects", old.id)); !os.IsNotExist(err) {
				t.Fatalf("删除后旧项目数据目录应消失: %v", err)
			}
			if _, err := reg.ResolveProject(old.id); err == nil {
				t.Fatal("删除后旧 project_id 不应再可解析")
			}
			if _, err := storage.OpenProjectStore(dataDir, old.id); err == nil {
				t.Fatal("删除后旧 project_id 不得再打开项目库")
			}
			list, err := reg.ListProjects()
			if err != nil {
				t.Fatal(err)
			}
			if len(list) != 0 {
				t.Fatalf("删除后项目列表应为空: %+v", list)
			}
			fresh, err := reg.RegisterProject(repo)
			if err != nil {
				t.Fatalf("删除后重新初始化应成功: %v", err)
			}
			if fresh.ProjectID == old.id {
				t.Fatal("删除后重新初始化必须生成新 project_id，不能复活旧身份")
			}
			store, err := storage.OpenProjectStore(dataDir, fresh.ProjectID)
			if err != nil {
				t.Fatal(err)
			}
			defer store.Close()
			if keys := docKeys(t, store); len(keys) != 0 {
				t.Fatalf("重新初始化后不得残留旧项目知识: %v", keys)
			}
			syncRepo(t, projectEnv{id: fresh.ProjectID, repo: repo, store: store})
			if hits := hitKeys(t, store, []string{"oldtoken"}); len(hits) != 0 {
				t.Fatalf("重新初始化后旧知识不应可检索: %v", hits)
			}
			if hits := hitKeys(t, store, []string{"main"}); !contains(hits, "file:main.go") {
				t.Fatalf("重新初始化后应重新索引源码: %v", hits)
			}
		})
	}
}

func TestDeleteThenMoveDoesNotResurrectOldIdentity(t *testing.T) {
	r := newGitRepo(t, map[string]string{"main.go": "package main\nfunc Main() {}\n"})
	dataDir := t.TempDir()
	old := registerProject(t, dataDir, r.dir)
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
	moved := filepath.Join(t.TempDir(), "after-delete")
	moveDir(t, r.dir, moved)
	fresh, err := reg.RegisterProject(moved)
	if err != nil {
		t.Fatalf("删除后移动仓库再注册应成功: %v", err)
	}
	if fresh.ProjectID == old.id {
		t.Fatalf("删除后残留的稳定标识不得在移动后复活旧身份: %s", fresh.ProjectID)
	}
}

func TestDeleteOneProjectKeepsOtherIdentity(t *testing.T) {
	rA := newGitRepo(t, map[string]string{"a.go": "package main\nfunc A() {}\n"})
	rB := newGitRepo(t, map[string]string{"b.go": "package main\nfunc B() {}\n"})
	dataDir := t.TempDir()
	a := registerProject(t, dataDir, rA.dir)
	b := registerProject(t, dataDir, rB.dir)
	syncRepo(t, b)
	writeCard(t, b.store, "card:b", "b.md", "乙知识", "keepbtoken 乙项目知识")
	if err := a.store.Close(); err != nil {
		t.Fatal(err)
	}
	reg, err := storage.OpenRegistry(dataDir)
	if err != nil {
		t.Fatal(err)
	}
	defer reg.Close()
	if err := reg.DeleteProject(a.id); err != nil {
		t.Fatal(err)
	}
	againB, err := reg.RegisterProject(rB.dir)
	if err != nil {
		t.Fatal(err)
	}
	if againB.ProjectID != b.id {
		t.Fatalf("删除 A 不应改变 B 的项目身份: %s -> %s", b.id, againB.ProjectID)
	}
	if hits := hitKeys(t, b.store, []string{"keepbtoken"}); !contains(hits, "card:b") {
		t.Fatalf("删除 A 不应影响 B 的知识: %v", hits)
	}
	list, err := reg.ListProjects()
	if err != nil {
		t.Fatal(err)
	}
	if len(list) != 1 || list[0].ProjectID != b.id {
		t.Fatalf("删除 A 后列表应只剩 B: %+v", list)
	}
}
