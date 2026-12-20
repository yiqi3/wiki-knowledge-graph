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
		g, err := s.Calls(tc.root, tc.mode, 3)
		if err != nil || len(g.Nodes) != tc.nodes || len(g.Edges) != tc.edges || len(g.Hops) != tc.nodes {
			t.Fatalf("%+v: %+v %v", tc, g, err)
		}
	}
	for depth := 1; depth <= 3; depth++ {
		ns, es, err := s.GraphNeighbors("funca", depth)
		if err != nil || len(ns) != depth+1 || len(es) != depth {
			t.Fatalf("%d: %v %+v %+v", depth, err, ns, es)
		}
	}
}
