// lifecycle_store 保存知识状态元数据、贡献记录与冲突记录。
package storage

import (
	"database/sql"
	"encoding/json"
	"errors"
	"strings"
	"time"

	"repo-wiki/internal/model"
)

// UpsertDocMeta 写入或更新知识文档的生命周期元数据，版本号随时间递增。
func (s *Store) UpsertDocMeta(meta model.DocMeta) error {
	if meta.Key == "" {
		return errors.New("文档键不能为空")
	}
	if !validDocStatus(meta.Status) {
		return errors.New("知识状态取值不合法")
	}
	now := time.Now().UTC().Format(time.RFC3339)
	var oldVersion int
	var createdAt string
	err := s.db.QueryRow(`SELECT version, created_at FROM doc_meta WHERE key = ?`, meta.Key).Scan(&oldVersion, &createdAt)
	if err != nil && !errors.Is(err, sql.ErrNoRows) {
		return err
	}
	if errors.Is(err, sql.ErrNoRows) {
		meta.Version = 1
		meta.CreatedAt = now
	} else {
		meta.Version = oldVersion + 1
		meta.CreatedAt = createdAt
	}
	meta.UpdatedAt = now
	if meta.Status == model.StatusVerified && meta.LastVerifiedAt == "" {
		meta.LastVerifiedAt = now
	}
	sources, err := json.Marshal(nonNilStrings(meta.SourceFiles))
	if err != nil {
		return err
	}
	symbols, err := json.Marshal(nonNilStrings(meta.Symbols))
	if err != nil {
		return err
	}
	_, err = s.db.Exec(`INSERT INTO doc_meta(key, status, source_files, basis, module, version, created_at, updated_at, name, kind, symbols, summary, source_version, last_verified_at)
		VALUES(?,?,?,?,?,?,?,?,?,?,?,?,?,?)
		ON CONFLICT(key) DO UPDATE SET status=excluded.status, source_files=excluded.source_files,
		basis=excluded.basis, module=excluded.module, version=excluded.version, updated_at=excluded.updated_at,
		name=excluded.name, kind=excluded.kind, symbols=excluded.symbols, summary=excluded.summary,
		source_version=excluded.source_version, last_verified_at=excluded.last_verified_at`,
		meta.Key, meta.Status, string(sources), meta.Basis, meta.Module, meta.Version, meta.CreatedAt, meta.UpdatedAt,
		meta.Name, meta.Kind, string(symbols), meta.Summary, meta.SourceVersion, meta.LastVerifiedAt)
	return err
}

// GetDocMeta 读取一条知识元数据。
func (s *Store) GetDocMeta(key string) (model.DocMeta, bool, error) {
	var m model.DocMeta
	var sources, symbols string
	err := s.db.QueryRow(`SELECT key, status, source_files, basis, module, version, created_at, updated_at, name, kind, symbols, summary, source_version, last_verified_at FROM doc_meta WHERE key = ?`, key).
		Scan(&m.Key, &m.Status, &sources, &m.Basis, &m.Module, &m.Version, &m.CreatedAt, &m.UpdatedAt,
			&m.Name, &m.Kind, &symbols, &m.Summary, &m.SourceVersion, &m.LastVerifiedAt)
	if errors.Is(err, sql.ErrNoRows) {
		return model.DocMeta{}, false, nil
	}
	if err != nil {
		return model.DocMeta{}, false, err
	}
	_ = json.Unmarshal([]byte(sources), &m.SourceFiles)
	_ = json.Unmarshal([]byte(symbols), &m.Symbols)
	if m.SourceFiles == nil {
		m.SourceFiles = []string{}
	}
	if m.Symbols == nil {
		m.Symbols = []string{}
	}
	return m, true, nil
}

// ListDocMetas 返回全部知识元数据。
func (s *Store) ListDocMetas() ([]model.DocMeta, error) {
	rows, err := s.db.Query(`SELECT key FROM doc_meta ORDER BY key`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	keys := make([]string, 0)
	for rows.Next() {
		var k string
		if err := rows.Scan(&k); err != nil {
			return nil, err
		}
		keys = append(keys, k)
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}
	out := make([]model.DocMeta, 0, len(keys))
	for _, k := range keys {
		m, ok, err := s.GetDocMeta(k)
		if err != nil {
			return nil, err
		}
		if ok {
			out = append(out, m)
		}
	}
	return out, nil
}

// SetDocStatus 只改知识状态，保留版本与证据不变。
func (s *Store) SetDocStatus(key, status string) error {
	if !validDocStatus(status) {
		return errors.New("知识状态取值不合法")
	}
	res, err := s.db.Exec(`UPDATE doc_meta SET status = ?, updated_at = ? WHERE key = ?`,
		status, time.Now().UTC().Format(time.RFC3339), key)
	if err != nil {
		return err
	}
	if n, _ := res.RowsAffected(); n == 0 {
		return errors.New("知识元数据不存在")
	}
	return nil
}

// AppendLog 追加一条知识贡献记录。
func (s *Store) AppendLog(entry model.KnowledgeLog) error {
	if entry.DocKey == "" || entry.Action == "" {
		return errors.New("贡献记录缺少文档键或动作")
	}
	if entry.CreatedAt == "" {
		entry.CreatedAt = time.Now().UTC().Format(time.RFC3339)
	}
	_, err := s.db.Exec(`INSERT INTO knowledge_log(doc_key, action, old_version, new_version, source, commit_hash, reason, status, actor, created_at)
		VALUES(?,?,?,?,?,?,?,?,?,?)`,
		entry.DocKey, entry.Action, entry.OldVersion, entry.NewVersion, entry.Source,
		entry.CommitHash, entry.Reason, entry.Status, entry.Actor, entry.CreatedAt)
	return err
}

// ListLogs 按时间倒序返回贡献记录；docKey 为空时返回全部。
func (s *Store) ListLogs(docKey string, limit int) ([]model.KnowledgeLog, error) {
	if limit <= 0 || limit > 200 {
		limit = 50
	}
	query := `SELECT id, doc_key, action, old_version, new_version, source, commit_hash, reason, status, actor, created_at FROM knowledge_log`
	args := []any{}
	if docKey != "" {
		query += ` WHERE doc_key = ?`
		args = append(args, docKey)
	}
	query += ` ORDER BY id DESC LIMIT ?`
	args = append(args, limit)
	rows, err := s.db.Query(query, args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := make([]model.KnowledgeLog, 0)
	for rows.Next() {
		var l model.KnowledgeLog
		if err := rows.Scan(&l.ID, &l.DocKey, &l.Action, &l.OldVersion, &l.NewVersion, &l.Source,
			&l.CommitHash, &l.Reason, &l.Status, &l.Actor, &l.CreatedAt); err != nil {
			return nil, err
		}
		out = append(out, l)
	}
	return out, rows.Err()
}

// ConflictRecord 是一条待裁决的知识冲突。
type ConflictRecord struct {
	ID          int64  `json:"id"`
	DocKey      string `json:"doc_key"`
	Kind        string `json:"kind"`
	Reason      string `json:"reason"`
	OldEvidence string `json:"old_evidence"`
	NewEvidence string `json:"new_evidence"`
	Status      string `json:"status"`
	CreatedAt   string `json:"created_at"`
}

// RecordConflict 记录一次冲突，保留新旧证据，不覆盖原知识；同一文档可多条。
func (s *Store) RecordConflict(docKey, kind, reason, oldEvidence, newEvidence string) error {
	if strings.TrimSpace(docKey) == "" {
		return errors.New("冲突缺少文档键")
	}
	_, err := s.db.Exec(`INSERT INTO knowledge_conflicts(doc_key, kind, reason, old_evidence, new_evidence, status, created_at)
		VALUES(?,?,?,?,?,?,?)`, docKey, kind, reason, oldEvidence, newEvidence, "open", time.Now().UTC().Format(time.RFC3339))
	return err
}

// ListConflicts 返回冲突记录；status 为空时返回全部。
func (s *Store) ListConflicts(status string) ([]ConflictRecord, error) {
	query := `SELECT id, doc_key, kind, reason, old_evidence, new_evidence, status, created_at FROM knowledge_conflicts`
	args := []any{}
	if status != "" {
		query += ` WHERE status = ?`
		args = append(args, status)
	}
	query += ` ORDER BY id DESC`
	rows, err := s.db.Query(query, args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := make([]ConflictRecord, 0)
	for rows.Next() {
		var c ConflictRecord
		if err := rows.Scan(&c.ID, &c.DocKey, &c.Kind, &c.Reason, &c.OldEvidence, &c.NewEvidence, &c.Status, &c.CreatedAt); err != nil {
			return nil, err
		}
		out = append(out, c)
	}
	return out, rows.Err()
}

// ResolveConflict 标记冲突已处理；不自动改写知识内容。
func (s *Store) ResolveConflict(id int64, resolution string) error {
	if resolution != "resolved" && resolution != "dismissed" {
		return errors.New("冲突处理结果只能是 resolved 或 dismissed")
	}
	res, err := s.db.Exec(`UPDATE knowledge_conflicts SET status = ? WHERE id = ?`, resolution, id)
	if err != nil {
		return err
	}
	if n, _ := res.RowsAffected(); n == 0 {
		return errors.New("冲突记录不存在")
	}
	return nil
}

func validDocStatus(status string) bool {
	switch status {
	case model.StatusVerified, model.StatusPending, model.StatusPossiblyStale, model.StatusDeprecated:
		return true
	}
	return false
}

func nonNilStrings(v []string) []string {
	if v == nil {
		return []string{}
	}
	return v
}
