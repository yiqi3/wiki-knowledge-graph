// concurrency_test 独立验证两个项目并发索引、知识写入与 Git 变更检测不互相干扰。
package isolationaccept

import (
	"os/exec"
	"path/filepath"
	"strings"
	"sync"
	"testing"

	"repo-wiki/internal/gitdiff"
	"repo-wiki/internal/storage"
)

func TestConcurrentIndexRefreshIsolated(t *testing.T) {
	dataDir := t.TempDir()
	a := registerProject(t, dataDir, fakeRepo(t, map[string]string{
		"shared.go": "package main\nfunc SharedA() {}\n",
		"a.go":      "package main\nfunc Alpha() {}\n",
	}))
	b := registerProject(t, dataDir, fakeRepo(t, map[string]string{
		"shared.go": "package main\nfunc SharedB() {}\n",
		"b.go":      "package main\nfunc Beta() {}\n",
	}))
	// 预热一次，再同时修改两项目并并发刷新。
	syncRepo(t, a)
	syncRepo(t, b)
	writeFile(t, a.repo, "a.go", "package main\nfunc AlphaV2() {}\n")
	writeFile(t, b.repo, "b.go", "package main\nfunc BetaV2() {}\n")
	runConcurrently(t, func() error {
		_, err := syncProject(a)
		return err
	}, func() error {
		_, err := syncProject(b)
		return err
	})
	namesA := graphNames(t, a.store)
	namesB := graphNames(t, b.store)
	if !namesA["AlphaV2"] || namesA["BetaV2"] || namesA["SharedB"] {
		t.Fatalf("A 项目并发刷新后图谱被污染: %v", namesA)
	}
	if !namesB["BetaV2"] || namesB["AlphaV2"] || namesB["SharedA"] {
		t.Fatalf("B 项目并发刷新后图谱被污染: %v", namesB)
	}
	filesA, err := a.store.ListFiles()
	if err != nil {
		t.Fatal(err)
	}
	filesB, err := b.store.ListFiles()
	if err != nil {
		t.Fatal(err)
	}
	if len(filesA) != 2 || len(filesB) != 2 {
		t.Fatalf("文件记录应各为 2 条: A=%d B=%d", len(filesA), len(filesB))
	}
}

func TestConcurrentKnowledgeWriteIsolated(t *testing.T) {
	dataDir := t.TempDir()
	a := registerProject(t, dataDir, fakeRepo(t, map[string]string{"main.go": "package main\n"}))
	b := registerProject(t, dataDir, fakeRepo(t, map[string]string{"main.go": "package main\n"}))
	runConcurrently(t, func() error {
		return writeCardErr(a.store, "card:same", "same.md", "甲约定", "alpha 并发写入内容")
	}, func() error {
		return writeCardErr(b.store, "card:same", "same.md", "乙约定", "beta 并发写入内容")
	})
	for _, tc := range []struct {
		name string
		s    *storage.Store
		want string
		bad  string
	}{
		{"A", a.store, "甲约定", "乙约定"},
		{"B", b.store, "乙约定", "甲约定"},
	} {
		docs, err := tc.s.ListDocs()
		if err != nil {
			t.Fatal(err)
		}
		found := false
		for _, d := range docs {
			if d.Key == "card:same" {
				found = true
				if d.Title != tc.want || strings.Contains(d.Body, tc.bad) {
					t.Fatalf("%s 项目知识被并发写入串改: %+v", tc.name, d)
				}
			}
		}
		if !found {
			t.Fatalf("%s 项目缺少写入的知识", tc.name)
		}
		meta, ok, err := tc.s.GetDocMeta("card:same")
		if err != nil || !ok || meta.Name != tc.want || meta.Version != 1 {
			t.Fatalf("%s 项目元数据异常: %v %v %+v", tc.name, err, ok, meta)
		}
		logs, err := tc.s.ListLogs("card:same", 10)
		if err != nil || len(logs) != 1 {
			t.Fatalf("%s 项目贡献日志应只有一条: %v %d", tc.name, err, len(logs))
		}
	}
}

func TestConcurrentGitChangesIsolated(t *testing.T) {
	if _, err := exec.LookPath("git"); err != nil {
		t.Skip("未找到 git，跳过并发 Git 变更检测")
	}
	ra := newGitRepo(t, map[string]string{"main.go": "package main\nfunc A() {}\n"})
	rb := newGitRepo(t, map[string]string{"main.go": "package main\nfunc B() {}\n"})
	dataDir := t.TempDir()
	pa := registerProject(t, dataDir, ra.dir)
	pb := registerProject(t, dataDir, rb.dir)
	writeFile(t, ra.dir, "a-only.txt", "alpha\n")
	writeFile(t, rb.dir, "b-only.txt", "beta\n")
	var changesA, changesB []string
	var errA, errB error
	var mu sync.Mutex
	runConcurrently(t, func() error {
		list, err := gitdiff.WorkingChanges(pa.repo)
		mu.Lock()
		defer mu.Unlock()
		for _, ch := range list {
			changesA = append(changesA, ch.Path)
		}
		errA = err
		return err
	}, func() error {
		list, err := gitdiff.WorkingChanges(pb.repo)
		mu.Lock()
		defer mu.Unlock()
		for _, ch := range list {
			changesB = append(changesB, ch.Path)
		}
		errB = err
		return err
	})
	if errA != nil || errB != nil {
		t.Fatalf("并发 Git 变更检测失败: %v / %v", errA, errB)
	}
	if !contains(changesA, "a-only.txt") || contains(changesA, "b-only.txt") {
		t.Fatalf("A 项目 Git 变更异常: %v", changesA)
	}
	if !contains(changesB, "b-only.txt") || contains(changesB, "a-only.txt") {
		t.Fatalf("B 项目 Git 变更异常: %v", changesB)
	}
	if _, err := gitdiff.WorkingChanges(filepath.Dir(ra.dir)); err == nil {
		t.Fatal("非仓库根目录不得被当作项目仓库")
	}
}
