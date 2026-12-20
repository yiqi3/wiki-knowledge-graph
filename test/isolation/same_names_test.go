// same_names_test 验证两个仓库同名文件、同名函数互不串库。
package isolation

import (
	"strings"
	"testing"

	"repo-wiki/internal/graph"
	"repo-wiki/internal/storage"
)

const (
	alphaSrc = "package main\n\n// alphaonly 甲仓库独有\nfunc SharedFunc() string { return \"alphaonly\" }\n\nfunc main() { _ = SharedFunc() }\n"
	betaSrc  = "package main\n\n// betaonly 乙仓库独有\nfunc SharedFunc() string { return \"betaonly\" }\n\nfunc main() { _ = SharedFunc() }\n"
)

func twoSameNameProjects(t *testing.T) (storage.Project, storage.Project, *storage.Store, *storage.Store) {
	t.Helper()
	f := newFixture(t)
	repoA := newRepoDir(t, "repo-a")
	repoB := newRepoDir(t, "repo-b")
	writeFile(t, repoA, "src/shared.go", alphaSrc)
	writeFile(t, repoB, "src/shared.go", betaSrc)
	a := f.register(repoA)
	b := f.register(repoB)
	sa := f.openStore(a.ProjectID)
	sb := f.openStore(b.ProjectID)
	scanProject(t, sa, repoA)
	scanProject(t, sb, repoB)
	return a, b, sa, sb
}

func TestSameFileNameIsolated(t *testing.T) {
	_, _, sa, sb := twoSameNameProjects(t)
	docsA := docBodies(t, sa)
	docsB := docBodies(t, sb)
	bodyA, okA := docsA["file:src/shared.go"]
	bodyB, okB := docsB["file:src/shared.go"]
	if !okA || !okB {
		t.Fatalf("两边都应建立同名文件文档: A=%v B=%v", docsA, docsB)
	}
	if !strings.Contains(bodyA, "alphaonly") || strings.Contains(bodyA, "betaonly") {
		t.Fatalf("A 项目同名文件正文被污染: %s", bodyA)
	}
	if !strings.Contains(bodyB, "betaonly") || strings.Contains(bodyB, "alphaonly") {
		t.Fatalf("B 项目同名文件正文被污染: %s", bodyB)
	}
	if hits := hitKeys(t, sa, []string{"betaonly"}); len(hits) != 0 {
		t.Fatalf("A 项目不应检索到 B 项目同名文件内容: %v", hits)
	}
	if hits := hitKeys(t, sb, []string{"alphaonly"}); len(hits) != 0 {
		t.Fatalf("B 项目不应检索到 A 项目同名文件内容: %v", hits)
	}
	if hits := hitKeys(t, sa, []string{"alphaonly"}); !contains(hits, "file:src/shared.go") {
		t.Fatalf("A 项目应检索到自己的同名文件: %v", hits)
	}
	filesA, err := sa.ListFiles()
	if err != nil {
		t.Fatal(err)
	}
	filesB, err := sb.ListFiles()
	if err != nil {
		t.Fatal(err)
	}
	if len(filesA) != 1 || len(filesB) != 1 {
		t.Fatalf("每个项目只应记录自己的文件: A=%d B=%d", len(filesA), len(filesB))
	}
}

func TestSameFunctionNameIsolated(t *testing.T) {
	f := newFixture(t)
	repoA := newRepoDir(t, "repo-a")
	repoB := newRepoDir(t, "repo-b")
	writeFile(t, repoA, "src/shared.go", alphaSrc)
	writeFile(t, repoB, "src/shared.go", betaSrc)
	a := f.register(repoA)
	b := f.register(repoB)
	sa := f.openStore(a.ProjectID)
	sb := f.openStore(b.ProjectID)
	scanProject(t, sa, repoA)
	scanProject(t, sb, repoB)
	for name, s := range map[string]*storage.Store{"A": sa, "B": sb} {
		nodes, edges, err := graph.QueryNeighbors(s, "SharedFunc", 1)
		if err != nil {
			t.Fatal(err)
		}
		if len(nodes) == 0 || !nodeNames(nodes)["SharedFunc"] {
			t.Fatalf("%s 项目图谱缺少同名函数节点: %+v", name, nodes)
		}
		if len(edges) == 0 {
			t.Fatalf("%s 项目应建立 main 到 SharedFunc 的调用边", name)
		}
	}
	// 只在 A 项目重命名同名函数，B 项目图谱与文档不得受影响。
	writeFile(t, repoA, "src/shared.go", "package main\n\n// alphaonly 甲仓库独有\nfunc AlphaOnlyFunc() string { return \"alphaonly\" }\n\nfunc main() { _ = AlphaOnlyFunc() }\n")
	scanProject(t, sa, repoA)
	namesA := graphNames(t, sa)
	namesB := graphNames(t, sb)
	if !namesA["AlphaOnlyFunc"] || namesA["SharedFunc"] {
		t.Fatalf("A 项目图谱未按自己的变更更新: %v", namesA)
	}
	if !namesB["SharedFunc"] || namesB["AlphaOnlyFunc"] {
		t.Fatalf("A 项目的函数重命名污染了 B 项目图谱: %v", namesB)
	}
}
