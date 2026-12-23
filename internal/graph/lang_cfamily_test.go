package graph

import (
	"testing"

	"repo-wiki/internal/model"
)

// assertCFamilyCallEdge 断言存在指定调用方符号到被调符号的调用边。
func assertCFamilyCallEdge(t *testing.T, nodes []model.GraphNode, calls []model.GraphEdge, from, to string) {
	t.Helper()
	for _, e := range calls {
		if findNode(nodes, e.Src).Name == from && findNode(nodes, e.Dst).Name == to {
			return
		}
	}
	t.Fatalf("缺少调用边 %s -> %s: %+v", from, to, calls)
}
