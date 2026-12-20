package storage

import "database/sql"

func createBuildScopes(tx *sql.Tx) error {
	_, err := tx.Exec(`CREATE TABLE IF NOT EXISTS graph_build(
 file_id TEXT PRIMARY KEY REFERENCES graph_nodes(id) ON DELETE CASCADE,
 condition TEXT NOT NULL, ignored INTEGER NOT NULL)`)
	return err
}

type GraphBuild struct {
	Path, Condition string
	Ignored         bool
}

func (s *Store) SaveGraphBuilds(files []GraphBuild) error {
	if len(files) == 0 {
		return nil
	}
	return s.write(func(tx *sql.Tx) error {
		stmt, err := tx.Prepare("INSERT INTO graph_build(file_id,condition,ignored) VALUES(?,?,?)")
		if err != nil {
			return err
		}
		defer stmt.Close()
		for _, f := range files {
			if _, err := stmt.Exec("file:"+f.Path, f.Condition, f.Ignored); err != nil {
				return err
			}
		}
		return nil
	})
}

func (s *Store) GraphBuilds() (map[string]GraphBuild, error) {
	rows, err := s.db.Query(`SELECT n.path,b.condition,b.ignored FROM graph_build b JOIN graph_nodes n ON n.id=b.file_id`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	result := map[string]GraphBuild{}
	for rows.Next() {
		var b GraphBuild
		if err := rows.Scan(&b.Path, &b.Condition, &b.Ignored); err != nil {
			return nil, err
		}
		result[b.Path] = b
	}
	return result, rows.Err()
}
