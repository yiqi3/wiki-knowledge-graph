package storage

import "database/sql"

// 增量重连和整库重建必须使用同一份调用语境。旧行在下次同步前保留未知值。
func addCallMode(tx *sql.Tx) error {
	for _, name := range []string{"graph_calls", "graph_edges"} {
		var n int
		if err := tx.QueryRow("SELECT count(*) FROM pragma_table_info(?) WHERE name='call_mode'", name).Scan(&n); err != nil {
			return err
		}
		if n == 0 {
			if _, err := tx.Exec("ALTER TABLE " + name + " ADD COLUMN call_mode TEXT NOT NULL DEFAULT ''"); err != nil {
				return err
			}
		}
	}
	return nil
}
