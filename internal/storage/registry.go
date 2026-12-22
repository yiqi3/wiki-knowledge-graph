// registry 管理项目身份与数据目录，每个项目使用独立数据库。
package storage

import (
	"database/sql"
	"errors"
	"sync"

	"github.com/google/uuid"
)

// Project 是一个已注册仓库的稳定身份。
type Project struct {
	WorkspaceID string `json:"workspace_id,omitempty"`
	ProjectID   string `json:"project_id"`
	RepoRoot    string `json:"repo_root"`
	Name        string `json:"name"`
	CreatedAt   string `json:"created_at"`
	MainRoot    string `json:"-"`
}

// Registry 保存全部项目的注册信息。
type Registry struct {
	db      *sql.DB
	writeDB *sql.DB
	dataDir string
	mu      sync.Mutex
}

// Close 关闭注册表数据库。
func (r *Registry) Close() error {
	if r == nil {
		return nil
	}
	var errs []error
	if r.db != nil {
		errs = append(errs, r.db.Close())
	}
	if r.writeDB != nil {
		errs = append(errs, r.writeDB.Close())
	}
	return errors.Join(errs...)
}

// ResolveProject 按项目标识查找项目，找不到返回明确错误。
func (r *Registry) ResolveProject(projectID string) (Project, error) {
	if _, err := uuid.Parse(projectID); err != nil {
		return Project{}, errors.New("项目标识格式不正确")
	}
	db := r.query()
	if db == nil {
		return Project{}, errors.New("项目未注册")
	}
	var p Project
	err := db.QueryRow(`SELECT project_id, repo_root, name, created_at FROM projects WHERE project_id = ?`, projectID).
		Scan(&p.ProjectID, &p.RepoRoot, &p.Name, &p.CreatedAt)
	if errors.Is(err, sql.ErrNoRows) {
		return Project{}, errors.New("项目未注册")
	}
	if err != nil {
		return Project{}, errors.New("查询注册表失败")
	}
	p.MainRoot = p.RepoRoot
	return p, nil
}

// ListProjects 返回全部已注册项目。
func (r *Registry) ListProjects() ([]Project, error) {
	db := r.query()
	if db == nil {
		return []Project{}, nil
	}
	rows, err := db.Query(`SELECT project_id, repo_root, name, created_at FROM projects ORDER BY created_at, project_id`)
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
	for i := range list {
		list[i].MainRoot = list[i].RepoRoot
	}
	return list, nil
}

// DeleteProject 删除注册记录及该项目的独立数据目录；目录清理做路径校验，防止符号链接逃逸。
func (r *Registry) DeleteProject(projectID string) error {
	if _, err := uuid.Parse(projectID); err != nil {
		return errors.New("项目标识格式不正确")
	}
	db, err := r.writable()
	if err != nil {
		return err
	}
	existing, err := r.projectByID(projectID)
	if err != nil && !errors.Is(err, errProjectNotFound) {
		return err
	}
	if _, err := db.Exec(`DELETE FROM projects WHERE project_id = ?`, projectID); err != nil {
		return errors.New("删除注册记录失败")
	}
	if err := removeLegacyProjectDir(r.dataDir, projectID); err != nil {
		return err
	}
	if existing.ProjectID != "" {
		if err := removeProjectData(existing.RepoRoot); err != nil {
			return err
		}
		return clearProjectMarker(existing.RepoRoot, projectID)
	}
	return nil
}
