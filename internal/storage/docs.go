// docs 保存知识文档并维护 FTS5 全文索引。
package storage

import (
	"database/sql"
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
	return s.write(func(tx *sql.Tx) error {
		for _, d := range docs {
			if d.Key == "" || d.Path == "" {
				return errors.New("文档标识与路径不能为空")
			}
			if err := s.Context().Err(); err != nil {
				return err
			}
			if err := deleteExistingDoc(tx, d.Key); err != nil {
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
		return nil
	})
}

// DeleteDocs 批量删除文档及其全文索引。
func (s *Store) DeleteDocs(keys []string) error {
	if len(keys) == 0 {
		return nil
	}
	return s.write(func(tx *sql.Tx) error {
		for _, k := range keys {
			if err := deleteExistingDoc(tx, k); err != nil {
				return err
			}
		}
		return nil
	})
}

// SearchDocs 用清洗后的词元做 AND 全文检索；结果按相关度降序。
func (s *Store) SearchDocs(tokens []string, limit int) ([]model.DocHit, error) {
	hits, err := s.searchDocs(tokens, limit, false)
	if err != nil || s.shared == nil {
		return hits, err
	}
	view := *s.Shared()
	view.filter = s.filter
	knowledge, err := view.searchDocs(tokens, limit, true)
	return append(hits, knowledge...), err
}

func (s *Store) searchDocs(tokens []string, limit int, knowledgeOnly bool) ([]model.DocHit, error) {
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
	return s.matchDocs(strings.Join(parts, " AND "), limit, knowledgeOnly)
}

func (s *Store) matchDocs(query string, limit int, knowledgeOnly bool) ([]model.DocHit, error) {
	filter, args := s.scopeSQL([]any{query, model.StatusDeprecated, knowledgeOnly})
	rows, err := s.db.Query(`SELECT d.key, d.kind, d.path, d.title,
		snippet(docs_fts, 1, '', '', '…', 16) AS snippet,
		-bm25(docs_fts, 5.0, 1.0, 2.0, 0.0) AS score,COALESCE(m.status,'')
		FROM docs_fts JOIN docs d ON d.key = docs_fts.key
		LEFT JOIN doc_meta m ON m.key=d.key
        WHERE docs_fts MATCH ? AND COALESCE(m.status,'')<>? AND (?=0 OR d.kind IN ('card','page','memory'))`+filter+` ORDER BY score DESC, d.path ASC,d.key LIMIT ?`, append(args, limit)...)
	if err != nil {
		return nil, fmt.Errorf("全文检索失败: %w", err)
	}
	defer rows.Close()
	hits := make([]model.DocHit, 0)
	for rows.Next() {
		var h model.DocHit
		if err := rows.Scan(&h.Key, &h.Kind, &h.Path, &h.Title, &h.Snippet, &h.Score, &h.Status); err != nil {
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

// ListDocs 返回全部已入库文档（含正文），供状态与一致性检查使用。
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

func (s *Store) GetDoc(key string) (model.Doc, bool, error) {
	if s.shared != nil && !strings.HasPrefix(key, "file:") {
		return s.shared.GetDoc(key)
	}
	var doc model.Doc
	var tokens string
	err := s.db.QueryRow(`SELECT key,kind,path,title,body,tokens FROM docs WHERE key=?`, key).Scan(&doc.Key, &doc.Kind, &doc.Path, &doc.Title, &doc.Body, &tokens)
	if errors.Is(err, sql.ErrNoRows) {
		return model.Doc{}, false, nil
	}
	doc.Tokens = strings.Fields(tokens)
	return doc, err == nil, err
}

// FTS5 的 key 列没有索引，首次入库时逐项扫描会使耗时随文件数呈平方增长。
func deleteExistingDoc(tx *sql.Tx, key string) error {
	n, err := countAffected(tx.Exec(`DELETE FROM docs WHERE key=?`, key))
	if err != nil || n == 0 {
		return err
	}
	_, err = tx.Exec(`DELETE FROM docs_fts WHERE key=?`, key)
	return err
}
