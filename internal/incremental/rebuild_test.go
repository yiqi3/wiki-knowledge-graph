package incremental

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"repo-wiki/internal/model"
)

func TestRebuildClearsSourceDataAndKeepsKnowledge(t *testing.T) {
	repo, store := newEnv(t)
	writeSource(t, repo, "main.go", "package main\nfunc main() { helper() }\nfunc helper() {}\n")
	writeSource(t, repo, "notes.md", "# 说明\n原文内容\n")
	if _, err := Sync(store, repo, scanEntries(t, repo)); err != nil {
		t.Fatal(err)
	}
	// 写入用户知识与元数据、历史版本，验证重建后保留。
	if err := store.UpsertDocs([]model.Doc{{Key: "card:arch", Kind: "card", Path: "card/arch.md",
		Title: "架构", Body: "入口在 main.go", Tokens: []string{"架构", "入口"}}}); err != nil {
		t.Fatal(err)
	}
	if err := store.UpsertDocMeta(model.DocMeta{Key: "card:arch", Kind: "card", Name: "架构",
		Status: model.StatusVerified, SourceFiles: []string{"main.go"}, Basis: "读源码"}); err != nil {
		t.Fatal(err)
	}
	if err := store.SaveDocVersion(model.DocVersion{Key: "card:arch", Version: 1, Title: "架构",
		Body: "入口在 main.go", Path: "card/arch.md", Kind: "card", Status: model.StatusVerified}); err != nil {
		t.Fatal(err)
	}
	if err := store.AppendLog(model.KnowledgeLog{DocKey: "card:arch", Action: "create", NewVersion: 1, Source: "human"}); err != nil {
		t.Fatal(err)
	}
	// 制造一个源码已删但文档仍残留的 file doc，重建后必须消失。
	if err := store.UpsertDocs([]model.Doc{{Key: "file:gone.go", Kind: "file", Path: "gone.go",
		Title: "gone.go", Body: "stale stale", Tokens: []string{"stale"}}}); err != nil {
		t.Fatal(err)
	}
	if err := os.Remove(filepath.Join(repo, "notes.md")); err != nil {
		t.Fatal(err)
	}
	res, err := Rebuild(store, repo, scanEntries(t, repo))
	if err != nil {
		t.Fatal(err)
	}
	if res.Cleared.Files != 2 || res.Cleared.Docs != 3 {
		t.Fatalf("应清空 2 个文件记录与 3 篇源码文档: %+v", res.Cleared)
	}
	if res.Cleared.GraphNodes == 0 || res.Cleared.GraphEdges == 0 {
		t.Fatalf("应清空旧图谱: %+v", res.Cleared)
	}
	if res.Sync.FilesAdded != 1 || res.Sync.FilesDeleted != 0 || res.Sync.FilesUnchanged != 0 {
		t.Fatalf("重建应按新增全量写入 1 个文件: %+v", res.Sync)
	}
	if res.Sync.DocsUpdated != 1 || res.Sync.GraphFilesAnalyzed != 1 {
		t.Fatalf("重建应重写源码文档并重解析图谱: %+v", res.Sync)
	}
	files, err := store.ListFiles()
	if err != nil || len(files) != 1 || files[0].Path != "main.go" {
		t.Fatalf("files 应只剩 main.go: %v %+v", err, files)
	}
	keys := docKeys(store)
	if _, ok := keys["file:notes.md"]; ok {
		t.Fatalf("已删文件的旧文档应移除: %+v", keys)
	}
	if _, ok := keys["file:gone.go"]; ok {
		t.Fatalf("残留的无主源码文档应清除: %+v", keys)
	}
	if _, ok := keys["file:main.go"]; !ok {
		t.Fatalf("现有源码文档应重建: %+v", keys)
	}
	if _, ok := keys["card:arch"]; !ok {
		t.Fatalf("用户知识文档必须保留: %+v", keys)
	}
	if hits, err := store.SearchDocs([]string{"stale"}, 10); err != nil || len(hits) != 0 {
		t.Fatalf("旧源码文档全文索引应无残留: %v %+v", err, hits)
	}
	if hits, err := store.SearchDocs([]string{"架构"}, 10); err != nil || len(hits) != 1 {
		t.Fatalf("用户知识全文索引应保留: %v %+v", err, hits)
	}
	if meta, ok, err := store.GetDocMeta("card:arch"); err != nil || !ok || meta.Status != model.StatusVerified {
		t.Fatalf("元数据应保留: %v %+v", err, meta)
	}
	if logs, err := store.ListLogs("card:arch", 10); err != nil || len(logs) != 1 {
		t.Fatalf("贡献日志应保留: %v %+v", err, logs)
	}
	nodes := nodeByPath(store, "main.go")
	if !hasSymbol(nodes, "main") || !hasSymbol(nodes, "helper") {
		t.Fatalf("图谱应重建: %+v", nodes)
	}
	all, err := store.ListGraphNodes()
	if err != nil || len(all) != 3 {
		t.Fatalf("图谱节点不应叠加旧数据: %v %+v", err, all)
	}
	edges, err := store.ListGraphEdges()
	if err != nil {
		t.Fatal(err)
	}
	if src, dst := symbolID(nodes, "main"), symbolID(nodes, "helper"); src == "" || dst == "" || !hasEdge(edges, src, dst, "calls") {
		t.Fatalf("重建后应重新解析 calls 边: %+v", edges)
	}
	for _, e := range edges {
		if strings.Contains(e.SourcePath, "gone.go") || strings.Contains(e.Src, "gone.go") {
			t.Fatalf("不应残留旧图谱边: %+v", e)
		}
	}
}

func TestRebuildEmptyRepoClearsEverything(t *testing.T) {
	repo, store := newEnv(t)
	writeSource(t, repo, "a.go", "package main\nfunc a() {}\n")
	if _, err := Sync(store, repo, scanEntries(t, repo)); err != nil {
		t.Fatal(err)
	}
	if err := os.Remove(filepath.Join(repo, "a.go")); err != nil {
		t.Fatal(err)
	}
	res, err := Rebuild(store, repo, scanEntries(t, repo))
	if err != nil {
		t.Fatal(err)
	}
	if res.Cleared.Files != 1 || res.Sync.FilesScanned != 0 {
		t.Fatalf("空仓库重建应清空后无写入: %+v", res)
	}
	if files, _ := store.ListFiles(); len(files) != 0 {
		t.Fatalf("files 应为空: %+v", files)
	}
	if docs, _ := store.ListDocs(); len(docs) != 0 {
		t.Fatalf("docs 应为空: %+v", docs)
	}
	if nodes, _ := store.ListGraphNodes(); len(nodes) != 0 {
		t.Fatalf("图谱应为空: %+v", nodes)
	}
}

func TestRebuildRejectsMissingInput(t *testing.T) {
	if _, err := Rebuild(nil, "/tmp", nil); err == nil {
		t.Fatal("空存储应报错")
	}
	repo, store := newEnv(t)
	if _, err := Rebuild(store, "  ", nil); err == nil {
		t.Fatal("空仓库根应报错")
	}
	if _, err := Rebuild(store, repo, nil); err != nil {
		t.Fatalf("空条目重建不应报错: %v", err)
	}
}
