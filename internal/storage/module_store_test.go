// module_store_test 覆盖模块索引元数据读写。
package storage

import (
	"testing"

	"repo-wiki/internal/model"
)

func TestModuleMetaRoundTrip(t *testing.T) {
	s := newProjectStore(t)
	in := model.ModuleMeta{ModuleID: "core", Title: "核心", Scope: []string{"internal/core/**"}, DirName: "internal/core",
		KeyFiles: []string{"a.go"}, Symbols: []string{"Run"}, DependsOn: []string{"storage"}, Cards: []string{"card:a"}}
	if err := s.UpsertModuleMeta(in); err != nil {
		t.Fatal(err)
	}
	got, ok, err := s.GetModuleMeta("core")
	if err != nil || !ok || got.Title != "核心" || len(got.Scope) != 1 || got.DependsOn[0] != "storage" {
		t.Fatalf("读回模块不对: %v %+v", err, got)
	}
	if got.DependedBy == nil || got.Pages == nil {
		t.Fatalf("空列表应返回空切片: %+v", got)
	}
	list, err := s.ListModuleMetas()
	if err != nil || len(list) != 1 {
		t.Fatalf("列表不对: %v %+v", err, list)
	}
	if err := s.UpsertModuleMeta(model.ModuleMeta{ModuleID: ""}); err == nil {
		t.Fatal("空模块标识必须拒绝")
	}
}
