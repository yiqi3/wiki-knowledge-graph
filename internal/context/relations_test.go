// relations_test 覆盖上下文关系段接入图谱与无图谱时的如实说明。
package context

import (
	"context"
	"testing"

	"repo-wiki/internal/model"
)

type fakeGraphStore struct{ fakeStore }

func (fakeGraphStore) GraphNeighbors(name string, depth int) ([]model.GraphNode, []model.GraphEdge, error) {
	if name != "main" {
		return nil, nil, nil
	}
	return []model.GraphNode{{ID: "symbol:main.go:main", Kind: "symbol", Name: "main"}},
		[]model.GraphEdge{{ID: 1, Src: "symbol:main.go:main", Dst: "symbol:main.go:helper", RelType: "calls", SourcePath: "main.go", StartLine: 5, EvidenceType: "static_analysis", Confidence: "static"}}, nil
}

func TestBuildIncludesGraphRelations(t *testing.T) {
	store := fakeGraphStore{fakeStore{hits: []model.DocHit{{Key: "file:main.go", Kind: "file", Path: "main.go", Title: "main.go", Snippet: "func main() { helper() }", Score: 1.0}}, files: []model.FileEntry{{Path: "main.go"}}}}
	e := New(store, Options{})
	resp, err := e.Build(context.Background(), Request{Query: "main.go 调用 helper", IncludeRelations: true})
	if err != nil {
		t.Fatal(err)
	}
	if len(resp.Relations.Items) != 1 || resp.Relations.Items[0].Type != "calls" {
		t.Fatalf("应返回图谱中的调用关系: %+v", resp.Relations)
	}
	if resp.Relations.Items[0].Status != "static_analysis/static" {
		t.Fatalf("关系状态应带证据类型与置信状态: %+v", resp.Relations.Items[0])
	}
	if resp.Relations.Note == "" || resp.Relations.Note == "关系图谱尚未接入，本条未启用证据检索，不编造调用关系" {
		t.Fatalf("有图时应给出静态分析说明: %q", resp.Relations.Note)
	}
}

func TestBuildRelationsEmptyWithoutGraph(t *testing.T) {
	store := fakeStore{hits: []model.DocHit{{Key: "file:main.go", Kind: "file", Path: "main.go", Title: "main.go", Snippet: "func main() { helper() }", Score: 1.0}}, files: []model.FileEntry{{Path: "main.go"}}}
	e := New(store, Options{})
	resp, err := e.Build(context.Background(), Request{Query: "main.go 调用 helper", IncludeRelations: true})
	if err != nil {
		t.Fatal(err)
	}
	if len(resp.Relations.Items) != 0 {
		t.Fatalf("无图谱能力时不得编造关系: %+v", resp.Relations.Items)
	}
	if resp.Relations.Note == "" {
		t.Fatal("无图谱时应说明原因")
	}
}
