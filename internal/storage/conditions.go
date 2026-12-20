package storage

import (
	"strings"

	"repo-wiki/internal/model"
)

// 同义词只放宽单个概念，组间仍做交集。限定到工作区源码，避免从其他项目或记忆推断行为。
func (s *Store) SearchConditions(groups [][]string, limit int) ([]model.DocHit, error) {
	if len(groups) < 3 || len(groups) > 12 || limit <= 0 {
		return nil, nil
	}
	parts := make([]string, 0, len(groups))
	for _, g := range groups {
		words := cleanTokens(g)
		if len(words) == 0 || len(words) > 8 {
			return nil, nil
		}
		parts = append(parts, `("`+strings.Join(words, `" OR "`)+`")`)
	}
	return s.matchDocs(strings.Join(parts, " AND "), min(100, limit), false)
}
