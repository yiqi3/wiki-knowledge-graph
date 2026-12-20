// lifecycle_test 覆盖知识写入证据、冲突保留与状态流转。
package lifecycle

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"repo-wiki/internal/model"
	"repo-wiki/internal/storage"
)

func newStore(t *testing.T) *storage.Store {
	t.Helper()
	dataDir := t.TempDir()
	reg, err := storage.OpenRegistry(dataDir)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { reg.Close() })
	repo := t.TempDir()
	if err := os.MkdirAll(filepath.Join(repo, ".git"), 0o700); err != nil {
		t.Fatal(err)
	}
	p, err := reg.RegisterProject(repo)
	if err != nil {
		t.Fatal(err)
	}
	s, err := storage.OpenProjectStore(dataDir, p.ProjectID)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { s.Close() })
	return s
}

func TestWritePendingThenVerifiedVersioning(t *testing.T) {
	s := newStore(t)
	out, err := WriteKnowledge(s, WriteInput{DocKey: "card:login", Kind: "card", Title: "登录流程", Body: "账号密码校验在 auth.go", Status: model.StatusPending, Actor: "ai"}, "")
	if err != nil || !out.Written || out.Version != 1 {
		t.Fatalf("首次写入待验证应成功且版本 1: %v %+v", err, out)
	}
	out, err = WriteKnowledge(s, WriteInput{
		DocKey: "card:login", Kind: "card", Title: "登录流程", Body: "账号密码校验在 auth.go，已加验证码",
		Status: model.StatusVerified, SourceFiles: []string{"auth.go"}, Basis: "读 auth.go 确认", Actor: "ai",
	}, "abc123")
	if err != nil || !out.Written || out.Version != 2 {
		t.Fatalf("补充证据后应更新且版本 2: %v %+v", err, out)
	}
	logs, err := s.ListLogs("card:login", 10)
	if err != nil || len(logs) != 2 || logs[0].NewVersion != 2 || logs[1].Action != "create" {
		t.Fatalf("贡献日志应有创建与更新两条: %v %+v", err, logs)
	}
	meta, ok, err := s.GetDocMeta("card:login")
	if err != nil || !ok || meta.Status != model.StatusVerified || len(meta.SourceFiles) != 1 {
		t.Fatalf("元数据应保存证据与状态: %v %+v", err, meta)
	}
}

func TestWriteVerifiedRequiresEvidence(t *testing.T) {
	s := newStore(t)
	if _, err := WriteKnowledge(s, WriteInput{DocKey: "card:x", Kind: "card", Title: "x", Body: "内容", Status: model.StatusVerified}, ""); err == nil {
		t.Fatal("verified 缺 source_files 必须拒绝")
	}
	if _, err := WriteKnowledge(s, WriteInput{DocKey: "card:x", Kind: "card", Title: "x", Body: "内容", Status: "foo"}, ""); err == nil {
		t.Fatal("非法状态必须拒绝")
	}
	if _, err := WriteKnowledge(s, WriteInput{DocKey: "card:x", Kind: "wrong", Title: "x", Body: "内容", Status: model.StatusPending}, ""); err == nil {
		t.Fatal("非法 kind 必须拒绝")
	}
	if _, err := WriteKnowledge(s, WriteInput{DocKey: "card:x", Kind: "card", Title: "x", Body: "  ", Status: model.StatusPending}, ""); err == nil {
		t.Fatal("空内容必须拒绝")
	}
}

func TestWriteCannotOverrideVerifiedWithoutEvidence(t *testing.T) {
	s := newStore(t)
	if _, err := WriteKnowledge(s, WriteInput{DocKey: "card:a", Kind: "card", Title: "旧结论", Body: "初始化顺序不可改", Status: model.StatusVerified, SourceFiles: []string{"main.go"}, Basis: "读源码"}, ""); err != nil {
		t.Fatal(err)
	}
	out, err := WriteKnowledge(s, WriteInput{DocKey: "card:a", Kind: "card", Title: "新结论", Body: "AI 觉得可以改初始化顺序", Status: model.StatusPending}, "")
	if err != nil {
		t.Fatal(err)
	}
	if out.Written || !out.ConflictRecorded {
		t.Fatalf("不得覆盖已验证知识，应记录冲突: %+v", out)
	}
	conflicts, err := s.ListConflicts("open")
	if err != nil || len(conflicts) != 1 || !strings.Contains(conflicts[0].OldEvidence, "初始化顺序不可改") {
		t.Fatalf("冲突应保留新旧证据: %v %+v", err, conflicts)
	}
	docs, _ := s.ListDocs()
	if len(docs) != 1 || !strings.Contains(docs[0].Body, "初始化顺序不可改") {
		t.Fatalf("原知识必须保留: %+v", docs)
	}
}

func TestWriteVerifiedOverrideWithFullEvidence(t *testing.T) {
	s := newStore(t)
	if _, err := WriteKnowledge(s, WriteInput{DocKey: "card:b", Kind: "card", Title: "旧结论", Body: "旧实现", Status: model.StatusVerified, SourceFiles: []string{"a.go", "b.go"}, Basis: "读源码"}, ""); err != nil {
		t.Fatal(err)
	}
	out, err := WriteKnowledge(s, WriteInput{
		DocKey: "card:b", Kind: "card", Title: "新结论", Body: "新实现", Status: model.StatusVerified,
		SourceFiles: []string{"a.go"}, Basis: "a.go 与 b.go 已重构，读新源码确认",
	}, "")
	if err != nil {
		t.Fatal(err)
	}
	if !out.Written || out.ConflictRecorded {
		t.Fatalf("证据覆盖旧来源时应允许覆盖: %+v", out)
	}
	conflicts, _ := s.ListConflicts("open")
	if len(conflicts) != 0 {
		t.Fatalf("覆盖成功不应留冲突: %+v", conflicts)
	}
}

func TestMarkPossiblyStaleAndDeprecateKeepDoc(t *testing.T) {
	s := newStore(t)
	if _, err := WriteKnowledge(s, WriteInput{DocKey: "card:c", Kind: "card", Title: "c", Body: "内容", Status: model.StatusVerified, SourceFiles: []string{"c.go"}, Basis: "读源码"}, ""); err != nil {
		t.Fatal(err)
	}
	n, err := MarkPossiblyStale(s, []string{"card:c"}, "c.go 被修改")
	if err != nil || n != 1 {
		t.Fatalf("应标记 1 条可能过期: %v %d", err, n)
	}
	n, err = MarkPossiblyStale(s, []string{"card:c"}, "再次调用")
	if err != nil || n != 0 {
		t.Fatalf("重复标记应幂等: %v %d", err, n)
	}
	meta, _, _ := s.GetDocMeta("card:c")
	if meta.Status != model.StatusPossiblyStale {
		t.Fatalf("状态应为 possibly_stale: %+v", meta)
	}
	if err := Deprecate(s, "card:c", "被新方案取代"); err != nil {
		t.Fatal(err)
	}
	docs, _ := s.ListDocs()
	if len(docs) != 1 {
		t.Fatal("已失效知识不得删除")
	}
	logs, _ := s.ListLogs("card:c", 10)
	if len(logs) != 3 {
		t.Fatalf("应有写入、标过期、标失效三条日志: %+v", logs)
	}
}

func TestResolveConflictWrapper(t *testing.T) {
	s := newStore(t)
	if err := s.RecordConflict("card:a", "update_conflict", "冲突", "旧", "新"); err != nil {
		t.Fatal(err)
	}
	list, _ := Conflicts(s, "open")
	if len(list) != 1 {
		t.Fatal("应有 1 条冲突")
	}
	if err := ResolveConflict(s, list[0].ID, "resolved"); err != nil {
		t.Fatal(err)
	}
	list, _ = Conflicts(s, "open")
	if len(list) != 0 {
		t.Fatal("处理冲突后 open 应为空")
	}
}
