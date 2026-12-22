package storage

import (
	"repo-wiki/internal/model"
	"testing"
)

func TestIndexedNeighborsRespectDepthAndMissingEndpoints(t *testing.T) {
	s := newProjectStore(t)
	var nodes []model.GraphNode
	for _, id := range []string{"a", "b", "c", "d"} {
		nodes = append(nodes, model.GraphNode{ID: id, Kind: "symbol", Name: "func" + id, Path: id + ".go"})
	}
	if err := s.UpsertGraphNodes(nodes); err != nil {
		t.Fatal(err)
	}
	var edges []model.GraphEdge
	for _, pair := range []string{"ab", "cb", "cd", "az"} {
		edges = append(edges, model.GraphEdge{Src: pair[:1], Dst: pair[1:], RelType: "calls", SourcePath: pair[:1] + ".go", EvidenceType: "static_analysis", Confidence: "static"})
	}
	if err := s.UpsertGraphEdges(edges); err != nil {
		t.Fatal(err)
	}
	for _, tc := range []struct {
		root, mode   string
		nodes, edges int
	}{
		{"funca", "deps", 2, 1}, {"b", "impact", 3, 2}, {"b", "deps", 1, 0}, {"c", "impact", 1, 0},
	} {
		g, err := s.Calls(tc.root, tc.mode, 3, true)
		if err != nil || len(g.Nodes) != tc.nodes || len(g.Edges) != tc.edges || len(g.Hops) != tc.nodes || g.Summary.Nodes != tc.nodes || g.Summary.Edges != tc.edges {
			t.Fatalf("%+v: %+v %v", tc, g, err)
		}
		compact, err := s.Calls(tc.root, tc.mode, 3, false)
		if err != nil || len(compact.Nodes) != 0 || len(compact.Edges) != 0 || len(compact.Hops) != 0 || compact.Summary.Nodes != tc.nodes || compact.Summary.Edges != tc.edges {
			t.Fatalf("精简输出不对 %+v: %+v %v", tc, compact, err)
		}
	}
	for depth := 1; depth <= 3; depth++ {
		ns, es, err := s.GraphNeighbors("funca", depth)
		if err != nil || len(ns) != depth+1 || len(es) != depth {
			t.Fatalf("%d: %v %+v %+v", depth, err, ns, es)
		}
	}
}

// TestCallsSummarizeDirectAndIndirect 验证按文件汇总直接调用方与多跳节点，供改动前快速筛选影响面。
func TestCallsSummarizeDirectAndIndirect(t *testing.T) {
	s := newProjectStore(t)
	var nodes []model.GraphNode
	for _, id := range []string{"root", "mid", "leaf"} {
		nodes = append(nodes, model.GraphNode{ID: id, Kind: "symbol", Name: id, Path: id + ".go"})
	}
	if err := s.UpsertGraphNodes(nodes); err != nil {
		t.Fatal(err)
	}
	edges := []model.GraphEdge{
		{Src: "mid", Dst: "root", RelType: "calls", SourcePath: "mid.go", EvidenceType: "static_analysis", Confidence: "static"},
		{Src: "mid", Dst: "root", RelType: "calls", SourcePath: "mid.go", EvidenceType: "static_analysis", Confidence: "static"},
		{Src: "leaf", Dst: "mid", RelType: "calls", SourcePath: "leaf.go", EvidenceType: "static_analysis", Confidence: "static"},
	}
	if err := s.UpsertGraphEdges(edges); err != nil {
		t.Fatal(err)
	}
	g, err := s.Calls("root", "impact", 2, true)
	if err != nil {
		t.Fatal(err)
	}
	if len(g.Files) != 2 || g.Files[0].Path != "mid.go" || g.Files[0].Direct != 1 || g.Files[0].Indirect != 0 {
		t.Fatalf("直接调用文件汇总不对: %+v", g.Files)
	}
	if g.Files[1].Path != "leaf.go" || g.Files[1].Direct != 0 || g.Files[1].Indirect != 1 {
		t.Fatalf("间接调用文件汇总不对: %+v", g.Files)
	}
	if _, err := s.Calls("root", "bogus", 2, true); err == nil {
		t.Fatal("非法方向应报错")
	}
}
