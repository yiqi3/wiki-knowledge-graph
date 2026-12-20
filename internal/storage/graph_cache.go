// 图谱更新时同时清理节点、关系与调用点。
package storage

import (
	"database/sql"
	"strings"
)

// DeleteGraphByPaths 删除指定源码路径的节点及其相关边，供增量索引清理旧版本与已删文件。
// 边按来源路径或端点命中这些节点删除，避免留下指向已删节点的悬挂边。
func (s *Store) DeleteGraphByPaths(paths []string) error {
	cleaned := make([]string, 0, len(paths))
	seen := make(map[string]bool, len(paths))
	for _, p := range paths {
		p = strings.TrimSpace(p)
		if p == "" || seen[p] {
			continue
		}
		seen[p] = true
		cleaned = append(cleaned, p)
	}
	if len(cleaned) == 0 {
		return nil
	}
	return s.write(func(tx *sql.Tx) error {
		// 同一批路径用于三个条件，分批绑定以免大仓库超过 SQLite 参数数量限制。
		for len(cleaned) > 0 {
			size := min(len(cleaned), 300)
			if err := deleteGraphBatch(tx, cleaned[:size]); err != nil {
				return err
			}
			cleaned = cleaned[size:]
		}
		return nil
	})
}

func deleteGraphBatch(tx *sql.Tx, cleaned []string) error {
	marks := make([]string, len(cleaned))
	args := make([]any, len(cleaned))
	for i, p := range cleaned {
		marks[i] = "?"
		args[i] = p
	}
	in := "(" + strings.Join(marks, ",") + ")"
	// 子查询先按路径圈定待删节点，再删两端任一命中这些节点的边。
	edgeSQL := "DELETE FROM graph_edges WHERE source_path IN " + in +
		" OR src IN (SELECT id FROM graph_nodes WHERE path IN " + in + ")" +
		" OR dst IN (SELECT id FROM graph_nodes WHERE path IN " + in + ")"
	edgeArgs := make([]any, 0, len(args)*3)
	edgeArgs = append(edgeArgs, args...)
	edgeArgs = append(edgeArgs, args...)
	edgeArgs = append(edgeArgs, args...)
	if _, err := tx.Exec(edgeSQL, edgeArgs...); err != nil {
		return err
	}
	if _, err := tx.Exec("DELETE FROM graph_nodes WHERE path IN "+in, args...); err != nil {
		return err
	}
	return nil
}

func (s *Store) GraphCounts() (int, int, error) {
	var nodes, edges int
	err := s.db.QueryRow(`SELECT (SELECT count(*) FROM graph_nodes),(SELECT count(*) FROM graph_edges)`).Scan(&nodes, &edges)
	return nodes, edges, err
}
