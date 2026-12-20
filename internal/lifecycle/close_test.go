// close_test 覆盖任务结束维护：受影响知识标记、幂等与不编造。
package lifecycle

import (
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"

	"repo-wiki/internal/model"
)

func newGitRepo(t *testing.T) string {
	t.Helper()
	if _, err := exec.LookPath("git"); err != nil {
		t.Skip("环境缺少 git，跳过")
	}
	dir := t.TempDir()
	home := t.TempDir()
	t.Setenv("GIT_CONFIG_NOSYSTEM", "1")
	t.Setenv("GIT_CONFIG_GLOBAL", "/dev/null")
	t.Setenv("HOME", home)
	t.Setenv("XDG_CONFIG_HOME", home)
	runGit(t, dir, "init", "-q")
	runGit(t, dir, "config", "user.name", "test-user")
	runGit(t, dir, "config", "user.email", "test@example.com")
	if err := os.WriteFile(filepath.Join(dir, "a.go"), []byte("package main\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	runGit(t, dir, "add", "a.go")
	runGit(t, dir, "commit", "-q", "-m", "基线")
	return dir
}

func runGit(t *testing.T, dir string, args ...string) {
	t.Helper()
	cmd := exec.Command("git", args...)
	cmd.Dir = dir
	cmd.Env = append(os.Environ(), "GIT_CONFIG_NOSYSTEM=1", "GIT_CONFIG_GLOBAL=/dev/null", "GIT_TERMINAL_PROMPT=0")
	if out, err := cmd.CombinedOutput(); err != nil {
		t.Fatalf("git %v 失败: %v\n%s", args, err, out)
	}
}

func TestCloseSessionMarksAffectedDoc(t *testing.T) {
	repo := newGitRepo(t)
	s := newStore(t)
	if _, err := WriteKnowledge(s, WriteInput{DocKey: "card:a", Kind: "card", Title: "a", Body: "a.go 的入口", Status: model.StatusVerified, SourceFiles: []string{"a.go"}, Basis: "读源码"}, ""); err != nil {
		t.Fatal(err)
	}
	if _, err := WriteKnowledge(s, WriteInput{DocKey: "card:other", Kind: "card", Title: "other", Body: "无关内容", Status: model.StatusVerified, SourceFiles: []string{"other.go"}, Basis: "读源码"}, ""); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(repo, "a.go"), []byte("package main\n// 修改\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	out, err := CloseSession(s, repo, CloseInput{Query: "改入口", Findings: []string{"入口可延迟初始化"}})
	if err != nil {
		t.Fatal(err)
	}
	if len(out.Changes) != 1 || out.Changes[0].Path != "a.go" {
		t.Fatalf("应检测到 a.go 变更: %+v", out.Changes)
	}
	if len(out.AffectedDocs) != 1 || out.AffectedDocs[0].DocKey != "card:a" || !out.AffectedDocs[0].NeedsReverify {
		t.Fatalf("应只命中 card:a 并要求复核: %+v", out.AffectedDocs)
	}
	if len(out.StaleMarked) != 1 || out.StaleMarked[0] != "card:a" {
		t.Fatalf("应标记 card:a 可能过期: %+v", out.StaleMarked)
	}
	meta, _, _ := s.GetDocMeta("card:a")
	if meta.Status != model.StatusPossiblyStale {
		t.Fatalf("状态应为 possibly_stale: %+v", meta)
	}
	otherMeta, _, _ := s.GetDocMeta("card:other")
	if otherMeta.Status != model.StatusVerified {
		t.Fatalf("无关知识不得被改动: %+v", otherMeta)
	}
	if len(out.Gaps) != 0 {
		t.Fatalf("a.go 已有知识覆盖，不应列为缺口: %+v", out.Gaps)
	}
	if len(out.SuggestedActions) == 0 || !strings.Contains(strings.Join(out.SuggestedActions, "；"), "待验证") {
		t.Fatalf("应生成写入建议且提醒待验证: %+v", out.SuggestedActions)
	}
}

func TestCloseSessionIdempotentAndGaps(t *testing.T) {
	repo := newGitRepo(t)
	s := newStore(t)
	if _, err := WriteKnowledge(s, WriteInput{DocKey: "card:a", Kind: "card", Title: "a", Body: "a.go", Status: model.StatusVerified, SourceFiles: []string{"a.go"}, Basis: "读源码"}, ""); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(repo, "a.go"), []byte("package main\n// 改\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(repo, "new.go"), []byte("package main\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	out1, err := CloseSession(s, repo, CloseInput{})
	if err != nil {
		t.Fatal(err)
	}
	if len(out1.StaleMarked) != 1 {
		t.Fatalf("首次应标记 1 条: %+v", out1.StaleMarked)
	}
	if len(out1.Gaps) != 1 || out1.Gaps[0] != "new.go" {
		t.Fatalf("new.go 无知识来源应列为缺口: %+v", out1.Gaps)
	}
	out2, err := CloseSession(s, repo, CloseInput{})
	if err != nil {
		t.Fatal(err)
	}
	if len(out2.StaleMarked) != 0 {
		t.Fatalf("重复调用不得重复标记: %+v", out2.StaleMarked)
	}
	if len(out2.AffectedDocs) != 1 || out2.AffectedDocs[0].NeedsReverify {
		t.Fatalf("已标过的不应再要求复核: %+v", out2.AffectedDocs)
	}
}

func TestCloseSessionUsesExplicitChangedFiles(t *testing.T) {
	s := newStore(t)
	if _, err := WriteKnowledge(s, WriteInput{DocKey: "card:c", Kind: "card", Title: "c", Body: "c.go", Status: model.StatusVerified, SourceFiles: []string{"c.go"}, Basis: "读源码"}, ""); err != nil {
		t.Fatal(err)
	}
	out, err := CloseSession(s, "", CloseInput{ChangedFiles: []string{"./c.go"}})
	if err != nil {
		t.Fatal(err)
	}
	if len(out.AffectedDocs) != 1 || out.AffectedDocs[0].DocKey != "card:c" {
		t.Fatalf("显式变更文件应匹配知识: %+v", out.AffectedDocs)
	}
	if _, err := CloseSession(s, "", CloseInput{}); err == nil {
		t.Fatal("既无变更文件也无仓库根应报错，不得编造")
	}
}

func TestRenameMatchesOldSourceWithoutMutatingPreview(t *testing.T) {
	repo := newGitRepo(t)
	s := newStore(t)
	in := WriteInput{DocKey: "card:rename", Kind: "card", Title: "项目决策", Body: "入口文件", Status: model.StatusVerified, SourceFiles: []string{"./a.go"}, Basis: "源码"}
	if _, err := WriteKnowledge(s, in, ""); err != nil {
		t.Fatal(err)
	}
	runGit(t, repo, "mv", "a.go", "b.go")
	changes, err := resolveChanges(s.Context(), repo, CloseInput{})
	if err != nil {
		t.Fatal(err)
	}
	hits, gaps, err := AnalyzeImpact(s, changes)
	if err != nil || len(hits) != 1 || !hits[0].Source || hits[0].Change != "b.go" || len(gaps) != 0 {
		t.Fatalf("%v %+v %v", err, hits, gaps)
	}
	if m, _, err := s.GetDocMeta(in.DocKey); err != nil || m.Status != model.StatusVerified {
		t.Fatal("预览改变了知识状态")
	}
	out, err := CloseSession(s, repo, CloseInput{})
	if err != nil || len(out.StaleMarked) != 1 || out.StaleMarked[0] != in.DocKey {
		t.Fatalf("%v %+v", err, out)
	}
}
