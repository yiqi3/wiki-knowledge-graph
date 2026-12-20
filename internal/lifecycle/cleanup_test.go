package lifecycle

import (
	"os"
	"path/filepath"
	"testing"

	"repo-wiki/internal/model"
	"repo-wiki/internal/storage"
)

func newCleanupStore(t *testing.T) (*storage.Store, string) {
	t.Helper()
	repo := t.TempDir()
	if err := os.MkdirAll(filepath.Join(repo, ".git"), 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(repo, "main.go"), []byte("package main\nfunc main() {}\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	dataDir := t.TempDir()
	reg, err := storage.OpenRegistry(dataDir)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { reg.Close() })
	p, err := reg.RegisterProject(repo)
	if err != nil {
		t.Fatal(err)
	}
	s, err := storage.OpenProjectStore(dataDir, p.ProjectID)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { s.Close() })
	return s, repo
}

func TestCleanupCandidatesFindMissingSourcesOnly(t *testing.T) {
	s, repo := newCleanupStore(t)
	if _, err := WriteKnowledge(s, WriteInput{DocKey: "card:ok", Kind: "card", Path: "card/ok.md", Title: "ok",
		Body: "入口在 main.go", Status: model.StatusVerified, SourceFiles: []string{"main.go"}, Basis: "读源码"}, ""); err != nil {
		t.Fatal(err)
	}
	if _, err := WriteKnowledge(s, WriteInput{DocKey: "card:gone", Kind: "card", Path: "card/gone.md", Title: "gone",
		Body: "引用已删除文件", Status: model.StatusVerified, SourceFiles: []string{"removed.go", "main.go"}, Basis: "读源码"}, ""); err != nil {
		t.Fatal(err)
	}
	if _, err := WriteKnowledge(s, WriteInput{DocKey: "page:multi", Kind: "page", Path: "page/multi.md", Title: "multi",
		Body: "两个来源都失效", Status: model.StatusPending, SourceFiles: []string{"a.go", "b.go"}, Basis: "读源码"}, ""); err != nil {
		t.Fatal(err)
	}
	cands, err := CleanupCandidates(s, repo)
	if err != nil {
		t.Fatal(err)
	}
	if len(cands) != 2 {
		t.Fatalf("应有 2 条失效候选: %+v", cands)
	}
	if cands[0].DocKey != "card:gone" || cands[0].Kind != "card" {
		t.Fatalf("候选应按文档键排序: %+v", cands)
	}
	if len(cands[0].MissingSources) != 1 || cands[0].MissingSources[0] != "removed.go" {
		t.Fatalf("只应列出缺失来源，保留仍存在的 main.go: %+v", cands[0])
	}
	if cands[1].DocKey != "page:multi" || cands[1].Kind != "page" || len(cands[1].MissingSources) != 2 {
		t.Fatalf("页面候选来源列表不对: %+v", cands[1])
	}
	// dry-run 语义：检测不得删除任何文档或元数据。
	docs, err := s.ListDocs()
	if err != nil || len(docs) != 3 {
		t.Fatalf("检测不应删除文档: %v %+v", err, docs)
	}
	if _, ok, _ := s.GetDocMeta("card:gone"); !ok {
		t.Fatal("检测不应删除元数据")
	}
}

func TestCleanupCandidatesAfterSourceDeleted(t *testing.T) {
	s, repo := newCleanupStore(t)
	if _, err := WriteKnowledge(s, WriteInput{DocKey: "card:main", Kind: "card", Path: "card/main.md", Title: "main",
		Body: "入口在 main.go", Status: model.StatusVerified, SourceFiles: []string{"main.go"}, Basis: "读源码"}, ""); err != nil {
		t.Fatal(err)
	}
	cands, err := CleanupCandidates(s, repo)
	if err != nil || len(cands) != 0 {
		t.Fatalf("源码存在时不应有候选: %v %+v", err, cands)
	}
	if err := os.Remove(filepath.Join(repo, "main.go")); err != nil {
		t.Fatal(err)
	}
	cands, err = CleanupCandidates(s, repo)
	if err != nil || len(cands) != 1 || cands[0].DocKey != "card:main" {
		t.Fatalf("源码删除后应检出候选: %v %+v", err, cands)
	}
	if cands[0].MissingSources[0] != "main.go" {
		t.Fatalf("缺失来源应为 main.go: %+v", cands[0])
	}
}

func TestCleanupCandidatesRejectsBadInputAndEscapes(t *testing.T) {
	s, repo := newCleanupStore(t)
	if _, err := CleanupCandidates(nil, repo); err == nil {
		t.Fatal("空存储应报错")
	}
	if _, err := CleanupCandidates(s, " "); err == nil {
		t.Fatal("空仓库根应报错")
	}
	if err := s.UpsertDocMeta(model.DocMeta{Key: "card:escape", Kind: "card", Status: model.StatusPending,
		SourceFiles: []string{"../outside.go"}, Basis: "读源码"}); err != nil {
		t.Fatal(err)
	}
	cands, err := CleanupCandidates(s, repo)
	if err != nil || len(cands) != 1 || cands[0].DocKey != "card:escape" {
		t.Fatalf("越界路径应视为失效来源: %v %+v", err, cands)
	}
}
