// module_store 保存模块索引元数据：职责、目录、关键文件、符号、依赖与关联知识。
package storage

import (
	"database/sql"
	"encoding/json"
	"errors"
	"strings"
	"time"

	"repo-wiki/internal/model"
)

// UpsertModuleMeta 写入或更新模块元数据（按模块标识覆盖）。
func (s *Store) UpsertModuleMeta(m model.ModuleMeta) error {
	if strings.TrimSpace(m.ModuleID) == "" {
		return errors.New("模块标识不能为空")
	}
	if m.UpdatedAt == "" {
		m.UpdatedAt = time.Now().UTC().Format(time.RFC3339)
	}
	scope, err := json.Marshal(nonNilStrings(m.Scope))
	if err != nil {
		return err
	}
	keyFiles, err := json.Marshal(nonNilStrings(m.KeyFiles))
	if err != nil {
		return err
	}
	symbols, err := json.Marshal(nonNilStrings(m.Symbols))
	if err != nil {
		return err
	}
	dependsOn, err := json.Marshal(nonNilStrings(m.DependsOn))
	if err != nil {
		return err
	}
	dependedBy, err := json.Marshal(nonNilStrings(m.DependedBy))
	if err != nil {
		return err
	}
	cards, err := json.Marshal(nonNilStrings(m.Cards))
	if err != nil {
		return err
	}
	pages, err := json.Marshal(nonNilStrings(m.Pages))
	if err != nil {
		return err
	}
	_, err = s.db.Exec(`INSERT INTO module_meta(module_id, title, scope, dir_name, key_files, symbols, depends_on, depended_by, cards, pages, last_change, updated_at)
		VALUES(?,?,?,?,?,?,?,?,?,?,?,?)
		ON CONFLICT(module_id) DO UPDATE SET title=excluded.title, scope=excluded.scope, dir_name=excluded.dir_name,
		key_files=excluded.key_files, symbols=excluded.symbols, depends_on=excluded.depends_on,
		depended_by=excluded.depended_by, cards=excluded.cards, pages=excluded.pages,
		last_change=excluded.last_change, updated_at=excluded.updated_at`,
		m.ModuleID, m.Title, string(scope), m.DirName, string(keyFiles), string(symbols),
		string(dependsOn), string(dependedBy), string(cards), string(pages), m.LastChange, m.UpdatedAt)
	return err
}

// GetModuleMeta 读取一条模块元数据。
func (s *Store) GetModuleMeta(id string) (model.ModuleMeta, bool, error) {
	var m model.ModuleMeta
	var scope, keyFiles, symbols, dependsOn, dependedBy, cards, pages string
	err := s.db.QueryRow(`SELECT module_id, title, scope, dir_name, key_files, symbols, depends_on, depended_by, cards, pages, last_change, updated_at FROM module_meta WHERE module_id = ?`, id).
		Scan(&m.ModuleID, &m.Title, &scope, &m.DirName, &keyFiles, &symbols, &dependsOn, &dependedBy, &cards, &pages, &m.LastChange, &m.UpdatedAt)
	if errors.Is(err, sql.ErrNoRows) {
		return model.ModuleMeta{}, false, nil
	}
	if err != nil {
		return model.ModuleMeta{}, false, err
	}
	_ = json.Unmarshal([]byte(scope), &m.Scope)
	_ = json.Unmarshal([]byte(keyFiles), &m.KeyFiles)
	_ = json.Unmarshal([]byte(symbols), &m.Symbols)
	_ = json.Unmarshal([]byte(dependsOn), &m.DependsOn)
	_ = json.Unmarshal([]byte(dependedBy), &m.DependedBy)
	_ = json.Unmarshal([]byte(cards), &m.Cards)
	_ = json.Unmarshal([]byte(pages), &m.Pages)
	normalizeStrings(&m.Scope, &m.KeyFiles, &m.Symbols, &m.DependsOn, &m.DependedBy, &m.Cards, &m.Pages)
	return m, true, nil
}

// ListModuleMetas 返回全部模块元数据。
func (s *Store) ListModuleMetas() ([]model.ModuleMeta, error) {
	rows, err := s.db.Query(`SELECT module_id FROM module_meta ORDER BY module_id`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	ids := make([]string, 0)
	for rows.Next() {
		var id string
		if err := rows.Scan(&id); err != nil {
			return nil, err
		}
		ids = append(ids, id)
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}
	out := make([]model.ModuleMeta, 0, len(ids))
	for _, id := range ids {
		m, ok, err := s.GetModuleMeta(id)
		if err != nil {
			return nil, err
		}
		if ok {
			out = append(out, m)
		}
	}
	return out, nil
}

// normalizeStrings 把 JSON 反序列化出的 nil 切片补成空切片，便于 JSON 输出稳定。
func normalizeStrings(lists ...*[]string) {
	for _, p := range lists {
		if *p == nil {
			*p = []string{}
		}
	}
}
