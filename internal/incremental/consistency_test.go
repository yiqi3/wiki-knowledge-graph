package incremental

import (
	"database/sql"
	"os"
	"path/filepath"
	"testing"
)

func TestSyncUnchangedCaller(t *testing.T) {
	repo, store := newEnv(t)
	writeSource(t, repo, "caller.go", "package p\nfunc run(){ helper() }")
	mustSync(t, store, repo)
	for _, body := range []string{"func helper() {}", "\nfunc helper() {}", "func renamed() {}", "func helper() {}"} {
		writeSource(t, repo, "lib.go", "package p\n"+body)
		result, _ := mustSync(t, store, repo)
		if result.GraphFilesAnalyzed != 1 {
			t.Fatalf("只能解析变更文件: %+v", result)
		}
		edges, err := store.ListGraphEdges()
		if err != nil {
			t.Fatal(err)
		}
		src := symbolID(nodeByPath(store, "caller.go"), "run")
		dst := symbolID(nodeByPath(store, "lib.go"), "helper")
		count := 0
		for _, edge := range edges {
			if edge.RelType == "calls" {
				count++
				if edge.Src != src || edge.Dst != dst || edge.StartLine != 2 || edge.Confidence != "static" {
					t.Fatalf("错误调用证据: %+v", edge)
				}
			}
		}
		if (dst != "" && count != 1) || (dst == "" && count != 0) {
			t.Fatalf("变更 %q 后调用边数量错误: %d", body, count)
		}
	}
}

func TestAtomicIndexRetry(t *testing.T) {
	repo, store, path, _, _ := newEnvWithDB(t)
	writeSource(t, repo, "main.go", "package p\nfunc Previous() {}")
	mustSync(t, store, repo)
	db, err := sql.Open("sqlite", path)
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	if _, err = db.Exec("CREATE TRIGGER reject_node BEFORE INSERT ON graph_nodes BEGIN SELECT RAISE(ABORT,'stop'); END"); err != nil {
		t.Fatal(err)
	}
	writeSource(t, repo, "main.go", "package p\nfunc Next() {}")
	entries := scanEntries(t, repo)
	for _, full := range []bool{false, true} {
		if full {
			_, err = Rebuild(store, repo, entries)
		} else {
			_, err = Sync(store, repo, entries)
		}
		if err == nil {
			t.Fatal("图谱写入故障必须上报")
		}
		hits, err := store.SearchDocs([]string{"Previous"}, 5)
		if err != nil || len(hits) != 1 || !hasSymbol(nodeByPath(store, "main.go"), "Previous") {
			t.Fatalf("失败后应保留旧文档、全文索引和图谱: %v %+v", err, hits)
		}
	}
	if _, err = db.Exec("DROP TRIGGER reject_node"); err != nil {
		t.Fatal(err)
	}
	res, _ := mustSync(t, store, repo)
	if res.FilesChanged != 1 || !hasSymbol(nodeByPath(store, "main.go"), "Next") {
		t.Fatalf("失败后重试不应跳过变化文件: %+v", res)
	}
}

func TestLocalCallsTakePriority(t *testing.T) {
	repo, store := newEnv(t)
	writeSource(t, repo, "a.go", "package p\nfunc run(){ helper() }\nfunc helper(){}")
	mustSync(t, store, repo)
	writeSource(t, repo, "b.go", "package p\nfunc helper(){}")
	mustSync(t, store, repo)
	edges, err := store.ListGraphEdges()
	if err != nil {
		t.Fatal(err)
	}
	for _, e := range edges {
		if e.RelType == "calls" && e.Dst != symbolID(nodeByPath(store, "a.go"), "helper") {
			t.Fatalf("本地定义优先: %+v", e)
		}
	}
	if err := os.Remove(filepath.Join(repo, "a.go")); err != nil {
		t.Fatal(err)
	}
	mustSync(t, store, repo)
	writeSource(t, repo, "b.go", "package p\n\nfunc helper(){}")
	mustSync(t, store, repo)
	edges, err = store.ListGraphEdges()
	if err != nil || len(edges) != 1 || edges[0].RelType != "defines" {
		t.Fatalf("删除调用方后不应恢复旧边: %v %+v", err, edges)
	}
}
