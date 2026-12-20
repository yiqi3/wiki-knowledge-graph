// store 是单个项目的独立数据库，保存文件索引与知识文档全文索引。
package storage

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"time"

	"github.com/google/uuid"
)

const schemaVersion = 9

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
	if _, err := reg.ResolveProject(projectID); err != nil {
		return nil, err
	}
	dir := filepath.Join(reg.dataDir, "projects", projectID)
	if err := os.MkdirAll(dir, 0o700); err != nil {
		return nil, fmt.Errorf("创建项目目录失败: %w", err)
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
	if err := initializeSQLite(s.migrate); err != nil {
		db.Close()
		return nil, err
	}
	return s, nil
}

func (s *Store) migrate() error {
	var ver int
	if err := s.db.QueryRow(`PRAGMA user_version`).Scan(&ver); err != nil {
		return err
	}
	if ver >= schemaVersion {
		return nil
	}
	tx, err := s.pool.Begin()
	if err != nil {
		return err
	}
	defer tx.Rollback()
	// 等待写锁时另一个连接可能已完成升级。
	if err := tx.QueryRow(`PRAGMA user_version`).Scan(&ver); err != nil {
		return err
	}
	if ver >= schemaVersion {
		return nil
	}
	if ver < 1 {
		for _, stmt := range []string{
			`CREATE TABLE IF NOT EXISTS files(
				path TEXT PRIMARY KEY, hash TEXT NOT NULL, size INTEGER NOT NULL,
				mod_time INTEGER NOT NULL, language TEXT NOT NULL)`,
			`CREATE TABLE IF NOT EXISTS workspaces(
				workspace_id TEXT PRIMARY KEY, path TEXT NOT NULL, created_at TEXT NOT NULL)`,
			`CREATE TABLE IF NOT EXISTS sessions(
				session_id TEXT PRIMARY KEY, workspace_id TEXT NOT NULL, created_at TEXT NOT NULL)`,
			`CREATE TABLE IF NOT EXISTS docs(
				key TEXT PRIMARY KEY, kind TEXT NOT NULL, path TEXT NOT NULL,
				title TEXT NOT NULL, body TEXT NOT NULL, tokens TEXT NOT NULL)`,
			`CREATE VIRTUAL TABLE IF NOT EXISTS docs_fts USING fts5(
				title, body, tokens, key UNINDEXED, tokenize='unicode61')`,
		} {
			if _, err := tx.Exec(stmt); err != nil {
				return fmt.Errorf("初始化项目库失败: %w", err)
			}
		}
	}
	if ver < 2 {
		for _, stmt := range []string{
			`CREATE TABLE IF NOT EXISTS doc_meta(
				key TEXT PRIMARY KEY, status TEXT NOT NULL, source_files TEXT NOT NULL,
				basis TEXT NOT NULL, module TEXT NOT NULL, version INTEGER NOT NULL,
				created_at TEXT NOT NULL, updated_at TEXT NOT NULL)`,
			`CREATE TABLE IF NOT EXISTS knowledge_log(
				id INTEGER PRIMARY KEY AUTOINCREMENT, doc_key TEXT NOT NULL, action TEXT NOT NULL,
				old_version INTEGER NOT NULL, new_version INTEGER NOT NULL, source TEXT NOT NULL,
				commit_hash TEXT NOT NULL DEFAULT '', reason TEXT NOT NULL DEFAULT '',
				status TEXT NOT NULL DEFAULT '', actor TEXT NOT NULL DEFAULT '',
				created_at TEXT NOT NULL)`,
			`CREATE TABLE IF NOT EXISTS graph_nodes(
				id TEXT PRIMARY KEY, kind TEXT NOT NULL, name TEXT NOT NULL, path TEXT NOT NULL,
				language TEXT NOT NULL DEFAULT '', start_line INTEGER NOT NULL, end_line INTEGER NOT NULL)`,
			`CREATE TABLE IF NOT EXISTS graph_edges(
				id INTEGER PRIMARY KEY AUTOINCREMENT, src TEXT NOT NULL, dst TEXT NOT NULL,
				rel_type TEXT NOT NULL, source_path TEXT NOT NULL, start_line INTEGER NOT NULL,
				end_line INTEGER NOT NULL, evidence_type TEXT NOT NULL, confidence TEXT NOT NULL,
				created_at TEXT NOT NULL)`,
			`CREATE TABLE IF NOT EXISTS knowledge_conflicts(
				id INTEGER PRIMARY KEY AUTOINCREMENT, doc_key TEXT NOT NULL, kind TEXT NOT NULL,
				reason TEXT NOT NULL, old_evidence TEXT NOT NULL, new_evidence TEXT NOT NULL,
				status TEXT NOT NULL, created_at TEXT NOT NULL)`,
		} {
			if _, err := tx.Exec(stmt); err != nil {
				return fmt.Errorf("初始化项目库失败: %w", err)
			}
		}
	}
	if ver < 3 {
		for _, stmt := range []string{
			`ALTER TABLE doc_meta ADD COLUMN name TEXT NOT NULL DEFAULT ''`,
			`ALTER TABLE doc_meta ADD COLUMN kind TEXT NOT NULL DEFAULT ''`,
			`ALTER TABLE doc_meta ADD COLUMN symbols TEXT NOT NULL DEFAULT '[]'`,
			`ALTER TABLE doc_meta ADD COLUMN summary TEXT NOT NULL DEFAULT ''`,
			`ALTER TABLE doc_meta ADD COLUMN source_version TEXT NOT NULL DEFAULT ''`,
			`ALTER TABLE doc_meta ADD COLUMN last_verified_at TEXT NOT NULL DEFAULT ''`,
			`CREATE TABLE IF NOT EXISTS doc_versions(
				key TEXT NOT NULL, version INTEGER NOT NULL, title TEXT NOT NULL,
				body TEXT NOT NULL, path TEXT NOT NULL, kind TEXT NOT NULL,
				status TEXT NOT NULL, created_at TEXT NOT NULL,
				PRIMARY KEY (key, version))`,
			`CREATE TABLE IF NOT EXISTS module_meta(
				module_id TEXT PRIMARY KEY, title TEXT NOT NULL, scope TEXT NOT NULL,
				dir_name TEXT NOT NULL DEFAULT '', key_files TEXT NOT NULL DEFAULT '[]',
				symbols TEXT NOT NULL DEFAULT '[]', depends_on TEXT NOT NULL DEFAULT '[]',
				depended_by TEXT NOT NULL DEFAULT '[]', cards TEXT NOT NULL DEFAULT '[]',
				pages TEXT NOT NULL DEFAULT '[]', last_change TEXT NOT NULL DEFAULT '',
				updated_at TEXT NOT NULL)`,
		} {
			if _, err := tx.Exec(stmt); err != nil {
				return fmt.Errorf("升级项目库到 v3 失败: %w", err)
			}
		}
	}
	if ver < 4 {
		if err := createCallCache(tx); err != nil {
			return err
		}
	}
	if ver < 5 {
		var present int
		if err := tx.QueryRow(`SELECT count(*) FROM pragma_table_info('files') WHERE name='git_oid'`).Scan(&present); err != nil {
			return err
		}
		if present == 0 {
			if _, err := tx.Exec(`ALTER TABLE files ADD COLUMN git_oid TEXT NOT NULL DEFAULT ''`); err != nil {
				return err
			}
		}
	}
	if ver < 6 {
		if _, err := tx.Exec(`CREATE TABLE IF NOT EXISTS version_evidence(
            key TEXT NOT NULL, version INTEGER NOT NULL, metadata TEXT NOT NULL, PRIMARY KEY(key, version))`); err != nil {
			return err
		}
	}
	if ver < 7 {
		for _, q := range []string{
			`CREATE INDEX IF NOT EXISTS graph_name ON graph_nodes(name)`,
			`CREATE INDEX IF NOT EXISTS graph_path ON graph_nodes(path)`,
			`CREATE INDEX IF NOT EXISTS graph_target ON graph_edges(dst,rel_type)`,
			`CREATE INDEX IF NOT EXISTS graph_source ON graph_edges(source_path)`,
		} {
			if _, err := tx.Exec(q); err != nil {
				return err
			}
		}
	}
	if ver < 8 {
		if err := createRevisions(tx); err != nil {
			return err
		}
	}
	if ver < 9 {
		if err := upgradeCallTargets(tx); err != nil {
			return err
		}
	}
	if _, err := tx.Exec(fmt.Sprintf(`PRAGMA user_version = %d`, schemaVersion)); err != nil {
		return err
	}
	return tx.Commit()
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
