package cmd

import (
	"io"
	"repo-wiki/internal/model"
	"repo-wiki/internal/storage"
	"strings"
	"testing"
)

func TestWikiKeepsCallMode(t *testing.T) {
	g := storage.CallGraph{Nodes: []model.GraphNode{{ID: "a"}, {ID: "b"}}, Edges: []model.GraphEdge{{Src: "a", Dst: "b", CallMode: "closure"}, {Src: "b", Dst: "a"}}}
	var b strings.Builder
	if err := writeWiki(t.Context(), g, "deps", false, &b, io.Discard); err != nil {
		t.Fatal(err)
	}
	for _, want := range []string{"E1 · N1（闭包内） → N2", "N1 -->|闭包内| N2", "E2 · N2 → N1", "N2 --> N1"} {
		if !strings.Contains(b.String(), want) {
			t.Fatal(b.String())
		}
	}
}
