// source_data 提供全量重建前的源码派生数据清理，保留用户知识及其元数据。
package storage

import "database/sql"

// ClearCounts 记录一次源码派生数据清理删除的行数。
type ClearCounts struct {
	Files      int `json:"files"`
	Docs       int `json:"docs"`
	GraphNodes int `json:"graph_nodes"`
	GraphEdges int `json:"graph_edges"`
}

// ClearSourceData 清空 files、kind='file' 的 docs 与全文索引、图谱节点与边。
// 卡片/页面/记忆文档、doc_meta、doc_versions、knowledge_log 与冲突记录均保留。
func (s *Store) ClearSourceData() (ClearCounts, error) {
	var counts ClearCounts
	tx, err := s.db.Begin()
	if err != nil {
		return counts, err
	}
	defer tx.Rollback()
	// 按“不属于用户知识文档”清理全文索引，连同无主 FTS 行一并清掉。
	if _, err := tx.Exec(`DELETE FROM docs_fts WHERE key NOT IN (SELECT key FROM docs WHERE kind <> 'file')`); err != nil {
		return counts, err
	}
	if counts.Docs, err = countAffected(tx.Exec(`DELETE FROM docs WHERE kind = 'file'`)); err != nil {
		return counts, err
	}
	if counts.Files, err = countAffected(tx.Exec(`DELETE FROM files`)); err != nil {
		return counts, err
	}
	if counts.GraphEdges, err = countAffected(tx.Exec(`DELETE FROM graph_edges`)); err != nil {
		return counts, err
	}
	if counts.GraphNodes, err = countAffected(tx.Exec(`DELETE FROM graph_nodes`)); err != nil {
		return counts, err
	}
	return counts, tx.Commit()
}

func countAffected(res sql.Result, err error) (int, error) {
	if err != nil {
		return 0, err
	}
	n, err := res.RowsAffected()
	return int(n), err
}
