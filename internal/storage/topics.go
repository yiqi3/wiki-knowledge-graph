package storage

import (
	"strings"

	"repo-wiki/internal/model"
)

// 概念别名只查命名边界。NewJob 可为 new 提供证据，News 不可以。
func (s *Store) ConceptSymbols(word string, limit int) ([]model.DocHit, error) {
	if word == "" || len(word) > 64 || limit < 1 || limit > 100 {
		return nil, nil
	}
	for _, ch := range word {
		if ch < 'a' || ch > 'z' {
			return nil, nil
		}
	}
	variants := []string{word, strings.ToUpper(word[:1]) + word[1:], strings.ToUpper(word)}
	var where []string
	var args []any
	for _, prefix := range variants {
		where = append(where, "n.name=? OR n.name GLOB ?")
		args = append(args, prefix, prefix+"[A-Z0-9_]*")
	}
	filter, args := s.scopeSQL(args)
	rows, err := s.db.Query(`SELECT d.key,d.kind,d.path,d.title,d.body,min(n.start_line)
        FROM graph_nodes n JOIN docs d ON d.key='file:'||n.path
        WHERE n.kind='symbol' AND d.kind='file' AND (`+strings.Join(where, " OR ")+")"+filter+
		` GROUP BY d.key ORDER BY d.path GLOB '*_test.go',d.path LIMIT ?`, append(args, limit)...)
	if err != nil {
		return nil, err
	}
	// 译词不标为用户点名的精确符号。
	return symbolHits(rows, translatedTerm)
}
