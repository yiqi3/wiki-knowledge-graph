package storage

import (
	"fmt"
	"repo-wiki/internal/model"
	"testing"
)

func TestScopeBeforeLimitAndBoundaries(t *testing.T) {
	s := newProjectStore(t)
	var docs []model.Doc
	for i := 0; i < 40; i++ {
		p := fmt.Sprintf("a/f%d.go", i)
		docs = append(docs, model.Doc{Key: "file:" + p, Kind: "file", Path: p, Body: "same same same"})
	}
	for _, p := range []string{"zed/doc.md", "zed/src/target.Go", "zed-extra/target.go"} {
		docs = append(docs, model.Doc{Key: "file:" + p, Kind: "file", Path: p, Body: "same"})
	}
	if err := s.UpsertDocs(docs); err != nil {
		t.Fatal(err)
	}
	if err := s.UpsertModuleMeta(model.ModuleMeta{ModuleID: "core", Scope: []string{"zed/**"}}); err != nil {
		t.Fatal(err)
	}
	for _, scope := range []string{"path:zed,ext:go,kind:file", "module:core,ext:.Go", "zed/src", "zed\\src"} {
		view, err := s.ForScope(scope)
		if err != nil {
			t.Fatal(err)
		}
		hits, err := view.SearchDocs([]string{"same"}, 1)
		if err != nil || len(hits) != 1 || hits[0].Path != "zed/src/target.Go" {
			t.Fatalf("%s %v %+v", scope, err, hits)
		}
	}
	for _, bad := range []string{"../other", "C:/private", "/root", "kind:file,kind:card", "ext:", "lang:go"} {
		if _, err := s.ForScope(bad); err == nil {
			t.Fatalf("未拒绝 %s", bad)
		}
	}
	if all, err := s.SearchDocs([]string{"same"}, 90); err != nil || len(all) != 43 {
		t.Fatal("请求范围污染了共享存储")
	}
}
