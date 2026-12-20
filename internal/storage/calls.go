package storage

import "database/sql"

// 调用点依附调用方，目标移动或暂时不存在时仍可在下一次同步中重新匹配。
type CallSite struct {
	Mode                                      string
	Caller, Callee, Language, Path, TargetDir string
	Line, EndLine                             int
}

func createCallCache(tx *sql.Tx) error {
	for _, stmt := range []string{
		`CREATE TABLE IF NOT EXISTS graph_calls(
   caller TEXT NOT NULL REFERENCES graph_nodes(id) ON DELETE CASCADE,
   callee TEXT NOT NULL, start_line INTEGER NOT NULL, end_line INTEGER NOT NULL,
   PRIMARY KEY(caller,callee,start_line))`,
		`CREATE INDEX IF NOT EXISTS calls_name ON graph_calls(callee)`,
		`CREATE INDEX IF NOT EXISTS edges_lookup ON graph_edges(src,dst,rel_type,source_path,start_line)`,
		// 旧库未记录无匹配的调用点，下一次同步必须重新提取一次。
		`UPDATE files SET hash=''`,
	} {
		if _, err := tx.Exec(stmt); err != nil {
			return err
		}
	}
	return nil
}

func (s *Store) SaveCallSites(calls []CallSite) error {
	if len(calls) == 0 {
		return nil
	}
	return s.write(func(tx *sql.Tx) error {
		stmt, err := tx.Prepare(`INSERT INTO graph_calls(caller,callee,start_line,end_line,target_dir,call_mode)
   VALUES(?,?,?,?,?,?) ON CONFLICT(caller,callee,start_line,target_dir) DO NOTHING`)
		if err != nil {
			return err
		}
		defer stmt.Close()
		for _, c := range calls {
			if _, err := stmt.Exec(c.Caller, c.Callee, c.Line, c.EndLine, c.TargetDir, c.Mode); err != nil {
				return err
			}
		}
		return nil
	})
}

// 只查本轮重新出现的符号名，避免重新解析未改动的调用方。
func (s *Store) CallSitesFor(name, language string) ([]CallSite, error) {
	rows, err := s.db.Query(`SELECT c.caller,n.path,c.start_line,c.end_line,c.target_dir,c.call_mode
 FROM graph_calls c JOIN graph_nodes n ON n.id=c.caller
 WHERE c.callee=? AND n.language=? ORDER BY c.caller,c.start_line`, name, language)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []CallSite
	for rows.Next() {
		c := CallSite{Callee: name, Language: language}
		if err := rows.Scan(&c.Caller, &c.Path, &c.Line, &c.EndLine, &c.TargetDir, &c.Mode); err != nil {
			return nil, err
		}
		out = append(out, c)
	}
	return out, rows.Err()
}

// 同一行可以有 a.New() 和 b.New()。旧缓存暂时沿用，下一次同步补全 Go 调用点。
func upgradeCallTargets(tx *sql.Tx) error {
	if _, err := tx.Exec(`CREATE TABLE IF NOT EXISTS graph_module(id INTEGER PRIMARY KEY,name TEXT NOT NULL);
        INSERT OR IGNORE INTO graph_module VALUES(1,'')`); err != nil {
		return err
	}
	var columns int
	if err := tx.QueryRow(`SELECT count(*) FROM pragma_table_info('graph_calls') WHERE name='target_dir'`).Scan(&columns); err != nil || columns != 0 {
		return err
	}
	_, err := tx.Exec(`CREATE TABLE graph_calls_new(
        caller TEXT NOT NULL REFERENCES graph_nodes(id) ON DELETE CASCADE,callee TEXT NOT NULL,
        start_line INTEGER NOT NULL,end_line INTEGER NOT NULL,target_dir TEXT NOT NULL,
        PRIMARY KEY(caller,callee,start_line,target_dir));
        INSERT INTO graph_calls_new SELECT caller,callee,start_line,end_line,'' FROM graph_calls;
        DROP TABLE graph_calls;
        ALTER TABLE graph_calls_new RENAME TO graph_calls;
        CREATE INDEX calls_name ON graph_calls(callee);
        UPDATE files SET hash='' WHERE path LIKE '%.go'`)
	return err
}

// 模块路径变更会改变导入归属，即使源文件哈希不变也必须重建相应边。
func (s *Store) UpdateGraphModule(module string) (bool, error) {
	// 旧图缺少闭包、异步和延迟调用标记，首次同步重建这些边。
	module = "go-visibility-v5:" + module
	n, err := countAffected(s.db.Exec("UPDATE graph_module SET name=? WHERE id=1 AND name<>?", module, module))
	return n > 0, err
}
