// graph_store 保存知识图谱的节点与带证据的边。
package storage

import (
	"errors"
	"strings"
	"time"

	"repo-wiki/internal/model"
)

// UpsertGraphNodes 批量写入图谱节点（按 id 覆盖）。
func (s *Store) UpsertGraphNodes(nodes []model.GraphNode) error {
	if len(nodes) == 0 {
		return nil
	}
	tx, err := s.db.Begin()
	if err != nil {
		return err
	}
	defer tx.Rollback()
	stmt, err := tx.Prepare(`INSERT INTO graph_nodes(id, kind, name, path, language, start_line, end_line)
		VALUES(?,?,?,?,?,?,?) ON CONFLICT(id) DO UPDATE SET kind=excluded.kind, name=excluded.name,
		path=excluded.path, language=excluded.language, start_line=excluded.start_line, end_line=excluded.end_line`)
	if err != nil {
		return err
	}
	defer stmt.Close()
	for _, n := range nodes {
		if n.ID == "" || n.Kind == "" || n.Name == "" {
			return errors.New("图谱节点缺少标识、类型或名称")
		}
		if _, err := stmt.Exec(n.ID, n.Kind, n.Name, n.Path, n.Language, n.StartLine, n.EndLine); err != nil {
			return err
		}
	}
	return tx.Commit()
}

// UpsertGraphEdges 追加图谱边（按 src/dst/rel_type/source_path/start_line 去重）。
func (s *Store) UpsertGraphEdges(edges []model.GraphEdge) error {
	if len(edges) == 0 {
		return nil
	}
	tx, err := s.db.Begin()
	if err != nil {
		return err
	}
	defer tx.Rollback()
	for _, e := range edges {
		if e.Src == "" || e.Dst == "" || e.RelType == "" {
			return errors.New("图谱边缺少起点、终点或关系类型")
		}
		if !validEvidenceType(e.EvidenceType) || !validConfidence(e.Confidence) {
			return errors.New("图谱边证据类型或置信状态不合法")
		}
		var exists int
		err := tx.QueryRow(`SELECT COUNT(1) FROM graph_edges WHERE src=? AND dst=? AND rel_type=? AND source_path=? AND start_line=?`,
			e.Src, e.Dst, e.RelType, e.SourcePath, e.StartLine).Scan(&exists)
		if err != nil {
			return err
		}
		if exists > 0 {
			continue
		}
		if _, err := tx.Exec(`INSERT INTO graph_edges(src, dst, rel_type, source_path, start_line, end_line, evidence_type, confidence, created_at)
			VALUES(?,?,?,?,?,?,?,?,?)`, e.Src, e.Dst, e.RelType, e.SourcePath, e.StartLine, e.EndLine,
			e.EvidenceType, e.Confidence, time.Now().UTC().Format(time.RFC3339)); err != nil {
			return err
		}
	}
	return tx.Commit()
}

// ClearGraph 清空图谱节点与边，重扫前调用。
func (s *Store) ClearGraph() error {
	tx, err := s.db.Begin()
	if err != nil {
		return err
	}
	defer tx.Rollback()
	if _, err := tx.Exec(`DELETE FROM graph_edges`); err != nil {
		return err
	}
	if _, err := tx.Exec(`DELETE FROM graph_nodes`); err != nil {
		return err
	}
	return tx.Commit()
}

// ListGraphNodes 返回全部图谱节点。
func (s *Store) ListGraphNodes() ([]model.GraphNode, error) {
	rows, err := s.db.Query(`SELECT id, kind, name, path, language, start_line, end_line FROM graph_nodes ORDER BY id`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := make([]model.GraphNode, 0)
	for rows.Next() {
		var n model.GraphNode
		if err := rows.Scan(&n.ID, &n.Kind, &n.Name, &n.Path, &n.Language, &n.StartLine, &n.EndLine); err != nil {
			return nil, err
		}
		out = append(out, n)
	}
	return out, rows.Err()
}

// ListGraphEdges 返回全部图谱边。
func (s *Store) ListGraphEdges() ([]model.GraphEdge, error) {
	rows, err := s.db.Query(`SELECT id, src, dst, rel_type, source_path, start_line, end_line, evidence_type, confidence, created_at FROM graph_edges ORDER BY id`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := make([]model.GraphEdge, 0)
	for rows.Next() {
		var e model.GraphEdge
		if err := rows.Scan(&e.ID, &e.Src, &e.Dst, &e.RelType, &e.SourcePath, &e.StartLine, &e.EndLine, &e.EvidenceType, &e.Confidence, &e.CreatedAt); err != nil {
			return nil, err
		}
		out = append(out, e)
	}
	return out, rows.Err()
}

// GraphNeighbors 按节点名做双向广度遍历，返回可达节点与边（含起点、层数）。
func (s *Store) GraphNeighbors(name string, depth int) ([]model.GraphNode, []model.GraphEdge, error) {
	if strings.TrimSpace(name) == "" {
		return nil, nil, errors.New("节点名不能为空")
	}
	if depth <= 0 || depth > 5 {
		depth = 2
	}
	nodes, err := s.ListGraphNodes()
	if err != nil {
		return nil, nil, err
	}
	edges, err := s.ListGraphEdges()
	if err != nil {
		return nil, nil, err
	}
	byID := make(map[string]model.GraphNode, len(nodes))
	for _, n := range nodes {
		byID[n.ID] = n
	}
	frontier := make([]string, 0)
	seen := make(map[string]bool)
	for _, n := range nodes {
		if n.Name == name || n.ID == name {
			seen[n.ID] = true
			frontier = append(frontier, n.ID)
		}
	}
	if len(frontier) == 0 {
		return nil, nil, nil
	}
	usedEdges := make(map[int64]bool)
	for hop := 0; hop < depth && len(frontier) > 0; hop++ {
		next := make([]string, 0)
		for _, cur := range frontier {
			for _, e := range edges {
				var other string
				switch {
				case e.Src == cur:
					other = e.Dst
				case e.Dst == cur:
					other = e.Src
				default:
					continue
				}
				if byID[other].ID == "" {
					continue
				}
				if !usedEdges[e.ID] {
					usedEdges[e.ID] = true
				}
				if !seen[other] {
					seen[other] = true
					next = append(next, other)
				}
			}
		}
		frontier = next
	}
	outNodes := make([]model.GraphNode, 0, len(seen))
	for id := range seen {
		if n, ok := byID[id]; ok {
			outNodes = append(outNodes, n)
		}
	}
	outEdges := make([]model.GraphEdge, 0, len(usedEdges))
	for _, e := range edges {
		if usedEdges[e.ID] {
			outEdges = append(outEdges, e)
		}
	}
	return outNodes, outEdges, nil
}

func validEvidenceType(v string) bool {
	switch v {
	case "confirmed", "static_analysis", "doc_claim", "human_record", "inferred":
		return true
	}
	return false
}

func validConfidence(v string) bool {
	switch v {
	case "confirmed", "static", "unconfirmed":
		return true
	}
	return false
}
