// cross_project_test 独立验证同名文件、同名函数、同名模块与项目库隔离。
package isolationaccept

import (
	"os"
	"path/filepath"
	"testing"

	"repo-wiki/internal/model"
	"repo-wiki/internal/storage"
)

func TestProjectIDsAndDatabasesIsolated(t *testing.T) {
	dataDir := t.TempDir()
	a := registerProject(t, dataDir, fakeRepo(t, map[string]string{"main.go": "package main\nfunc main() {}\n"}))
	b := registerProject(t, dataDir, fakeRepo(t, map[string]string{"main.go": "package main\nfunc main() {}\n"}))
	if a.id == b.id || a.id == "" || b.id == "" {
		t.Fatalf("两个项目必须有唯一非空 project_id: %q %q", a.id, b.id)
	}
	dbA := filepath.Join(dataDir, "projects", a.id, "project.db")
	dbB := filepath.Join(dataDir, "projects", b.id, "project.db")
	for _, db := range []string{dbA, dbB} {
		if info, err := os.Stat(db); err != nil || info.IsDir() {
			t.Fatalf("每个项目应有独立数据库文件 %s: %v", db, err)
		}
	}
	if dbA == dbB {
		t.Fatal("两个项目不得共享数据库路径")
	}
	if err := a.store.UpsertDocs([]model.Doc{{Key: "card:a", Kind: "card", Path: "a.md", Title: "甲项目", Body: "alpha 专属知识", Tokens: []string{"alpha"}}}); err != nil {
		t.Fatal(err)
	}
	if err := b.store.UpsertDocs([]model.Doc{{Key: "card:b", Kind: "card", Path: "b.md", Title: "乙项目", Body: "beta 专属知识", Tokens: []string{"beta"}}}); err != nil {
		t.Fatal(err)
	}
	if hits := hitKeys(t, a.store, []string{"alpha"}); !contains(hits, "card:a") || contains(hits, "card:b") {
		t.Fatalf("A 项目检索结果异常: %v", hits)
	}
	if hits := hitKeys(t, b.store, []string{"alpha"}); len(hits) != 0 {
		t.Fatalf("B 项目不得检索到 A 项目知识: %v", hits)
	}
	// 工作区与会话记录必须绑定本项目的库，跨项目引用应被拒绝。
	if err := a.store.EnsureWorkspace("w-a", a.repo); err != nil {
		t.Fatal(err)
	}
	if err := a.store.EnsureSession("s-a", "w-a"); err != nil {
		t.Fatal(err)
	}
	if err := b.store.EnsureSession("s-a", "w-a"); err == nil {
		t.Fatal("B 项目不应识别只在 A 项目存在的工作区")
	}
	if err := b.store.EnsureWorkspace("w-b", b.repo); err != nil {
		t.Fatal(err)
	}
	if err := a.store.EnsureSession("s-b", "w-b"); err == nil {
		t.Fatal("A 项目不应识别只在 B 项目存在的工作区")
	}
}

func TestSameFileFunctionAndModuleIsolated(t *testing.T) {
	dataDir := t.TempDir()
	a := registerProject(t, dataDir, fakeRepo(t, map[string]string{
		"shared.go":        "package main\nfunc Shared() string { return \"alpha-only-token\" }\n",
		"module/common.go": "package module\nfunc AlphaFunc() {}\n",
	}))
	b := registerProject(t, dataDir, fakeRepo(t, map[string]string{
		"shared.go":        "package main\nfunc Shared() string { return \"beta-only-token\" }\n",
		"module/common.go": "package module\nfunc BetaFunc() {}\n",
	}))
	syncRepo(t, a)
	syncRepo(t, b)
	// 同名文件：全文检索只能看到本项目文件内容。
	if hits := hitKeys(t, a.store, []string{"alpha"}); !contains(hits, "file:shared.go") {
		t.Fatalf("A 项目应命中本项目 shared.go: %v", hits)
	}
	if hits := hitKeys(t, a.store, []string{"beta"}); len(hits) != 0 {
		t.Fatalf("A 项目不得命中 B 项目独有内容: %v", hits)
	}
	if hits := hitKeys(t, b.store, []string{"alpha"}); len(hits) != 0 {
		t.Fatalf("B 项目不得命中 A 项目文件内容: %v", hits)
	}
	if hits := hitKeys(t, b.store, []string{"beta"}); !contains(hits, "file:shared.go") {
		t.Fatalf("B 项目应命中本项目 shared.go: %v", hits)
	}
	// 同名函数与同名目录：图谱节点按项目库隔离。
	nodesA, err := a.store.ListGraphNodes()
	if err != nil {
		t.Fatal(err)
	}
	namesA := nodeNames(nodesA)
	if !namesA["Shared"] || !namesA["AlphaFunc"] || namesA["BetaFunc"] {
		t.Fatalf("A 项目图谱节点异常: %v", namesA)
	}
	nodesB, err := b.store.ListGraphNodes()
	if err != nil {
		t.Fatal(err)
	}
	namesB := nodeNames(nodesB)
	if !namesB["Shared"] || !namesB["BetaFunc"] || namesB["AlphaFunc"] {
		t.Fatalf("B 项目图谱节点异常: %v", namesB)
	}
	// 同名模块元数据：模块标识相同也必须互不覆盖。
	for _, item := range []struct {
		s     *storage.Store
		title string
	}{{a.store, "甲模块"}, {b.store, "乙模块"}} {
		if err := item.s.UpsertModuleMeta(model.ModuleMeta{ModuleID: "module", Title: item.title, Scope: []string{item.title}, KeyFiles: []string{"module/common.go"}}); err != nil {
			t.Fatal(err)
		}
	}
	metaA, ok, err := a.store.GetModuleMeta("module")
	if err != nil || !ok || metaA.Title != "甲模块" {
		t.Fatalf("A 项目模块元数据被污染: %v %+v", err, metaA)
	}
	metaB, ok, err := b.store.GetModuleMeta("module")
	if err != nil || !ok || metaB.Title != "乙模块" {
		t.Fatalf("B 项目模块元数据被污染: %v %+v", err, metaB)
	}
	// 修改 A 项目同名函数后，B 项目图谱与文档不得变化。
	writeFile(t, a.repo, "shared.go", "package main\nfunc AlphaChanged() string { return \"alpha-new\" }\n")
	syncRepo(t, a)
	nodesBAfter, err := b.store.ListGraphNodes()
	if err != nil {
		t.Fatal(err)
	}
	namesBAfter := nodeNames(nodesBAfter)
	if !namesBAfter["Shared"] || namesBAfter["AlphaChanged"] || namesBAfter["AlphaFunc"] {
		t.Fatalf("A 的变更污染了 B 的图谱: %v", namesBAfter)
	}
	if hits := hitKeys(t, b.store, []string{"beta"}); !contains(hits, "file:shared.go") {
		t.Fatalf("B 项目文档被 A 的变更污染: %v", hits)
	}
}
