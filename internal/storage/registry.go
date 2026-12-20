// registry 管理项目身份与数据目录，每个项目使用独立数据库。
package storage

import (
	"database/sql"
	"errors"
	"os"
	"path/filepath"
	"strings"

	"github.com/google/uuid"

	"repo-wiki/internal/security"
)

// Project 是一个已注册仓库的稳定身份。
type Project struct {
	WorkspaceID string `json:"workspace_id,omitempty"`
	ProjectID   string `json:"project_id"`
	RepoRoot    string `json:"repo_root"`
	Name        string `json:"name"`
	CreatedAt   string `json:"created_at"`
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
		return nil, errors.New("数据目录不合法")
	}
	if err := os.MkdirAll(abs, 0o700); err != nil {
		return nil, errors.New("创建数据目录失败")
	}
	file := filepath.Join(abs, "registry.db")
	db, err := sql.Open("sqlite", sqliteDSN(file))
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
		db.Close()
		return nil, errors.New("初始化注册表失败")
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
		return Project{}, errors.New("查询注册表失败")
	}
	return p, nil
}

// ListProjects 返回全部已注册项目。
func (r *Registry) ListProjects() ([]Project, error) {
	rows, err := r.db.Query(`SELECT project_id, repo_root, name, created_at FROM projects ORDER BY created_at, project_id`)
	if err != nil {
		return nil, errors.New("查询注册表失败")
	}
	defer rows.Close()
	list := make([]Project, 0)
	for rows.Next() {
		var p Project
		if err := rows.Scan(&p.ProjectID, &p.RepoRoot, &p.Name, &p.CreatedAt); err != nil {
			return nil, errors.New("查询注册表失败")
		}
		list = append(list, p)
	}
	if err := rows.Err(); err != nil {
		return nil, errors.New("查询注册表失败")
	}
	return list, nil
}

// DeleteProject 删除注册记录及该项目的独立数据目录；目录清理做路径校验，防止符号链接逃逸。
func (r *Registry) DeleteProject(projectID string) error {
	if _, err := uuid.Parse(projectID); err != nil {
		return errors.New("项目标识格式不正确")
	}
	existing, err := r.projectByID(projectID)
	if err != nil && !errors.Is(err, errProjectNotFound) {
		return err
	}
	if _, err := r.db.Exec(`DELETE FROM projects WHERE project_id = ?`, projectID); err != nil {
		return errors.New("删除注册记录失败")
	}
	projectsDir := filepath.Join(r.dataDir, "projects")
	target := filepath.Join(projectsDir, projectID)
	info, err := os.Lstat(target)
	if errors.Is(err, os.ErrNotExist) {
		if existing.ProjectID != "" {
			return clearProjectMarker(existing.RepoRoot, projectID)
		}
		return nil
	}
	if err != nil {
		return errors.New("检查项目目录失败")
	}
	if info.Mode()&os.ModeSymlink != 0 {
		return errors.New("项目目录不能是符号链接")
	}
	real, err := filepath.EvalSymlinks(target)
	if err != nil {
		return errors.New("解析项目目录失败")
	}
	if err := security.EnsureInside(projectsDir, real); err != nil {
		return err
	}
	if err := os.RemoveAll(real); err != nil {
		return errors.New("清理项目数据失败")
	}
	if existing.ProjectID != "" {
		return clearProjectMarker(existing.RepoRoot, projectID)
	}
	return nil
}
