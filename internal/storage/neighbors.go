package storage

import (
	"encoding/json"
	"errors"
	"sort"
	"strings"

	"repo-wiki/internal/model"
)

// 每层只查相邻的边，避免每次查询都读取整张图。多条同名定义分别保留。
func (s *Store) GraphNeighbors(name string, depth int) ([]model.GraphNode, []model.GraphEdge, error) {
	if strings.TrimSpace(name) == "" {
		return nil, nil, errors.New("节点名不能为空")
	}
	if depth <= 0 || depth > 5 {
		depth = 2
	}
	rows, err := s.db.Query(`SELECT id FROM graph_nodes WHERE name=? OR id=? ORDER BY id`, name, name)
	if err != nil {
		return nil, nil, err
	}
	var ids []string
	seen := map[string]bool{}
	for rows.Next() {
		var id string
		if err := rows.Scan(&id); err != nil {
			rows.Close()
			return nil, nil, err
		}
		ids = append(ids, id)
		seen[id] = true
	}
	rows.Close()
	if rows.Err() != nil || len(ids) == 0 {
		return nil, nil, rows.Err()
	}
	var edges []model.GraphEdge
	used := map[int64]bool{}
	start := 0
	for hop := 0; hop < depth && start < len(ids); hop++ {
		layer, err := s.layerEdges(ids[start:])
		if err != nil {
			return nil, nil, err
		}
		start = len(ids)
		for _, e := range layer {
			if used[e.ID] {
				continue
			}
			used[e.ID] = true
			edges = append(edges, e)
			for _, id := range []string{e.Src, e.Dst} {
				if !seen[id] {
					seen[id] = true
					ids = append(ids, id)
				}
			}
		}
	}
	sort.Slice(edges, func(i, j int) bool { return edges[i].ID < edges[j].ID })
	nodes, err := s.nodesByID(ids)
	if err != nil || s.filter == nil {
		return nodes, edges, err
	}
	return s.filterGraph(nodes, edges)
}

func (s *Store) layerEdges(ids []string) ([]model.GraphEdge, error) {
	data, _ := json.Marshal(ids)
	rows, err := s.db.Query(`WITH layer AS (SELECT value FROM json_each(?))
        SELECT e.id,e.src,e.dst,e.rel_type,e.source_path,e.start_line,e.end_line,e.evidence_type,e.confidence,e.created_at
        FROM graph_edges e JOIN graph_nodes a ON a.id=e.src JOIN graph_nodes b ON b.id=e.dst
        WHERE e.src IN layer OR e.dst IN layer`, string(data))
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []model.GraphEdge
	for rows.Next() {
		var e model.GraphEdge
		if err := rows.Scan(&e.ID, &e.Src, &e.Dst, &e.RelType, &e.SourcePath, &e.StartLine, &e.EndLine, &e.EvidenceType, &e.Confidence, &e.CreatedAt); err != nil {
			return nil, err
		}
		out = append(out, e)
	}
	return out, rows.Err()
}

func (s *Store) nodesByID(ids []string) ([]model.GraphNode, error) {
	data, _ := json.Marshal(ids)
	rows, err := s.db.Query(`SELECT id,kind,name,path,language,start_line,end_line FROM graph_nodes WHERE id IN (SELECT value FROM json_each(?)) ORDER BY id`, string(data))
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []model.GraphNode
	for rows.Next() {
		var n model.GraphNode
		if err := rows.Scan(&n.ID, &n.Kind, &n.Name, &n.Path, &n.Language, &n.StartLine, &n.EndLine); err != nil {
			return nil, err
		}
		out = append(out, n)
	}
	return out, rows.Err()
}

func (s *Store) filterGraph(nodes []model.GraphNode, edges []model.GraphEdge) ([]model.GraphNode, []model.GraphEdge, error) {
	seen := map[string]bool{}
	ns, es := nodes[:0], edges[:0]
	for _, n := range nodes {
		if s.inScope(n.Path) {
			ns = append(ns, n)
			seen[n.ID] = true
		}
	}
	for _, e := range edges {
		if seen[e.Src] && seen[e.Dst] && s.inScope(e.SourcePath) {
			es = append(es, e)
		}
	}
	return ns, es, nil
}
