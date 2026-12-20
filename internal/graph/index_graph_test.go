package graph

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"repo-wiki/internal/model"
	"repo-wiki/internal/storage"
)

func newGraphRepo(t *testing.T) (string, *storage.Store) {
	t.Helper()
	repo := t.TempDir()
	if err := os.MkdirAll(filepath.Join(repo, ".git"), 0o700); err != nil {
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
	return repo, s
}

func writeRepoFile(t *testing.T, repo, rel, content string) {
	t.Helper()
	full := filepath.Join(repo, filepath.FromSlash(rel))
	if err := os.MkdirAll(filepath.Dir(full), 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(full, []byte(content), 0o600); err != nil {
		t.Fatal(err)
	}
}

func TestIndexProjectFiltersAndRescansWithoutDuplicates(t *testing.T) {
	repo, store := newGraphRepo(t)
	writeRepoFile(t, repo, "main.go", "package main\nfunc main() { helper() }\nfunc helper() {}\n")
	writeRepoFile(t, repo, "app.js", "function main() { helper(); }\nfunction helper() {}\n")
	writeRepoFile(t, repo, "tool.py", "def main():\n    helper()\ndef helper():\n    pass\n")
	writeRepoFile(t, repo, "web.php", "<?php\nfunction main() { helper(); }\nfunction helper() {}\n")
	writeRepoFile(t, repo, "bad.go", "package main\nfunc main( {\n")
	writeRepoFile(t, repo, "README.md", "# notes\n")
	writeRepoFile(t, repo, "binary.go", "\x00\x01\x02")
	writeRepoFile(t, repo, "big.py", strings.Repeat("x", MaxSourceBytes+1))
	writeRepoFile(t, repo, "../outside.go", "package x\nfunc sneaky() {}\n")
	files := []model.FileEntry{
		{Path: "main.go", Language: "go"},
		{Path: "app.js", Language: "javascript"},
		{Path: "tool.py", Language: "python"},
		{Path: "web.php", Language: "php"},
		{Path: "bad.go", Language: "go"},
		{Path: "README.md", Language: "markdown"},
		{Path: "binary.go", Language: "go"},
		{Path: "big.py", Language: "python"},
		{Path: "../outside.go", Language: "go"},
	}
	sum, err := IndexProject(store, repo, files)
	if err != nil {
		t.Fatalf("索引失败: %v", err)
	}
	if sum.FilesAnalyzed != 4 || sum.FilesSkipped != 5 {
		t.Fatalf("跳过计数不对: %+v", sum)
	}
	if sum.Nodes == 0 || sum.Edges == 0 || len(sum.CapabilityNotes) == 0 {
		t.Fatalf("汇总信息不完整: %+v", sum)
	}
	edges1, err := store.ListGraphEdges()
	if err != nil {
		t.Fatal(err)
	}
	if len(edges1) != sum.Edges {
		t.Fatalf("落库边数不一致: %d vs %d", len(edges1), sum.Edges)
	}
	if _, err := IndexProject(store, repo, files); err != nil {
		t.Fatalf("重扫失败: %v", err)
	}
	edges2, err := store.ListGraphEdges()
	if err != nil {
		t.Fatal(err)
	}
	if len(edges2) != len(edges1) {
		t.Fatalf("重扫后不应出现重复边: %d vs %d", len(edges2), len(edges1))
	}
	for _, e := range edges2 {
		if e.RelType == RelCalls && (e.EvidenceType != EvidenceStaticAnalysis || e.Confidence != ConfidenceStatic) {
			t.Fatalf("调用边证据不符: %+v", e)
		}
	}
}

func TestQueryNeighborsAndStats(t *testing.T) {
	repo, store := newGraphRepo(t)
	writeRepoFile(t, repo, "main.go", "package main\nfunc main() { helper() }\nfunc helper() {}\n")
	files := []model.FileEntry{{Path: "main.go", Language: "go"}}
	if _, err := IndexProject(store, repo, files); err != nil {
		t.Fatal(err)
	}
	nodes, edges, err := QueryNeighbors(store, "main", 2)
	if err != nil {
		t.Fatal(err)
	}
	if len(nodes) < 3 || len(edges) < 2 {
		t.Fatalf("邻居查询结果不足: nodes=%d edges=%d", len(nodes), len(edges))
	}
	stats, err := Stats(store)
	if err != nil {
		t.Fatal(err)
	}
	if stats["nodes"] == nil || stats["edges"] == nil {
		t.Fatalf("统计缺少总数字段: %+v", stats)
	}
	byKind, ok := stats["nodes_by_kind"].(map[string]int)
	if !ok || byKind[KindFile] == 0 || byKind[KindSymbol] == 0 {
		t.Fatalf("节点按 kind 统计不对: %+v", stats)
	}
	byEv, ok := stats["edges_by_evidence_type"].(map[string]int)
	if !ok || byEv[EvidenceStaticAnalysis] == 0 {
		t.Fatalf("边按证据统计不对: %+v", stats)
	}
}

func TestIndexProjectCrossFileCalls(t *testing.T) {
	repo, store := newGraphRepo(t)
	writeRepoFile(t, repo, "a.go", "package main\nfunc main() { helper() }\n")
	writeRepoFile(t, repo, "b.go", "package main\nfunc helper() {}\n")
	writeRepoFile(t, repo, "c.py", "def main():\n    helper()\n")
	writeRepoFile(t, repo, "d.py", "def helper():\n    pass\n")
	files := []model.FileEntry{
		{Path: "a.go", Language: "go"}, {Path: "b.go", Language: "go"},
		{Path: "c.py", Language: "python"}, {Path: "d.py", Language: "python"},
	}
	sum, err := IndexProject(store, repo, files)
	if err != nil {
		t.Fatal(err)
	}
	if sum.FilesAnalyzed != 4 {
		t.Fatalf("四个源码都应解析: %+v", sum)
	}
	edges, err := store.ListGraphEdges()
	if err != nil {
		t.Fatal(err)
	}
	crossGo, crossPy := 0, 0
	for _, e := range edges {
		if e.RelType != RelCalls || e.EvidenceType != EvidenceStaticAnalysis {
			continue
		}
		if e.Src == "symbol:a.go:main:2" && e.Dst == "symbol:b.go:helper:2" {
			crossGo++
		}
		if e.Src == "symbol:c.py:main:1" && e.Dst == "symbol:d.py:helper:1" {
			crossPy++
		}
	}
	if crossGo != 1 || crossPy != 1 {
		t.Fatalf("跨文件同名调用应各有一条静态边: go=%d py=%d all=%+v", crossGo, crossPy, edges)
	}
}

func TestExportedErrorPaths(t *testing.T) {
	if _, err := IndexProject(nil, "/tmp", nil); err == nil {
		t.Fatal("空存储应报错")
	}
	if _, _, err := QueryNeighbors(nil, "x", 1); err == nil {
		t.Fatal("空存储查询应报错")
	}
	if _, err := Stats(nil); err == nil {
		t.Fatal("空存储统计应报错")
	}
}
