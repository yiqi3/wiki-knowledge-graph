// registry_open 让注册表查询只读打开，写入时才建库；旧 WAL 注册表首次打开时转普通日志模式。
package storage

import (
	"database/sql"
	"errors"
	"io"
	"os"
	"path/filepath"
	"strings"
)

// OpenRegistry 打开 dataDir/registry.db；不存在时先返回空注册表，写入时才创建。
func OpenRegistry(dataDir string) (*Registry, error) {
	if strings.TrimSpace(dataDir) == "" {
		return nil, errors.New("数据目录不能为空")
	}
	abs, err := filepath.Abs(dataDir)
	if err != nil {
		return nil, errors.New("数据目录不合法")
	}
	r := &Registry{dataDir: abs}
	file := filepath.Join(abs, "registry.db")
	if _, err := os.Stat(file); err != nil {
		if errors.Is(err, os.ErrNotExist) {
			return r, nil
		}
		return nil, errors.New("读取注册表失败")
	}
	if registryIsWAL(file) {
		migrateRegistryJournal(file)
	}
	db, err := sql.Open("sqlite", sqliteDSNWith(file, "", true))
	if err != nil {
		return nil, errors.New("打开注册表失败")
	}
	db.SetMaxOpenConns(1)
	r.db = db
	return r, nil
}

// registryIsWAL 读取 SQLite 文件头判断日志模式，避免为判断模式而先打开数据库。
func registryIsWAL(file string) bool {
	f, err := os.Open(file)
	if err != nil {
		return false
	}
	defer f.Close()
	var hdr [100]byte
	if _, err := io.ReadFull(f, hdr[:]); err != nil {
		return false
	}
	return hdr[18] == 2 || hdr[19] == 2
}

// migrateRegistryJournal 一次性把旧 WAL 注册表转为 DELETE 日志模式，之后只读打开不再生成附属文件。
func migrateRegistryJournal(file string) {
	db, err := sql.Open("sqlite", sqliteDSNWith(file, "DELETE", false))
	if err != nil {
		return
	}
	defer db.Close()
	db.SetMaxOpenConns(1)
	_, _ = db.Exec(`PRAGMA journal_mode=DELETE`)
}

// query 返回当前可用的只读连接；写连接已打开时优先使用它，避免读到旧快照。
func (r *Registry) query() *sql.DB {
	r.mu.Lock()
	defer r.mu.Unlock()
	if r.writeDB != nil {
		return r.writeDB
	}
	return r.db
}

// writable 按需创建数据目录与注册表，并初始化 projects 表；普通查询不会走到这里。
func (r *Registry) writable() (*sql.DB, error) {
	r.mu.Lock()
	defer r.mu.Unlock()
	if r.writeDB != nil {
		return r.writeDB, nil
	}
	if err := os.MkdirAll(r.dataDir, 0o700); err != nil {
		return nil, errors.New("创建数据目录失败")
	}
	if r.db != nil {
		_ = r.db.Close()
		r.db = nil
	}
	file := filepath.Join(r.dataDir, "registry.db")
	db, err := sql.Open("sqlite", sqliteDSNWith(file, "DELETE", false))
	if err != nil {
		return nil, errors.New("打开注册表失败")
	}
	db.SetMaxOpenConns(1)
	if err := initializeSQLite(file, func() error {
		_, err := db.Exec(`CREATE TABLE IF NOT EXISTS projects(
		project_id TEXT PRIMARY KEY,
		repo_root TEXT NOT NULL UNIQUE,
		name TEXT NOT NULL,
		created_at TEXT NOT NULL)`)
		return err
	}); err != nil {
		_ = db.Close()
		return nil, errors.New("初始化注册表失败")
	}
	r.writeDB = db
	return db, nil
}
