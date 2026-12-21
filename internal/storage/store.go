// store 是单个项目的独立数据库，保存文件索引与知识文档全文索引。
package storage

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"path/filepath"
	"time"

	"github.com/google/uuid"
)

const schemaVersion = len(projectMigrations)

// Store 是一个项目的数据库句柄。
type Store struct {
	namespace string
	filter    *scopeFilter
	shared    *Store
	ctx       context.Context
	pool      *sql.DB
	db        executor
	projectID string
}

// OpenProjectStore 打开已注册项目的独立数据库；未注册项目不得打开。
func OpenProjectStore(dataDir, projectID string) (*Store, error) {
	if _, err := uuid.Parse(projectID); err != nil {
		return nil, errors.New("项目标识格式不正确")
	}
	reg, err := OpenRegistry(dataDir)
	if err != nil {
		return nil, err
	}
	defer reg.Close()
	p, err := reg.ResolveProject(projectID)
	if err != nil {
		return nil, err
	}
	if err := migrateLegacyProjectData(reg.dataDir, projectID, p.RepoRoot); err != nil {
		return nil, err
	}
	dir, err := ensureProjectDataDir(p.RepoRoot)
	if err != nil {
		return nil, err
	}
	return openDatabase(filepath.Join(dir, "project.db"), projectID)
}

func openDatabase(file, projectID string) (*Store, error) {
	db, err := sql.Open("sqlite", sqliteDSN(file))
	if err != nil {
		return nil, fmt.Errorf("打开项目数据库失败: %w", err)
	}
	db.SetMaxOpenConns(1)
	s := &Store{namespace: projectID + "|" + file, pool: db, db: db, projectID: projectID}
	if err := initializeSQLite(file, s.migrate); err != nil {
		db.Close()
		return nil, err
	}
	return s, nil
}

// Close 关闭项目数据库。
func (s *Store) Close() error {
	if s == nil || s.pool == nil {
		return nil
	}
	if s.shared != nil {
		return errors.Join(s.pool.Close(), s.shared.Close())
	}
	return s.pool.Close()
}

// EnsureWorkspace 记录工作区标识；同一工作区更新路径。
func (s *Store) EnsureWorkspace(workspaceID, path string) error {
	if workspaceID == "" {
		return errors.New("工作区标识不能为空")
	}
	_, err := s.db.Exec(`INSERT INTO workspaces(workspace_id, path, created_at) VALUES(?,?,?)
		ON CONFLICT(workspace_id) DO UPDATE SET path = excluded.path`,
		workspaceID, path, time.Now().UTC().Format(time.RFC3339))
	return err
}

// EnsureSession 记录会话与所属工作区。
func (s *Store) EnsureSession(sessionID, workspaceID string) error {
	if sessionID == "" || workspaceID == "" {
		return errors.New("会话标识与工作区标识不能为空")
	}
	var exists int
	if err := s.db.QueryRow(`SELECT COUNT(1) FROM workspaces WHERE workspace_id = ?`, workspaceID).Scan(&exists); err != nil {
		return err
	}
	if exists == 0 {
		return errors.New("工作区不存在")
	}
	_, err := s.db.Exec(`INSERT INTO sessions(session_id, workspace_id, created_at) VALUES(?,?,?)
		ON CONFLICT(session_id) DO UPDATE SET workspace_id = excluded.workspace_id`,
		sessionID, workspaceID, time.Now().UTC().Format(time.RFC3339))
	return err
}
