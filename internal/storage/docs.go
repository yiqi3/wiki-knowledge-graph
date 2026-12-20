// docs 保存知识文档并维护 FTS5 全文索引。
package storage

import (
	"errors"
	"fmt"
	"strings"
	"unicode"

	"repo-wiki/internal/model"
)

// UpsertDocs 写入或更新文档并同步全文索引。
func (s *Store) UpsertDocs(docs []model.Doc) error {
	if len(docs) == 0 {
		return nil
	}
	tx, err := s.db.Begin()
	if err != nil {
		return err
	}
	defer tx.Rollback()
	for _, d := range docs {
		if d.Key == "" || d.Path == "" {
			return errors.New("文档标识与路径不能为空")
		}
		if _, err := tx.Exec(`DELETE FROM docs WHERE key = ?`, d.Key); err != nil {
			return err
		}
		if _, err := tx.Exec(`DELETE FROM docs_fts WHERE key = ?`, d.Key); err != nil {
			return err
		}
		tokens := strings.Join(d.Tokens, " ")
		if _, err := tx.Exec(`INSERT INTO docs(key, kind, path, title, body, tokens) VALUES(?,?,?,?,?,?)`,
			d.Key, d.Kind, d.Path, d.Title, d.Body, tokens); err != nil {
			return fmt.Errorf("写入文档失败: %w", err)
		}
		if _, err := tx.Exec(`INSERT INTO docs_fts(title, body, tokens, key) VALUES(?,?,?,?)`,
			d.Title, d.Body, tokens, d.Key); err != nil {
			return fmt.Errorf("写入全文索引失败: %w", err)
		}
	}
	return tx.Commit()
}

// DeleteDocs 批量删除文档及其全文索引。
func (s *Store) DeleteDocs(keys []string) error {
	if len(keys) == 0 {
		return nil
	}
	tx, err := s.db.Begin()
	if err != nil {
		return err
	}
	defer tx.Rollback()
	for _, k := range keys {
		if _, err := tx.Exec(`DELETE FROM docs WHERE key = ?`, k); err != nil {
			return err
		}
		if _, err := tx.Exec(`DELETE FROM docs_fts WHERE key = ?`, k); err != nil {
			return err
		}
	}
	return tx.Commit()
}

// SearchDocs 用清洗后的词元做 AND 全文检索；结果按相关度降序。
func (s *Store) SearchDocs(tokens []string, limit int) ([]model.DocHit, error) {
	cleaned := cleanTokens(tokens)
	if len(cleaned) == 0 {
		return nil, nil
	}
	if limit <= 0 || limit > 100 {
		limit = 20
	}
	parts := make([]string, 0, len(cleaned))
	for _, t := range cleaned {
		parts = append(parts, `"`+t+`"`)
	}
	query := strings.Join(parts, " AND ")
	rows, err := s.db.Query(`SELECT d.key, d.kind, d.path, d.title,
		snippet(docs_fts, 1, '', '', '…', 16) AS snippet,
		-bm25(docs_fts, 5.0, 1.0, 2.0, 0.0) AS score
		FROM docs_fts JOIN docs d ON d.key = docs_fts.key
		WHERE docs_fts MATCH ? ORDER BY score DESC, d.path ASC LIMIT ?`, query, limit)
	if err != nil {
		return nil, fmt.Errorf("全文检索失败: %w", err)
	}
	defer rows.Close()
	hits := make([]model.DocHit, 0)
	for rows.Next() {
		var h model.DocHit
		if err := rows.Scan(&h.Key, &h.Kind, &h.Path, &h.Title, &h.Snippet, &h.Score); err != nil {
			return nil, err
		}
		hits = append(hits, h)
	}
	return hits, rows.Err()
}

// cleanTokens 只保留字母、数字与汉字并小写化，防止用户输入触发 FTS 语法解析。
func cleanTokens(tokens []string) []string {
	seen := make(map[string]bool, len(tokens))
	out := make([]string, 0, len(tokens))
	for _, raw := range tokens {
		var b strings.Builder
		for _, r := range strings.ToLower(raw) {
			if unicode.IsLetter(r) || unicode.IsDigit(r) {
				b.WriteRune(r)
			}
		}
		t := b.String()
		if t == "" || seen[t] {
			continue
		}
		seen[t] = true
		out = append(out, t)
		if len(out) >= 32 {
			break
		}
	}
	return out
}

// ListDocs 返回全部已入库文档的元数据（不含正文），供状态与一致性检查使用。
func (s *Store) ListDocs() ([]model.Doc, error) {
	rows, err := s.db.Query(`SELECT key, kind, path, title, body, tokens FROM docs ORDER BY path, key`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	list := make([]model.Doc, 0)
	for rows.Next() {
		var d model.Doc
		var tokens string
		if err := rows.Scan(&d.Key, &d.Kind, &d.Path, &d.Title, &d.Body, &tokens); err != nil {
			return nil, err
		}
		d.Tokens = strings.Fields(tokens)
		list = append(list, d)
	}
	return list, rows.Err()
}
