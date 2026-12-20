// files 保存源码文件的索引元数据。
package storage

import (
	"database/sql"
	"errors"
	"fmt"

	"repo-wiki/internal/model"
)

// ListFiles 返回全部已索引文件。
func (s *Store) ListFiles() ([]model.FileEntry, error) {
	rows, err := s.db.Query(`SELECT path, hash, size, mod_time, git_oid, language FROM files ORDER BY path`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	list := make([]model.FileEntry, 0)
	for rows.Next() {
		var f model.FileEntry
		if err := rows.Scan(&f.Path, &f.Hash, &f.Size, &f.ModTime, &f.GitOID, &f.Language); err != nil {
			return nil, err
		}
		list = append(list, f)
	}
	return list, rows.Err()
}

// GetFile 按相对路径读取一条文件记录。
func (s *Store) GetFile(path string) (model.FileEntry, bool, error) {
	var f model.FileEntry
	err := s.db.QueryRow(`SELECT path, hash, size, mod_time, git_oid, language FROM files WHERE path = ?`, path).
		Scan(&f.Path, &f.Hash, &f.Size, &f.ModTime, &f.GitOID, &f.Language)
	if errors.Is(err, sql.ErrNoRows) {
		return model.FileEntry{}, false, nil
	}
	if err != nil {
		return model.FileEntry{}, false, err
	}
	return f, true, nil
}

// UpsertFiles 批量写入或更新文件记录。
func (s *Store) UpsertFiles(files []model.FileEntry) error {
	if len(files) == 0 {
		return nil
	}
	return s.write(func(tx *sql.Tx) error {
		stmt, err := tx.Prepare(`INSERT INTO files(path, hash, size, mod_time, git_oid, language) VALUES(?,?,?,?,?,?)
		ON CONFLICT(path) DO UPDATE SET hash=excluded.hash, size=excluded.size,
		mod_time=excluded.mod_time, git_oid=excluded.git_oid, language=excluded.language`)
		if err != nil {
			return err
		}
		defer stmt.Close()
		for _, f := range files {
			if f.Path == "" {
				return errors.New("文件路径不能为空")
			}
			if _, err := stmt.Exec(f.Path, f.Hash, f.Size, f.ModTime, f.GitOID, f.Language); err != nil {
				return fmt.Errorf("写入文件记录失败: %w", err)
			}
		}
		return nil
	})
}

// DeleteFiles 批量删除文件记录。
func (s *Store) DeleteFiles(paths []string) error {
	if len(paths) == 0 {
		return nil
	}
	return s.write(func(tx *sql.Tx) error {
		stmt, err := tx.Prepare(`DELETE FROM files WHERE path = ?`)
		if err != nil {
			return err
		}
		defer stmt.Close()
		for _, p := range paths {
			if _, err := stmt.Exec(p); err != nil {
				return err
			}
		}
		return nil
	})
}

// MoveFile 重命名文件记录及其关联文档路径。
func (s *Store) MoveFile(oldPath, newPath string) error {
	if oldPath == "" || newPath == "" {
		return errors.New("新旧路径不能为空")
	}
	return s.write(func(tx *sql.Tx) error {
		if _, err := tx.Exec(`DELETE FROM files WHERE path = ?`, newPath); err != nil {
			return err
		}
		if _, err := tx.Exec(`UPDATE files SET path = ? WHERE path = ?`, newPath, oldPath); err != nil {
			return err
		}
		if _, err := tx.Exec(`UPDATE docs SET path = ? WHERE path = ?`, newPath, oldPath); err != nil {
			return err
		}
		return nil
	})
}

// 状态轮询只需行数，不能为统计加载全部源码正文。
func (s *Store) IndexCounts() (int, int, error) {
	var files, docs int
	err := s.db.QueryRow(`SELECT (SELECT count(*) FROM files),(SELECT count(*) FROM docs)`).Scan(&files, &docs)
	return files, docs, err
}
