package graph

import (
	"context"
	"crypto/sha256"
	"errors"
	"testing"

	"repo-wiki/internal/model"
)

func TestCacheReuseAndWorkspaceBoundary(t *testing.T) {
	root, store := newGraphRepo(t)
	src := "package sample\nfunc First(){}\n"
	writeRepoFile(t, root, "old.go", src)
	check := func(name string, hits int, remove ...string) {
		t.Helper()
		r, err := IncrementalIndex(store, root, []model.FileEntry{{Path: name, Language: "go"}}, remove)
		if err != nil || r.ASTHits != hits || r.FilesAnalyzed != 1 {
			t.Fatalf("%s %+v %v", name, r, err)
		}
	}
	check("old.go", 0)
	writeRepoFile(t, root, "new.go", src)
	check("new.go", 1, "old.go")
	nodes, err := store.ListGraphNodes()
	if err != nil || len(nodes) != 2 {
		t.Fatal(nodes, err)
	}
	for _, n := range nodes {
		if n.Path != "new.go" {
			t.Fatal(n)
		}
	}
	writeRepoFile(t, root, "new.go", "package sample\nfunc Next(){}\n")
	check("new.go", 0)
	root2, s2 := newGraphRepo(t)
	writeRepoFile(t, root2, "new.go", src)
	r, err := IncrementalIndex(s2, root2, []model.FileEntry{{Path: "new.go", Language: "go"}}, nil)
	if err != nil || r.ASTHits != 0 {
		t.Fatal(r, err)
	}
}

func TestASTEvictionKeepsActiveClone(t *testing.T) {
	a := NewAnalyzer()
	defer a.Close()
	a.cache, a.ctx = newTreeCache(1, 1000), context.Background()
	src := []byte("package demo")
	tree, err := a.cachedParse("go", src)
	if err != nil {
		t.Fatal(err)
	}
	tree.Close()
	k := treeKey{"", "go", sha256.Sum256(src)}
	clone := a.cache.get(k)
	if clone == nil {
		t.Fatal("缺少语法树")
	}
	defer clone.Close()
	other, err := a.cachedParse("go", []byte("package other"))
	if err != nil {
		t.Fatal(err)
	}
	other.Close()
	if a.cache.get(k) != nil || clone.RootNode().HasError() {
		t.Fatal("淘汰时释放了使用中的副本")
	}
	a.cache.maxEntries = 0
	a.cache.put(k, clone)
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	a.ctx = ctx
	if _, err := a.cachedParse("go", src); !errors.Is(err, context.Canceled) {
		t.Fatal(err)
	}
}
