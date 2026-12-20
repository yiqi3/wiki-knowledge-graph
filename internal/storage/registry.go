// registry 管理项目身份与数据目录，每个项目使用独立数据库。
package storage

import (
	"database/sql"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"time"

	"github.com/google/uuid"
	_ "modernc.org/sqlite"

	"repo-wiki/internal/security"
)

// Project 是一个已注册仓库的稳定身份。
type Project struct {
	ProjectID string `json:"project_id"`
	RepoRoot  string `json:"repo_root"`
	Name      string `json:"name"`
	CreatedAt string `json:"created_at"`
}

// Registry 保存全部项目的注册信息。
type Registry struct {
	db      *sql.DB
	dataDir string
}

// OpenRegistry 打开或创建 dataDir/registry.db。
func OpenRegistry(dataDir string) (*Registry, error) {
	if strings.TrimSpace(dataDir) == "" {
		return nil, errors.New("数据目录不能为空")
	}
	abs, err := filepath.Abs(dataDir)
	if err != nil {
		return nil, err
	}
	if err := os.MkdirAll(abs, 0o700); err != nil {
		return nil, fmt.Errorf("创建数据目录失败: %w", err)
	}
	db, err := sql.Open("sqlite", sqliteDSN(filepath.Join(abs, "registry.db")))
	if err != nil {
		return nil, fmt.Errorf("打开注册表失败: %w", err)
	}
	db.SetMaxOpenConns(1)
	if _, err := db.Exec(`CREATE TABLE IF NOT EXISTS projects(
		project_id TEXT PRIMARY KEY,
		repo_root TEXT NOT NULL UNIQUE,
		name TEXT NOT NULL,
		created_at TEXT NOT NULL)`); err != nil {
		db.Close()
		return nil, fmt.Errorf("初始化注册表失败: %w", err)
	}
	return &Registry{db: db, dataDir: abs}, nil
}

// Close 关闭注册表数据库。
func (r *Registry) Close() error {
	if r == nil || r.db == nil {
		return nil
	}
	return r.db.Close()
}

// RegisterProject 注册仓库并返回稳定身份；同一真实路径重复注册返回原身份。
func (r *Registry) RegisterProject(repoRoot string) (Project, error) {
	if strings.TrimSpace(repoRoot) == "" {
		return Project{}, errors.New("仓库路径不能为空")
	}
	real, err := filepath.EvalSymlinks(repoRoot)
	if err != nil {
		return Project{}, fmt.Errorf("仓库路径不可解析: %w", err)
	}
	real, err = filepath.Abs(real)
	if err != nil {
		return Project{}, err
	}
	if err := security.IsRepoRoot(real); err != nil {
		return Project{}, err
	}
	var existing Project
	err = r.db.QueryRow(`SELECT project_id, repo_root, name, created_at FROM projects WHERE repo_root = ?`, real).
		Scan(&existing.ProjectID, &existing.RepoRoot, &existing.Name, &existing.CreatedAt)
	if err == nil {
		return existing, nil
	}
	if !errors.Is(err, sql.ErrNoRows) {
		return Project{}, fmt.Errorf("查询注册表失败: %w", err)
	}
	p := Project{ProjectID: uuid.NewString(), RepoRoot: real, Name: filepath.Base(real), CreatedAt: time.Now().UTC().Format(time.RFC3339)}
	_, err = r.db.Exec(`INSERT INTO projects(project_id, repo_root, name, created_at) VALUES(?,?,?,?)`,
		p.ProjectID, p.RepoRoot, p.Name, p.CreatedAt)
	if err != nil {
		var again Project
		err2 := r.db.QueryRow(`SELECT project_id, repo_root, name, created_at FROM projects WHERE repo_root = ?`, real).
			Scan(&again.ProjectID, &again.RepoRoot, &again.Name, &again.CreatedAt)
		if err2 == nil {
			return again, nil
		}
		return Project{}, fmt.Errorf("注册项目失败: %w", err)
	}
	return p, nil
}

// ResolveProject 按项目标识查找项目，找不到返回明确错误。
func (r *Registry) ResolveProject(projectID string) (Project, error) {
	if _, err := uuid.Parse(projectID); err != nil {
		return Project{}, errors.New("项目标识格式不正确")
	}
	var p Project
	err := r.db.QueryRow(`SELECT project_id, repo_root, name, created_at FROM projects WHERE project_id = ?`, projectID).
		Scan(&p.ProjectID, &p.RepoRoot, &p.Name, &p.CreatedAt)
	if errors.Is(err, sql.ErrNoRows) {
		return Project{}, errors.New("项目未注册")
	}
	if err != nil {
		return Project{}, fmt.Errorf("查询注册表失败: %w", err)
	}
	return p, nil
}

// ListProjects 返回全部已注册项目。
func (r *Registry) ListProjects() ([]Project, error) {
	rows, err := r.db.Query(`SELECT project_id, repo_root, name, created_at FROM projects ORDER BY created_at, project_id`)
	if err != nil {
		return nil, fmt.Errorf("查询注册表失败: %w", err)
	}
	defer rows.Close()
	list := make([]Project, 0)
	for rows.Next() {
		var p Project
		if err := rows.Scan(&p.ProjectID, &p.RepoRoot, &p.Name, &p.CreatedAt); err != nil {
			return nil, err
		}
		list = append(list, p)
	}
	return list, rows.Err()
}

// DeleteProject 删除注册记录及该项目的独立数据目录；目录清理做路径校验，防止符号链接逃逸。
func (r *Registry) DeleteProject(projectID string) error {
	if _, err := uuid.Parse(projectID); err != nil {
		return errors.New("项目标识格式不正确")
	}
	if _, err := r.db.Exec(`DELETE FROM projects WHERE project_id = ?`, projectID); err != nil {
		return fmt.Errorf("删除注册记录失败: %w", err)
	}
	projectsDir := filepath.Join(r.dataDir, "projects")
	target := filepath.Join(projectsDir, projectID)
	info, err := os.Lstat(target)
	if errors.Is(err, os.ErrNotExist) {
		return nil
	}
	if err != nil {
		return fmt.Errorf("检查项目目录失败: %w", err)
	}
	if info.Mode()&os.ModeSymlink != 0 {
		return errors.New("项目目录不能是符号链接")
	}
	real, err := filepath.EvalSymlinks(target)
	if err != nil {
		return fmt.Errorf("解析项目目录失败: %w", err)
	}
	if err := security.EnsureInside(projectsDir, real); err != nil {
		return err
	}
	if err := os.RemoveAll(real); err != nil {
		return fmt.Errorf("清理项目数据失败: %w", err)
	}
	return nil
}
