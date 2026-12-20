package incremental

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestSyncDeleteRemovesFileDocsAndGraph(t *testing.T) {
	repo, store := newEnv(t)
	writeSource(t, repo, "calc.go", "package main\nfunc calc() int { return 1 }\n")
	writeSource(t, repo, "keep.go", "package main\nfunc keep() {}\n")
	if _, err := Sync(store, repo, scanEntries(t, repo)); err != nil {
		t.Fatal(err)
	}
	if err := os.Remove(filepath.Join(repo, "calc.go")); err != nil {
		t.Fatal(err)
	}
	res, _ := mustSync(t, store, repo)
	if res.FilesDeleted != 1 || res.FilesChanged != 0 || res.FilesAdded != 0 {
		t.Fatalf("应只记一个删除: %+v", res)
	}
	if res.GraphFilesRemoved != 1 || res.GraphFilesAnalyzed != 0 {
		t.Fatalf("删除不应触发解析: %+v", res)
	}
	files, err := store.ListFiles()
	if err != nil || len(files) != 1 || files[0].Path != "keep.go" {
		t.Fatalf("files 表应删掉 calc.go: %v %+v", err, files)
	}
	keys := docKeys(store)
	if _, ok := keys["file:calc.go"]; ok || keys["file:keep.go"] == "" {
		t.Fatalf("docs 应删掉 calc.go: %+v", keys)
	}
	if n := nodeByPath(store, "calc.go"); len(n) != 0 {
		t.Fatalf("calc.go 的节点应清空: %+v", n)
	}
	allNodes, err := store.ListGraphNodes()
	if err != nil {
		t.Fatal(err)
	}
	if symbolID(allNodes, "calc") != "" || len(allNodes) != 2 {
		t.Fatalf("只应保留 keep.go 的文件与符号节点: %+v", allNodes)
	}
	edges, err := store.ListGraphEdges()
	if err != nil {
		t.Fatal(err)
	}
	for _, e := range edges {
		if e.SourcePath == "calc.go" || strings.Contains(e.Src, "calc.go") || strings.Contains(e.Dst, "calc.go") {
			t.Fatalf("应删除 calc.go 相关边: %+v", e)
		}
	}
}

func TestSyncAddOnlyAnalyzesNewFile(t *testing.T) {
	repo, store := newEnv(t)
	writeSource(t, repo, "base.go", "package main\nfunc base() { helper() }\nfunc helper() {}\n")
	if _, err := Sync(store, repo, scanEntries(t, repo)); err != nil {
		t.Fatal(err)
	}
	writeSource(t, repo, "fresh.go", "package main\nfunc fresh() { helper() }\n")
	res, _ := mustSync(t, store, repo)
	if res.FilesAdded != 1 || res.FilesChanged != 0 || res.FilesUnchanged != 1 {
		t.Fatalf("只应新增一个文件: %+v", res)
	}
	if res.DocsUpdated != 1 || res.GraphFilesAnalyzed != 1 {
		t.Fatalf("文档与图谱只处理新增文件: %+v", res)
	}
	nodes := nodeByPath(store, "fresh.go")
	if !hasSymbol(nodes, "fresh") {
		t.Fatalf("应解析出 fresh 符号: %+v", nodes)
	}
	edges, err := store.ListGraphEdges()
	if err != nil {
		t.Fatal(err)
	}
	base := nodeByPath(store, "base.go")
	helper := symbolID(base, "helper")
	src := symbolID(nodes, "fresh")
	if src == "" || helper == "" || !hasEdge(edges, src, helper, "calls") {
		t.Fatalf("新增文件的跨文件调用应连到未变文件的已有符号: %+v", edges)
	}
}

func TestSyncModifyReconnectsCrossFileCall(t *testing.T) {
	repo, store := newEnv(t)
	writeSource(t, repo, "lib.go", "package main\nfunc helper() {}\n")
	writeSource(t, repo, "main.go", "package main\nfunc main() {}\n")
	if _, err := Sync(store, repo, scanEntries(t, repo)); err != nil {
		t.Fatal(err)
	}
	writeSource(t, repo, "main.go", "package main\nfunc main() { helper() }\n")
	res, _ := mustSync(t, store, repo)
	if res.GraphFilesAnalyzed != 1 || res.GraphFilesSkipped != 0 {
		t.Fatalf("应只解析修改文件: %+v", res)
	}
	nodes := nodeByPath(store, "main.go")
	lib := nodeByPath(store, "lib.go")
	edges, err := store.ListGraphEdges()
	if err != nil {
		t.Fatal(err)
	}
	src, dst := symbolID(nodes, "main"), symbolID(lib, "helper")
	if src == "" || dst == "" || !hasEdge(edges, src, dst, "calls") {
		t.Fatalf("修改文件应复用未变节点建跨文件 calls 边: %+v", edges)
	}
	// 未变 lib.go 的节点不应重复写入。
	allNodes, err := store.ListGraphNodes()
	if err != nil {
		t.Fatal(err)
	}
	count := 0
	for _, n := range allNodes {
		if n.Path == "lib.go" {
			count++
		}
	}
	if count != 2 {
		t.Fatalf("lib.go 应有 file+symbol 两个节点: %+v", allNodes)
	}
}
func TestSyncRenameCountsDeleteAndAdd(t *testing.T) {
	repo, store := newEnv(t)
	writeSource(t, repo, "old.go", "package main\nfunc moved() {}\n")
	if _, err := Sync(store, repo, scanEntries(t, repo)); err != nil {
		t.Fatal(err)
	}
	if err := os.Remove(filepath.Join(repo, "old.go")); err != nil {
		t.Fatal(err)
	}
	writeSource(t, repo, "new.go", "package main\nfunc moved() {}\n")
	res, _ := mustSync(t, store, repo)
	if res.FilesDeleted != 1 || res.FilesAdded != 1 || res.FilesChanged != 0 {
		t.Fatalf("重命名按删除加新增计数: %+v", res)
	}
	if res.GraphFilesRemoved != 1 || res.GraphFilesAnalyzed != 1 {
		t.Fatalf("重命名应清理旧路径并解析新路径: %+v", res)
	}
	if keys := docKeys(store); len(keys) != 1 || keys["file:new.go"] == "" {
		t.Fatalf("文档应只保留新路径: %+v", keys)
	}
	if nodes := nodeByPath(store, "old.go"); len(nodes) != 0 {
		t.Fatalf("旧路径节点应移除: %+v", nodes)
	}
	if nodes := nodeByPath(store, "new.go"); !hasSymbol(nodes, "moved") {
		t.Fatalf("新路径应解析出符号: %+v", nodes)
	}
}
