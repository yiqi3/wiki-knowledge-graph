package security

import (
	"os"
	"path/filepath"
	"testing"
)

func writeTestFile(t *testing.T, path, content string) {
	t.Helper()
	if err := os.MkdirAll(filepath.Dir(path), 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte(content), 0o600); err != nil {
		t.Fatal(err)
	}
}

// fakeMainRepo 构造含最小 Git 元数据的主仓库，供 Worktree 布局测试使用。
func fakeMainRepo(t *testing.T) string {
	t.Helper()
	dir := t.TempDir()
	writeTestFile(t, filepath.Join(dir, ".git", "HEAD"), "ref: refs/heads/main\n")
	writeTestFile(t, filepath.Join(dir, ".git", "config"), "[core]\n")
	if err := os.MkdirAll(filepath.Join(dir, ".git", "objects"), 0o700); err != nil {
		t.Fatal(err)
	}
	return dir
}

// fakeWorktree 在 main 仓库下登记一个 Worktree，并返回工作区路径。
func fakeWorktree(t *testing.T, main, name string) string {
	t.Helper()
	wt := filepath.Join(t.TempDir(), name)
	if err := os.MkdirAll(wt, 0o700); err != nil {
		t.Fatal(err)
	}
	gitFilePath := filepath.Join(wt, ".git")
	wtGitDir := filepath.Join(main, ".git", "worktrees", name)
	writeTestFile(t, filepath.Join(wtGitDir, "HEAD"), "ref: refs/heads/feat\n")
	writeTestFile(t, filepath.Join(wtGitDir, "commondir"), "../..\n")
	writeTestFile(t, filepath.Join(wtGitDir, "gitdir"), gitFilePath+"\n")
	writeTestFile(t, gitFilePath, "gitdir: "+wtGitDir+"\n")
	return wt
}

func TestInspectRepoRootAcceptsWorktree(t *testing.T) {
	main := fakeMainRepo(t)
	wt := fakeWorktree(t, main, "wt-one")
	mainLayout, err := InspectRepoRoot(main)
	if err != nil {
		t.Fatalf("主仓库应识别: %v", err)
	}
	wtLayout, err := InspectRepoRoot(wt)
	if err != nil {
		t.Fatalf("Worktree 应识别: %v", err)
	}
	if mainLayout.IsWorktree || !wtLayout.IsWorktree {
		t.Fatalf("Worktree 标记不对: main=%+v wt=%+v", mainLayout, wtLayout)
	}
	if wtLayout.CommonDir != mainLayout.CommonDir {
		t.Fatalf("Worktree 应指向主仓库公共元数据目录: %s vs %s", wtLayout.CommonDir, mainLayout.CommonDir)
	}
	if err := IsRepoRoot(wt); err != nil {
		t.Fatalf("IsRepoRoot 应接受 Worktree: %v", err)
	}
	sub := filepath.Join(wt, "sub")
	if err := os.MkdirAll(sub, 0o700); err != nil {
		t.Fatal(err)
	}
	if err := IsRepoRoot(sub); err == nil {
		t.Fatal("Worktree 子目录不是仓库根，必须拒绝")
	}
}

func TestInspectRepoRootRejectsSpoofedLayouts(t *testing.T) {
	main := fakeMainRepo(t)
	// 子目录 .git 文件回指父级 .git：Git 可接受但不是独立仓库根。
	parentRef := filepath.Join(main, "parent-ref")
	writeTestFile(t, filepath.Join(parentRef, ".git"), "gitdir: ../.git\n")
	// 子目录 .git 为指向父级 .git 的符号链接。
	linkDir := filepath.Join(main, "link-git")
	if err := os.MkdirAll(linkDir, 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(filepath.Join(main, ".git"), filepath.Join(linkDir, ".git")); err != nil {
		t.Skipf("当前环境不支持符号链接: %v", err)
	}
	// Worktree 元数据缺少回链或公共目录缺少对象目录。
	badWT := filepath.Join(t.TempDir(), "bad-wt")
	badDir := filepath.Join(main, ".git", "worktrees", "bad")
	writeTestFile(t, filepath.Join(badDir, "HEAD"), "ref: refs/heads/feat\n")
	writeTestFile(t, filepath.Join(badDir, "commondir"), "../..\n")
	writeTestFile(t, filepath.Join(badDir, "gitdir"), filepath.Join(t.TempDir(), "other", ".git")+"\n")
	writeTestFile(t, filepath.Join(badWT, ".git"), "gitdir: "+badDir+"\n")
	noObjects := filepath.Join(t.TempDir(), "no-objects")
	writeTestFile(t, filepath.Join(noObjects, "HEAD"), "ref: refs/heads/main\n")
	writeTestFile(t, filepath.Join(noObjects, "config"), "[core]\n")
	noObjectsRepo := filepath.Join(t.TempDir(), "repo")
	writeTestFile(t, filepath.Join(noObjectsRepo, ".git"), "gitdir: "+noObjects+"\n")
	cases := []struct {
		name string
		dir  string
	}{
		{"普通目录", t.TempDir()},
		{"子目录", filepath.Join(main, "sub")},
		{"回指父级 .git", parentRef},
		{"符号链接 .git", linkDir},
		{"空 .git 文件", func() string {
			d := t.TempDir()
			writeTestFile(t, filepath.Join(d, ".git"), "")
			return d
		}()},
		{"Worktree 回链不匹配", badWT},
		{"独立 gitdir 缺对象目录", noObjectsRepo},
	}
	if err := os.MkdirAll(filepath.Join(main, "sub"), 0o700); err != nil {
		t.Fatal(err)
	}
	for _, tc := range cases {
		if _, err := InspectRepoRoot(tc.dir); err == nil {
			t.Fatalf("%s 不得被识别为仓库根: %s", tc.name, tc.dir)
		}
		if err := IsRepoRoot(tc.dir); err == nil {
			t.Fatalf("%s 不得通过 IsRepoRoot: %s", tc.name, tc.dir)
		}
	}
}
