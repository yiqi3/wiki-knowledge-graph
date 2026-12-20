package gitdiff

import (
	"errors"
	"strings"
	"testing"

	"repo-wiki/internal/model"
)

func TestSinceBetweenCommits(t *testing.T) {
	r := newTestRepo(t)
	r.write("a.txt", baseContent)
	r.write("b.txt", baseContent)
	r.write("c.txt", "c\n")
	r.write("old-name.txt", baseContent)
	r.write("旧 名称.txt", baseContent)
	r.commit("基线")
	base := r.git("rev-parse", "HEAD")
	r.write("a.txt", baseContent+"修改\n")
	r.write("new.txt", "新\n")
	r.remove("c.txt")
	r.git("mv", "old-name.txt", "new-name.txt")
	r.git("mv", "旧 名称.txt", "新 名称.txt")
	r.commit("第二提交")
	head := r.git("rev-parse", "HEAD")
	want := []model.Change{
		{Path: "a.txt", Status: StatusModified},
		{Path: "c.txt", Status: StatusDeleted},
		{Path: "new-name.txt", OldPath: "old-name.txt", Status: StatusRenamed},
		{Path: "new.txt", Status: StatusAdded},
		{Path: "新 名称.txt", OldPath: "旧 名称.txt", Status: StatusRenamed},
	}
	got, err := Since(r.dir, base, head)
	if err != nil {
		t.Fatalf("Since 失败: %v", err)
	}
	requireChanges(t, got, want)
	gotRev, err := Since(r.dir, "HEAD~1", "HEAD")
	if err != nil {
		t.Fatalf("Since 使用修订版本失败: %v", err)
	}
	requireChanges(t, gotRev, want)
	same, err := Since(r.dir, head, head)
	if err != nil {
		t.Fatalf("相同提交应返回空列表: %v", err)
	}
	if len(same) != 0 {
		t.Fatalf("相同提交应无差异，得到: %#v", same)
	}
}

func TestSinceRejectsInvalidArgs(t *testing.T) {
	r := newTestRepo(t)
	r.write("a.txt", "a\n")
	r.commit("基线")
	cases := []struct {
		name    string
		base    string
		target  string
		wantErr error
	}{
		{name: "空 base", base: "", target: "HEAD", wantErr: ErrEmptyBase},
		{name: "空白 base", base: "   ", target: "HEAD", wantErr: ErrEmptyBase},
		{name: "空 target", base: "HEAD", target: "", wantErr: ErrEmptyTarget},
		{name: "base 以横线开头", base: "--output=/tmp/x", target: "HEAD", wantErr: ErrInvalidRevision},
		{name: "target 以横线开头", base: "HEAD", target: "--other", wantErr: ErrInvalidRevision},
		{name: "base 含换行", base: "HEAD\n--x", target: "HEAD", wantErr: ErrInvalidRevision},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			_, err := Since(r.dir, tc.base, tc.target)
			if !errors.Is(err, tc.wantErr) {
				t.Fatalf("期望错误 %v，得到: %v", tc.wantErr, err)
			}
		})
	}
	_, err := Since(r.dir, "HEAD", "no-such-rev")
	if err == nil {
		t.Fatal("不存在的修订版本应报错")
	}
	if strings.Contains(err.Error(), r.dir) {
		t.Fatalf("错误信息不能泄露绝对路径: %v", err)
	}
}
