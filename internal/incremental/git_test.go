package incremental

import (
	"context"
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"testing"

	"repo-wiki/internal/scanner"
)

func TestGitScanRoundTrip(t *testing.T) {
	repo, store := newEnv(t)
	run := func(args ...string) {
		t.Helper()
		cmd := exec.Command("git", args...)
		cmd.Dir = repo
		if out, err := cmd.CombinedOutput(); err != nil {
			t.Fatalf("git %v: %v %s", args, err, out)
		}
	}
	run("init", "-q")
	writeSource(t, repo, "a name.go", "package p\nfunc Before(){}\n")
	writeSource(t, repo, "保持.md", "说明")
	writeSource(t, repo, "config.yaml", "secret")
	run("add", ".")
	run("-c", "user.name=fixture", "-c", "user.email=fixture@example.invalid", "commit", "-qm", "initial")
	sc := scanner.New(scanner.Options{})
	check := func(reused, hashed int) Result {
		t.Helper()
		prev, err := store.ListFiles()
		if err != nil {
			t.Fatal(err)
		}
		entries, stats, err := sc.ScanIncremental(context.Background(), repo, prev)
		if err != nil || stats.Mode != "git" || stats.Reused != reused || stats.Hashed != hashed {
			t.Fatalf("缓存计数错误: %+v %v", stats, err)
		}
		res, err := Sync(store, repo, entries)
		if err != nil {
			t.Fatal(err)
		}
		return res
	}
	check(0, 2)
	check(2, 0)
	writeSource(t, repo, "a name.go", "package p\nfunc AfterChange(){}\n")
	if check(1, 1).FilesChanged != 1 {
		t.Fatal("未暂存修改丢失")
	}
	run("restore", "a name.go")
	if check(1, 1).FilesChanged != 1 {
		t.Fatal("撤销后的内容未恢复")
	}
	run("mv", "a name.go", "b.go")
	if r := check(1, 1); r.FilesAdded != 1 || r.FilesDeleted != 1 {
		t.Fatal(r)
	}
	writeSource(t, repo, "b.go", "package p\nfunc Staged(){}\n")
	run("add", "b.go")
	if check(1, 1).FilesChanged != 1 {
		t.Fatal("暂存修改未同步")
	}
	writeSource(t, repo, "new.md", "new")
	if err := os.Remove(filepath.Join(repo, "b.go")); err != nil {
		t.Fatal(err)
	}
	if r := check(1, 1); r.FilesAdded != 1 || r.FilesDeleted != 1 {
		t.Fatal(r)
	}
}

func TestScanFallbackAndCancellation(t *testing.T) {
	repo, _ := newEnv(t)
	writeSource(t, repo, "a.md", "data")
	sc := scanner.New(scanner.Options{})
	entries, stats, err := sc.ScanIncremental(context.Background(), repo, nil)
	if err != nil || stats.Mode != "walk" || len(entries) != 1 {
		t.Fatalf("回退错误: %+v %v", stats, err)
	}
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	if _, _, err := sc.ScanIncremental(ctx, repo, entries); !errors.Is(err, context.Canceled) {
		t.Fatal(err)
	}
}
