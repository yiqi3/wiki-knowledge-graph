// source_data_test 覆盖全量重建前的源码派生数据清理：只清文件/文档/图谱，保留用户知识。
package storage

import (
	"strings"
	"testing"

	"repo-wiki/internal/model"
)

func seedSourceAndKnowledge(t *testing.T, s *Store) {
	t.Helper()
	if err := s.UpsertFiles([]model.FileEntry{{Path: "main.go", Hash: "h1", Size: 10, ModTime: 1, Language: "go"}}); err != nil {
		t.Fatal(err)
	}
	if err := s.UpsertDocs([]model.Doc{
		{Key: "file:main.go", Kind: "file", Path: "main.go", Title: "main.go", Body: "package main", Tokens: []string{"main"}},
		{Key: "card:auth", Kind: "card", Path: "card/auth.md", Title: "登录", Body: "认证逻辑在登录页", Tokens: []string{"登录", "认证"}},
	}); err != nil {
		t.Fatal(err)
	}
	if err := s.UpsertDocMeta(model.DocMeta{Key: "card:auth", Kind: "card", Name: "登录", Status: model.StatusVerified,
		SourceFiles: []string{"main.go"}, Basis: "读源码", Version: 1}); err != nil {
		t.Fatal(err)
	}
	if err := s.SaveDocVersion(model.DocVersion{Key: "card:auth", Version: 1, Title: "登录", Body: "认证逻辑在登录页",
		Path: "card/auth.md", Kind: "card", Status: model.StatusVerified}); err != nil {
		t.Fatal(err)
	}
	if err := s.AppendLog(model.KnowledgeLog{DocKey: "card:auth", Action: "create", OldVersion: 0, NewVersion: 1, Source: "human"}); err != nil {
		t.Fatal(err)
	}
	if err := s.UpsertGraphNodes([]model.GraphNode{{ID: "file:main.go", Kind: "file", Name: "main.go", Path: "main.go"}}); err != nil {
		t.Fatal(err)
	}
	if err := s.UpsertGraphEdges([]model.GraphEdge{{Src: "file:main.go", Dst: "file:main.go", RelType: "defines",
		SourcePath: "main.go", EvidenceType: "static_analysis", Confidence: "static"}}); err != nil {
		t.Fatal(err)
	}
}

func TestClearSourceDataKeepsKnowledgeAndMeta(t *testing.T) {
	s := newProjectStore(t)
	seedSourceAndKnowledge(t, s)
	counts, err := s.ClearSourceData()
	if err != nil {
		t.Fatal(err)
	}
	if counts.Files != 1 || counts.Docs != 1 || counts.GraphNodes != 1 || counts.GraphEdges != 1 {
		t.Fatalf("清空计数不对: %+v", counts)
	}
	files, _ := s.ListFiles()
	if len(files) != 0 {
		t.Fatalf("files 应清空: %+v", files)
	}
	docs, _ := s.ListDocs()
	if len(docs) != 1 || docs[0].Key != "card:auth" {
		t.Fatalf("只应保留用户知识文档: %+v", docs)
	}
	if hits, err := s.SearchDocs([]string{"登录"}, 10); err != nil || len(hits) != 1 || hits[0].Key != "card:auth" {
		t.Fatalf("用户知识全文索引应保留: %v %+v", err, hits)
	}
	if hits, err := s.SearchDocs([]string{"package"}, 10); err != nil || len(hits) != 0 {
		t.Fatalf("源码文档全文索引应清空: %v %+v", err, hits)
	}
	if nodes, _ := s.ListGraphNodes(); len(nodes) != 0 {
		t.Fatalf("图谱节点应清空: %+v", nodes)
	}
	if edges, _ := s.ListGraphEdges(); len(edges) != 0 {
		t.Fatalf("图谱边应清空: %+v", edges)
	}
	if meta, ok, err := s.GetDocMeta("card:auth"); err != nil || !ok || meta.Status != model.StatusVerified || len(meta.SourceFiles) != 1 {
		t.Fatalf("元数据应保留: %v %+v", err, meta)
	}
	if vers, err := s.ListDocVersions("card:auth"); err != nil || len(vers) != 1 {
		t.Fatalf("历史版本应保留: %v %+v", err, vers)
	}
	if logs, err := s.ListLogs("card:auth", 10); err != nil || len(logs) != 1 || !strings.Contains(logs[0].Action, "create") {
		t.Fatalf("贡献日志应保留: %v %+v", err, logs)
	}
}
