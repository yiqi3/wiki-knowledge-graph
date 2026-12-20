package storage

import (
	"database/sql"
	"fmt"
)

var projectMigrations = [...]func(*sql.Tx) error{
	createSourceTables, createKnowledgeTables, addDocHistory, createCallCache, addGitOID,
	createVersionEvidence, indexGraphTables, createRevisions, upgradeCallTargets, reindexLargeSources,
	createTaskUsage, createBuildScopes, addCallMode,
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
	// 每项从前一版本升级一级，旧库升级涉及的全部步骤与版本号一起提交。
	for i, upgrade := range projectMigrations {
		if ver > i {
			continue
		}
		if err := upgrade(tx); err != nil {
			return fmt.Errorf("升级项目库到 v%d 失败: %w", i+1, err)
		}
	}
	if _, err := tx.Exec(fmt.Sprintf(`PRAGMA user_version = %d`, schemaVersion)); err != nil {
		return err
	}
	return tx.Commit()
}

func createSourceTables(tx *sql.Tx) error {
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
			return err
		}
	}
	return nil
}

func createKnowledgeTables(tx *sql.Tx) error {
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
			return err
		}
	}
	return nil
}

func addDocHistory(tx *sql.Tx) error {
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
			return err
		}
	}
	return nil
}

func addGitOID(tx *sql.Tx) error {
	var present int
	if err := tx.QueryRow(`SELECT count(*) FROM pragma_table_info('files') WHERE name='git_oid'`).Scan(&present); err != nil {
		return err
	}
	if present == 0 {
		if _, err := tx.Exec(`ALTER TABLE files ADD COLUMN git_oid TEXT NOT NULL DEFAULT ''`); err != nil {
			return err
		}
	}
	return nil
}

func createVersionEvidence(tx *sql.Tx) error {
	if _, err := tx.Exec(`CREATE TABLE IF NOT EXISTS version_evidence(
            key TEXT NOT NULL, version INTEGER NOT NULL, metadata TEXT NOT NULL, PRIMARY KEY(key, version))`); err != nil {
		return err
	}
	return nil
}

func indexGraphTables(tx *sql.Tx) error {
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
	return nil
}

func reindexLargeSources(tx *sql.Tx) error {
	// 旧版已保存这些文件的哈希，但全文或图谱跳过了正文；下一轮同步只补受影响区间。
	if _, err := tx.Exec(`UPDATE files SET hash='' WHERE size>? AND size<=?`, 512<<10, 2<<20); err != nil {
		return err
	}
	return nil
}
