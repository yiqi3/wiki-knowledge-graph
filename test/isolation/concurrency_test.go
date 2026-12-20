// concurrency_test 验证两个仓库同时索引刷新、知识写入与 Git 变更检测互不干扰。
package isolation

import (
	"sync"
	"testing"

	"repo-wiki/internal/gitdiff"
	"repo-wiki/internal/model"
	"repo-wiki/internal/storage"
)

func TestConcurrentIndexRefreshIsolated(t *testing.T) {
	f := newFixture(t)
	repoA := newRepoDir(t, "repo-a")
	repoB := newRepoDir(t, "repo-b")
	writeFile(t, repoA, "shared.go", "package main\nfunc SharedA() {}\n")
	writeFile(t, repoB, "shared.go", "package main\nfunc SharedB() {}\n")
	a := f.register(repoA)
	b := f.register(repoB)
	sa := f.openStore(a.ProjectID)
	sb := f.openStore(b.ProjectID)
	// 预热一次，再同时修改两项目并并发刷新。
	scanProject(t, sa, repoA)
	scanProject(t, sb, repoB)
	writeFile(t, repoA, "shared.go", "package main\nfunc AlphaV2() {}\n")
	writeFile(t, repoB, "shared.go", "package main\nfunc BetaV2() {}\n")
	runConcurrently(t, func() error {
		_, err := syncProject(sa, repoA)
		return err
	}, func() error {
		_, err := syncProject(sb, repoB)
		return err
	})
	namesA := graphNames(t, sa)
	namesB := graphNames(t, sb)
	if !namesA["AlphaV2"] || namesA["BetaV2"] || namesA["SharedB"] {
		t.Fatalf("A 项目并发刷新后图谱被污染: %v", namesA)
	}
	if !namesB["BetaV2"] || namesB["AlphaV2"] || namesB["SharedA"] {
		t.Fatalf("B 项目并发刷新后图谱被污染: %v", namesB)
	}
	for _, s := range []*storage.Store{sa, sb} {
		docs := docBodies(t, s)
		body := docs["file:shared.go"]
		if body == "" {
			t.Fatalf("同名文件文档在并发刷新后丢失: %v", docs)
		}
	}
}

func TestConcurrentKnowledgeWriteIsolated(t *testing.T) {
	f := newFixture(t)
	repoA := newRepoDir(t, "repo-a")
	repoB := newRepoDir(t, "repo-b")
	a := f.register(repoA)
	b := f.register(repoB)
	sa := f.openStore(a.ProjectID)
	sb := f.openStore(b.ProjectID)
	runConcurrently(t, func() error {
		return writeCardErr(sa, "card:same", "same.md", "甲约定", "alphaonly 并发写入内容")
	}, func() error {
		return writeCardErr(sb, "card:same", "same.md", "乙约定", "betaonly 并发写入内容")
	})
	for _, tc := range []struct {
		name string
		s    *storage.Store
		want string
		bad  string
	}{
		{"A", sa, "甲约定", "乙约定"},
		{"B", sb, "乙约定", "甲约定"},
	} {
		docs := docBodies(t, tc.s)
		body, ok := docs["card:same"]
		if !ok {
			t.Fatalf("%s 项目缺少写入的知识", tc.name)
		}
		if tc.bad == "乙约定" && body == "" {
			t.Fatalf("%s 项目知识正文为空", tc.name)
		}
		meta, ok, err := tc.s.GetDocMeta("card:same")
		if err != nil || !ok {
			t.Fatalf("%s 项目元数据缺失: %v %v", tc.name, err, ok)
		}
		if meta.Name != tc.want || meta.Version != 1 {
			t.Fatalf("%s 项目元数据串库: %+v", tc.name, meta)
		}
		logs, err := tc.s.ListLogs("card:same", 10)
		if err != nil || len(logs) != 1 {
			t.Fatalf("%s 项目贡献日志应只有一条: %v %d", tc.name, err, len(logs))
		}
	}
}

func TestConcurrentGitChangesIsolated(t *testing.T) {
	repoA := newGitRepo(t, "repo-a")
	repoB := newGitRepo(t, "repo-b")
	f := newFixture(t)
	pa := f.register(repoA)
	pb := f.register(repoB)
	writeFile(t, repoA, "a-only.txt", "alpha\n")
	writeFile(t, repoB, "b-only.txt", "beta\n")
	var mu sync.Mutex
	got := map[string][]model.Change{}
	runConcurrently(t, func() error {
		list, err := gitdiff.WorkingChanges(pa.RepoRoot)
		if err != nil {
			return err
		}
		mu.Lock()
		defer mu.Unlock()
		got["A"] = list
		return nil
	}, func() error {
		list, err := gitdiff.WorkingChanges(pb.RepoRoot)
		if err != nil {
			return err
		}
		mu.Lock()
		defer mu.Unlock()
		got["B"] = list
		return nil
	})
	check := func(name, want, bad string) {
		t.Helper()
		found := false
		for _, ch := range got[name] {
			if ch.Path == bad {
				t.Fatalf("%s 项目变更检测混入对方文件 %s: %+v", name, bad, got[name])
			}
			if ch.Path == want {
				found = true
			}
		}
		if !found {
			t.Fatalf("%s 项目变更检测缺少自己的文件 %s: %+v", name, want, got[name])
		}
	}
	check("A", "a-only.txt", "b-only.txt")
	check("B", "b-only.txt", "a-only.txt")
}
