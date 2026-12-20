package incremental

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestSyncFirstRunIndexesAll(t *testing.T) {
	repo, store := newEnv(t)
	writeSource(t, repo, "main.go", "package main\nfunc main() { helper() }\nfunc helper() {}\n")
	writeSource(t, repo, "notes.md", "# 说明\n原文内容\n")
	res, entries := mustSync(t, store, repo)
	if res.FilesScanned != 2 || res.FilesAdded != 2 || res.FilesChanged != 0 {
		t.Fatalf("首次同步应全部新增: %+v", res)
	}
	if res.FilesUnchanged != 0 || res.FilesDeleted != 0 {
		t.Fatalf("首次同步不应有未变或删除: %+v", res)
	}
	if res.DocsUpdated != 2 || res.GraphFilesAnalyzed != 1 {
		t.Fatalf("文档应 2 篇，图谱只解析 Go 文件: %+v", res)
	}
	files, err := store.ListFiles()
	if err != nil || len(files) != len(entries) {
		t.Fatalf("文件记录数不对: %v %d", err, len(files))
	}
	keys := docKeys(store)
	if len(keys) != 2 || keys["file:main.go"] == "" || keys["file:notes.md"] == "" {
		t.Fatalf("应写入两个文件文档: %+v", keys)
	}
	nodes := nodeByPath(store, "main.go")
	if !hasSymbol(nodes, "main") || !hasSymbol(nodes, "helper") {
		t.Fatalf("应解析出 main/helper 符号: %+v", nodes)
	}
}

func TestSyncNoChangeSkipsEverything(t *testing.T) {
	repo, store := newEnv(t)
	writeSource(t, repo, "main.go", "package main\nfunc main() { helper() }\nfunc helper() {}\n")
	first, entries := mustSync(t, store, repo)
	if first.FilesAdded != 1 || first.DocsUpdated != 1 {
		t.Fatalf("首次同步结果不对: %+v", first)
	}
	// 移走磁盘文件后仍用旧条目同步：若实现重读或重解析会失败或计数非零。
	if err := os.Remove(filepath.Join(repo, "main.go")); err != nil {
		t.Fatal(err)
	}
	res, err := Sync(store, repo, entries)
	if err != nil {
		t.Fatalf("无变化同步不应读盘: %v", err)
	}
	if res.FilesChanged != 0 || res.FilesAdded != 0 || res.FilesDeleted != 0 {
		t.Fatalf("无变化时不应有变更计数: %+v", res)
	}
	if res.FilesUnchanged != 1 || res.FilesScanned != 1 {
		t.Fatalf("无变化应记为未变: %+v", res)
	}
	if res.DocsUpdated != 0 || res.GraphFilesAnalyzed != 0 {
		t.Fatalf("无变化时不得重建文档或重解析图谱: %+v", res)
	}
}

func TestSyncModifyFileOnlyReanalyzesIt(t *testing.T) {
	repo, store := newEnv(t)
	writeSource(t, repo, "main.go", "package main\nfunc main() { helper() }\nfunc helper() {}\n")
	writeSource(t, repo, "other.go", "package main\nfunc other() {}\n")
	if _, err := Sync(store, repo, scanEntries(t, repo)); err != nil {
		t.Fatal(err)
	}
	writeSource(t, repo, "main.go", "package main\nfunc reset() { helper() }\nfunc helper() {}\n")
	res, _ := mustSync(t, store, repo)
	if res.FilesChanged != 1 || res.FilesAdded != 0 || res.FilesUnchanged != 1 {
		t.Fatalf("只应重解析一个修改文件: %+v", res)
	}
	if res.DocsUpdated != 1 || res.GraphFilesAnalyzed != 1 {
		t.Fatalf("文档与图谱都只应处理修改文件: %+v", res)
	}
	nodes := nodeByPath(store, "main.go")
	if hasSymbol(nodes, "main") || !hasSymbol(nodes, "reset") {
		t.Fatalf("旧符号应移除、新符号应出现: %+v", nodes)
	}
	// 每个 Go 文件 1 个 file 节点加符号节点：main.go 3 个、other.go 2 个。
	allNodes, err := store.ListGraphNodes()
	if err != nil {
		t.Fatal(err)
	}
	if len(allNodes) != 5 {
		t.Fatalf("图谱节点不应重复叠加，应为 5 个: %+v", allNodes)
	}
	edges, err := store.ListGraphEdges()
	if err != nil {
		t.Fatal(err)
	}
	src, dst := symbolID(nodes, "reset"), symbolID(nodes, "helper")
	if src == "" || dst == "" || !hasEdge(edges, src, dst, "calls") {
		t.Fatalf("修改后应重建 calls 边: %+v", edges)
	}
	if symbolID(allNodes, "main") != "" {
		t.Fatalf("旧版本 main 节点残留: %+v", allNodes)
	}
	keys := docKeys(store)
	if len(keys) != 2 {
		t.Fatalf("文档数应保持两个: %+v", keys)
	}
	if !strings.Contains(keys["file:main.go"], "reset") || !strings.Contains(keys["file:other.go"], "other") {
		t.Fatalf("文档正文更新或保留不对: %+v", keys)
	}
}
