package storage

import (
	"database/sql"
	"fmt"
)

// 版本与写入在同一事务内更新，能观察其他进程的提交。重建数据库后随机标识也会改变。
func createRevisions(tx *sql.Tx) error {
	if _, err := tx.Exec(`CREATE TABLE IF NOT EXISTS revisions(
        id INTEGER PRIMARY KEY, instance TEXT NOT NULL, source INTEGER NOT NULL, knowledge INTEGER NOT NULL);
        INSERT OR IGNORE INTO revisions VALUES(1,hex(randomblob(16)),0,0)`); err != nil {
		return err
	}
	for _, tab := range []string{"files", "graph_nodes", "graph_edges", "docs", "doc_meta", "module_meta"} {
		for _, op := range []string{"INSERT", "UPDATE", "DELETE"} {
			changes := "source=source+1"
			switch tab {
			case "doc_meta", "module_meta":
				changes = "knowledge=knowledge+1"
			case "docs":
				row := "NEW"
				if op == "DELETE" {
					row = "OLD"
				}
				changes = fmt.Sprintf("source=source+(%s.kind='file'), knowledge=knowledge+(%s.kind<>'file')", row, row)
				if op == "UPDATE" {
					changes = "source=source+1,knowledge=knowledge+1"
				}
			}
			stmt := fmt.Sprintf("CREATE TRIGGER IF NOT EXISTS rev_%s_%s AFTER %s ON %s BEGIN UPDATE revisions SET %s WHERE id=1; END", tab, op, op, tab, changes)
			if _, err := tx.Exec(stmt); err != nil {
				return err
			}
		}
	}
	return nil
}

type Revision struct {
	Workspace, Project string
	Source, Knowledge  int64
}

// 关联工作区只依赖自己的源码和主库的知识，主工作区独立改动不使其他快照失效。
func (s *Store) Revision() (Revision, error) {
	var r Revision
	err := s.db.QueryRow(`SELECT instance,source,knowledge FROM revisions WHERE id=1`).Scan(&r.Workspace, &r.Source, &r.Knowledge)
	if err == nil && s.shared != nil {
		err = s.shared.db.QueryRow(`SELECT instance,knowledge FROM revisions WHERE id=1`).Scan(&r.Project, &r.Knowledge)
	}
	return r, err
}
