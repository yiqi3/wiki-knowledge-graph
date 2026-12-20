package gitdiff

import (
	"errors"
	"testing"

	"repo-wiki/internal/model"
)

func TestWorkingChangesCoversAllStates(t *testing.T) {
	r := newTestRepo(t)
	r.write("a.txt", baseContent)
	r.write("b.txt", baseContent)
	r.write("c.txt", "c\n")
	r.write("d.txt", baseContent)
	r.write("e.txt", "e\n")
	r.commit("基线")
	r.write("a.txt", baseContent+"未暂存修改\n")
	r.write("b.txt", baseContent+"已暂存修改\n")
	r.git("add", "b.txt")
	r.remove("c.txt")
	r.git("mv", "d.txt", "d-renamed.txt")
	r.remove("e.txt")
	r.git("add", "e.txt")
	r.write("new/新文件.txt", "新\n")
	r.write("新 文件.txt", "空格\n")
	want := []model.Change{
		{Path: "a.txt", Status: StatusModified},
		{Path: "b.txt", Status: StatusModified, Staged: true},
		{Path: "c.txt", Status: StatusDeleted},
		{Path: "d-renamed.txt", OldPath: "d.txt", Status: StatusRenamed, Staged: true},
		{Path: "e.txt", Status: StatusDeleted, Staged: true},
		{Path: "new/新文件.txt", Status: StatusAdded},
		{Path: "新 文件.txt", Status: StatusAdded},
	}
	got, err := WorkingChanges(r.dir)
	if err != nil {
		t.Fatalf("WorkingChanges 失败: %v", err)
	}
	requireChanges(t, got, want)
	again, err := WorkingChanges(r.dir)
	if err != nil {
		t.Fatalf("第二次 WorkingChanges 失败: %v", err)
	}
	requireChanges(t, again, want)
}

func TestWorkingChangesStagedAndUnstagedSamePath(t *testing.T) {
	r := newTestRepo(t)
	r.write("a.txt", baseContent)
	r.write("m.txt", baseContent)
	r.commit("基线")
	r.write("a.txt", baseContent+"已暂存\n")
	r.git("add", "a.txt")
	r.write("a.txt", baseContent+"已暂存\n未暂存\n")
	r.git("mv", "m.txt", "m2.txt")
	r.write("m2.txt", baseContent+"重命名后修改\n")
	want := []model.Change{
		{Path: "a.txt", Status: StatusModified},
		{Path: "a.txt", Status: StatusModified, Staged: true},
		{Path: "m2.txt", Status: StatusModified},
		{Path: "m2.txt", OldPath: "m.txt", Status: StatusRenamed, Staged: true},
	}
	got, err := WorkingChanges(r.dir)
	if err != nil {
		t.Fatalf("WorkingChanges 失败: %v", err)
	}
	requireChanges(t, got, want)
}

func TestWorkingChangesEmptyRepoListsUntracked(t *testing.T) {
	r := newTestRepo(t)
	r.write("u.txt", "u\n")
	r.write("dir/v.txt", "v\n")
	want := []model.Change{
		{Path: "dir/v.txt", Status: StatusAdded},
		{Path: "u.txt", Status: StatusAdded},
	}
	got, err := WorkingChanges(r.dir)
	if err != nil {
		t.Fatalf("无提交仓库也应列出未跟踪文件: %v", err)
	}
	requireChanges(t, got, want)
	if _, err := HeadCommit(r.dir); !errors.Is(err, ErrNoCommits) {
		t.Fatalf("无提交仓库应返回 ErrNoCommits，得到: %v", err)
	}
	if _, err := Since(r.dir, "HEAD", "HEAD"); err == nil {
		t.Fatal("无提交仓库的提交间差异应报错")
	}
}
