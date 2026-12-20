// graph_cache 提供增量索引所需的图谱清理辅助，不改动全量建图路径。
package storage

import "strings"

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
	tx, err := s.db.Begin()
	if err != nil {
		return err
	}
	defer tx.Rollback()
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
	return tx.Commit()
}
