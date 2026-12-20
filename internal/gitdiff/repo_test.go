package gitdiff

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestRejectsNonRepoAndSubdir(t *testing.T) {
	isolateGitEnv(t)
	dir := t.TempDir()
	if _, err := WorkingChanges(dir); !errors.Is(err, ErrNotGitRepo) {
		t.Fatalf("非仓库应返回 ErrNotGitRepo，得到: %v", err)
	}
	if _, err := HeadCommit(dir); !errors.Is(err, ErrNotGitRepo) {
		t.Fatalf("非仓库应返回 ErrNotGitRepo，得到: %v", err)
	}
	if _, err := Since(dir, "HEAD", "HEAD"); !errors.Is(err, ErrNotGitRepo) {
		t.Fatalf("非仓库应返回 ErrNotGitRepo，得到: %v", err)
	}
	r := newTestRepo(t)
	r.write("sub/x.txt", "x\n")
	r.commit("基线")
	_, err := WorkingChanges(filepath.Join(r.dir, "sub"))
	if !errors.Is(err, ErrNotGitRepo) {
		t.Fatalf("子目录应返回 ErrNotGitRepo，得到: %v", err)
	}
	if strings.Contains(err.Error(), r.dir) {
		t.Fatalf("错误信息不能泄露绝对路径: %v", err)
	}
	if _, err := WorkingChanges(filepath.Join(dir, "missing")); err == nil {
		t.Fatal("不存在的目录应报错")
	}
	if _, err := WorkingChanges(""); err == nil {
		t.Fatal("空仓库根应报错")
	}
}

func TestHeadCommitTracksCurrentHead(t *testing.T) {
	r := newTestRepo(t)
	r.write("a.txt", "a\n")
	r.commit("基线")
	first, err := HeadCommit(r.dir)
	if err != nil {
		t.Fatalf("HeadCommit 失败: %v", err)
	}
	if want := r.git("rev-parse", "HEAD"); first != want {
		t.Fatalf("HEAD 哈希不符: 得到 %q, 期望 %q", first, want)
	}
	r.write("a.txt", "b\n")
	r.commit("第二提交")
	second, err := HeadCommit(r.dir)
	if err != nil {
		t.Fatalf("HeadCommit 失败: %v", err)
	}
	if second == first || second != r.git("rev-parse", "HEAD") {
		t.Fatalf("提交后 HEAD 应更新: 得到 %q", second)
	}
}

func TestIndexRejectsParentAndIgnoresExternalGitDir(t *testing.T) {
	parent := newTestRepo(t)
	parent.write("nested/local.go", "package example")
	child := filepath.Join(parent.dir, "nested")
	if err := os.Mkdir(filepath.Join(child, ".git"), 0700); err != nil {
		t.Fatal(err)
	}
	if _, err := Index(context.Background(), child); !errors.Is(err, ErrNotGitRepo) {
		t.Fatalf("误用了父仓库 %v", err)
	}
	other := newTestRepo(t)
	other.write("other.go", "package other")
	t.Setenv("GIT_DIR", filepath.Join(parent.dir, ".git"))
	t.Setenv("GIT_WORK_TREE", parent.dir)
	paths, err := Index(context.Background(), other.dir)
	if _, ok := paths["other.go"]; err != nil || !ok || len(paths) != 1 {
		t.Fatalf("误用环境变量 %v %v", paths, err)
	}
}
