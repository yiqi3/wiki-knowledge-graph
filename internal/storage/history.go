package storage

import (
	"encoding/json"
	"repo-wiki/internal/model"
)

// 只依据本项目直接命中的文档或精确来源路径关联，避免同名文件串联。
func (s *Store) RelatedHistory(keys, paths []string, limit int) ([]model.DocMeta, error) {
	a, _ := json.Marshal(keys)
	b, _ := json.Marshal(paths)
	filter, args := s.scopeSQL([]any{string(a), string(b), model.StatusDeprecated})
	rows, err := s.Shared().db.Query(`WITH direct AS (SELECT value FROM json_each(?)),
        paths AS (SELECT value FROM json_each(?))
        SELECT m.key,m.version,m.status,d.title,coalesce(nullif(m.summary,''),d.body),m.basis,m.source_files
        FROM doc_meta m JOIN docs d ON m.key=d.key
        WHERE m.status<>? AND d.kind IN ('card','page','memory')
        AND (m.key IN direct OR EXISTS(SELECT 1 FROM json_each(m.source_files) WHERE value IN paths))
        AND (d.kind='memory' OR d.title LIKE '%决策%' OR d.title LIKE '%踩坑%' OR d.title LIKE '%复盘%'
          OR d.title LIKE '%教训%' OR d.title LIKE '%经验%' OR d.title LIKE '%ADR%' OR d.title LIKE '%decision%'
          OR m.summary LIKE '%决策%' OR m.summary LIKE '%踩坑%' OR d.body LIKE '%决策%' OR d.body LIKE '%踩坑%')
        `+filter+` ORDER BY (m.key IN direct) DESC,(m.status=?) DESC,m.updated_at DESC,m.key LIMIT ?`,
		append(args, model.StatusVerified, limit)...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []model.DocMeta
	for rows.Next() {
		var m model.DocMeta
		var sources string
		if err := rows.Scan(&m.Key, &m.Version, &m.Status, &m.Name, &m.Summary, &m.Basis, &sources); err != nil {
			return nil, err
		}
		if err := json.Unmarshal([]byte(sources), &m.SourceFiles); err != nil {
			return nil, err
		}
		out = append(out, m)
	}
	return out, rows.Err()
}
