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
	return s.walkGraph(name, depth, "", nil)
}

type CallGraph struct {
	Files   []FileImpact      `json:"files"`
	Summary GraphSummary      `json:"summary"`
	Nodes   []model.GraphNode `json:"nodes,omitempty"`
	Edges   []model.GraphEdge `json:"edges,omitempty"`
	Hops    map[string]int    `json:"hops,omitempty"`
}

// GraphSummary 是默认精简输出里的命中计数，完整 nodes/edges/hops 仅在显式 full 时返回。
type GraphSummary struct {
	Nodes    int `json:"nodes"`
	Edges    int `json:"edges"`
	Files    int `json:"files"`
	Direct   int `json:"direct"`
	Indirect int `json:"indirect"`
}

// FileImpact 按文件汇总调用链命中，区分直接调用方与多跳间接节点，避免整图噪音淹没改动清单。
type FileImpact struct {
	Path     string `json:"path"`
	Direct   int    `json:"direct"`
	Indirect int    `json:"indirect"`
}

// 同名根保留各自的节点 ID，跳数取距离最近的根，环路不重复入队。
func (s *Store) Calls(name, mode string, depth int, full bool) (CallGraph, error) {
	var g CallGraph
	if mode != "impact" && mode != "deps" || s.filter != nil {
		return g, errors.New("不支持的调用查询范围或方向")
	}
	hops := map[string]int{}
	nodes, edges, err := s.walkGraph(name, depth, mode, hops)
	if err != nil {
		return g, err
	}
	g.Files = summarizeImpacts(nodes, hops)
	g.Summary = summarizeGraph(nodes, edges, g.Files)
	if full {
		g.Nodes, g.Edges, g.Hops = nodes, edges, hops
	}
	return g, nil
}

func summarizeGraph(nodes []model.GraphNode, edges []model.GraphEdge, files []FileImpact) GraphSummary {
	summary := GraphSummary{Nodes: len(nodes), Edges: len(edges), Files: len(files)}
	for _, f := range files {
		summary.Direct += f.Direct
		summary.Indirect += f.Indirect
	}
	return summary
}

// summarizeImpacts 只统计一跳及以上的节点，根节点自身不算受影响位置；按路径排序保证输出稳定。
func summarizeImpacts(nodes []model.GraphNode, hops map[string]int) []FileImpact {
	byPath := map[string]*FileImpact{}
	for _, n := range nodes {
		hop, ok := hops[n.ID]
		if !ok || hop == 0 {
			continue
		}
		item := byPath[n.Path]
		if item == nil {
			item = &FileImpact{Path: n.Path}
			byPath[n.Path] = item
		}
		if hop == 1 {
			item.Direct++
		} else {
			item.Indirect++
		}
	}
	out := make([]FileImpact, 0, len(byPath))
	for _, item := range byPath {
		out = append(out, *item)
	}
	sort.Slice(out, func(i, j int) bool {
		if out[i].Direct != out[j].Direct {
			return out[i].Direct > out[j].Direct
		}
		return out[i].Path < out[j].Path
	})
	return out
}

func (s *Store) walkGraph(name string, depth int, mode string, hops map[string]int) ([]model.GraphNode, []model.GraphEdge, error) {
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
		if hops != nil {
			hops[id] = 0
		}
	}
	rows.Close()
	if rows.Err() != nil || len(ids) == 0 {
		return nil, nil, rows.Err()
	}
	var edges []model.GraphEdge
	used := map[int64]bool{}
	start := 0
	for hop := 0; hop < depth && start < len(ids); hop++ {
		layer, err := s.layerEdges(ids[start:], mode)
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
					if hops != nil {
						hops[id] = hop + 1
					}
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

func (s *Store) layerEdges(ids []string, mode string) ([]model.GraphEdge, error) {
	where := "e.src IN layer OR e.dst IN layer"
	if mode != "" {
		where = "e.src IN layer"
		if mode == "impact" {
			where = "e.dst IN layer"
		}
		where += " AND e.rel_type='calls' AND e.evidence_type='static_analysis' AND e.confidence='static'"
	}
	data, _ := json.Marshal(ids)
	rows, err := s.db.Query(`WITH layer AS (SELECT value FROM json_each(?))
        SELECT e.id,e.src,e.dst,e.rel_type,e.source_path,e.start_line,e.end_line,e.evidence_type,e.confidence,e.created_at,e.call_mode
        FROM graph_edges e JOIN graph_nodes a ON a.id=e.src JOIN graph_nodes b ON b.id=e.dst
        WHERE `+where, string(data))
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []model.GraphEdge
	for rows.Next() {
		var e model.GraphEdge
		if err := rows.Scan(&e.ID, &e.Src, &e.Dst, &e.RelType, &e.SourcePath, &e.StartLine, &e.EndLine, &e.EvidenceType, &e.Confidence, &e.CreatedAt, &e.CallMode); err != nil {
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
