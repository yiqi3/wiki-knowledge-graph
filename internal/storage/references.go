package storage

import "encoding/json"

// 影响分析只取文档路径和证据，避免把整个源码库加载到内存。
type DocReference struct {
	Key, Path, Kind, Status string
	Sources                 []string
}

func (s *Store) DocReferences(paths []string) ([]DocReference, error) {
	refs, err := s.references(paths, false)
	if err != nil || s.shared == nil {
		return refs, err
	}
	knowledge, err := s.shared.references(nil, true)
	return append(refs, knowledge...), err
}
func (s *Store) references(paths []string, shared bool) ([]DocReference, error) {
	data, _ := json.Marshal(paths)
	rows, err := s.db.Query(`SELECT d.key,d.path,d.kind,coalesce(m.status,''),coalesce(m.source_files,'[]')
        FROM docs d LEFT JOIN doc_meta m ON m.key=d.key
        WHERE d.kind<>'file' OR (?=0 AND d.key IN (SELECT 'file:'||value FROM json_each(?))
        ) ORDER BY d.key`, shared, string(data))
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	refs := []DocReference{}
	for rows.Next() {
		var r DocReference
		var sources string
		if err := rows.Scan(&r.Key, &r.Path, &r.Kind, &r.Status, &sources); err != nil {
			return nil, err
		}
		if err := json.Unmarshal([]byte(sources), &r.Sources); err != nil {
			return nil, err
		}
		refs = append(refs, r)
	}
	return refs, rows.Err()
}
