package graph

import (
	"errors"

	"repo-wiki/internal/model"
	"repo-wiki/internal/storage"
)

// QueryNeighbors 按节点名查询指定层数的相邻节点与边。
func QueryNeighbors(store *storage.Store, name string, depth int) ([]model.GraphNode, []model.GraphEdge, error) {
	if store == nil {
		return nil, nil, errors.New("存储未初始化")
	}
	return store.GraphNeighbors(name, depth)
}

// Stats 返回图谱规模：节点按 kind 细分，边按 rel_type 与 evidence_type 细分。
func Stats(store *storage.Store) (map[string]any, error) {
	if store == nil {
		return nil, errors.New("存储未初始化")
	}
	nodes, err := store.ListGraphNodes()
	if err != nil {
		return nil, err
	}
	edges, err := store.ListGraphEdges()
	if err != nil {
		return nil, err
	}
	byKind := make(map[string]int)
	for _, n := range nodes {
		byKind[n.Kind]++
	}
	byRel := make(map[string]int)
	byEvidence := make(map[string]int)
	for _, e := range edges {
		byRel[e.RelType]++
		byEvidence[e.EvidenceType]++
	}
	return map[string]any{
		"nodes":                  len(nodes),
		"edges":                  len(edges),
		"nodes_by_kind":          byKind,
		"edges_by_rel_type":      byRel,
		"edges_by_evidence_type": byEvidence,
	}, nil
}
