// version_store 保存知识文档历史版本，支持查看与回滚。
package storage

import (
	"database/sql"
	"encoding/json"
	"errors"
	"time"

	"repo-wiki/internal/model"
)

// SaveDocVersion 保存一个文档版本；同一 key+version 幂等。
func (s *Store) SaveDocVersion(v model.DocVersion) error {
	if v.Key == "" || v.Version <= 0 {
		return errors.New("版本记录缺少文档键或版本号")
	}
	if v.CreatedAt == "" {
		v.CreatedAt = time.Now().UTC().Format(time.RFC3339)
	}
	_, err := s.db.Exec(`INSERT INTO doc_versions(key, version, title, body, path, kind, status, created_at)
		VALUES(?,?,?,?,?,?,?,?) ON CONFLICT(key, version) DO UPDATE SET title=excluded.title,
		body=excluded.body, path=excluded.path, kind=excluded.kind, status=excluded.status`,
		v.Key, v.Version, v.Title, v.Body, v.Path, v.Kind, v.Status, v.CreatedAt)
	return err
}

// ListDocVersions 按版本号倒序返回指定文档的历史版本。
func (s *Store) ListDocVersions(key string) ([]model.DocVersion, error) {
	rows, err := s.db.Query(`SELECT key, version, title, body, path, kind, status, created_at FROM doc_versions WHERE key = ? ORDER BY version DESC`, key)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := make([]model.DocVersion, 0)
	for rows.Next() {
		var v model.DocVersion
		if err := rows.Scan(&v.Key, &v.Version, &v.Title, &v.Body, &v.Path, &v.Kind, &v.Status, &v.CreatedAt); err != nil {
			return nil, err
		}
		out = append(out, v)
	}
	return out, rows.Err()
}

// GetDocVersion 读取指定文档的指定版本。
func (s *Store) GetDocVersion(key string, version int) (model.DocVersion, bool, error) {
	var v model.DocVersion
	err := s.db.QueryRow(`SELECT key, version, title, body, path, kind, status, created_at FROM doc_versions WHERE key = ? AND version = ?`, key, version).
		Scan(&v.Key, &v.Version, &v.Title, &v.Body, &v.Path, &v.Kind, &v.Status, &v.CreatedAt)
	if errors.Is(err, sql.ErrNoRows) {
		return model.DocVersion{}, false, nil
	}
	if err != nil {
		return model.DocVersion{}, false, err
	}
	return v, true, nil
}

// 旧库没有证据快照，回滚时不能借用当前版本的来源。
func (s *Store) SaveSnapshot(d model.Doc, m model.DocMeta) error {
	data, err := json.Marshal(m)
	if err != nil {
		return err
	}
	return s.Transaction(func(tx *Store) error {
		if err := tx.SaveDocVersion(model.DocVersion{Key: d.Key, Version: m.Version, Title: d.Title, Body: d.Body, Path: d.Path, Kind: d.Kind, Status: m.Status, CreatedAt: m.UpdatedAt}); err != nil {
			return err
		}
		_, err := tx.db.Exec(`INSERT OR REPLACE INTO version_evidence(key,version,metadata) VALUES(?,?,?)`, d.Key, m.Version, string(data))
		return err
	})
}

func (s *Store) SnapshotMeta(key string, version int) (model.DocMeta, error) {
	var meta model.DocMeta
	var data string
	err := s.db.QueryRow(`SELECT metadata FROM version_evidence WHERE key=? AND version=?`, key, version).Scan(&data)
	if errors.Is(err, sql.ErrNoRows) {
		return meta, nil
	}
	if err != nil {
		return meta, err
	}
	err = json.Unmarshal([]byte(data), &meta)
	return meta, err
}
