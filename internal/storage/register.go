// register 实现项目注册与路径刷新：按稳定标识归并 Worktree、移动后的仓库与旧数据。
package storage

import (
	"database/sql"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"time"

	"github.com/google/uuid"

	"repo-wiki/internal/security"
)

// RegisterProject 注册仓库并返回稳定身份；Worktree 与移动后的仓库复用同一身份。
func (r *Registry) RegisterProject(repoRoot string) (Project, error) {
	if strings.TrimSpace(repoRoot) == "" {
		return Project{}, errors.New("仓库路径不能为空")
	}
	if _, err := r.writable(); err != nil {
		return Project{}, err
	}
	real, err := filepath.EvalSymlinks(repoRoot)
	if err != nil {
		return Project{}, errors.New("仓库路径不可解析")
	}
	real, err = filepath.Abs(real)
	if err != nil {
		return Project{}, errors.New("仓库路径不可解析")
	}
	layout, err := security.InspectRepoRoot(real)
	if err != nil {
		return Project{}, errors.New("不是 Git 仓库根目录")
	}
	markerID, hasMarker, err := readProjectMarker(layout.CommonDir)
	if err != nil {
		return Project{}, err
	}
	if hasMarker {
		existing, err := r.projectByID(markerID)
		if err == nil {
			return r.refreshRepoRoot(existing, real, layout.IsWorktree)
		}
		if !errors.Is(err, errProjectNotFound) {
			return Project{}, err
		}
		// 标识指向已不存在的项目时按新项目处理，并覆盖失效标识。
	}
	existing, err := r.projectByRoot(real)
	if err == nil {
		// 兼容旧数据：按 repo_root 命中后补写稳定标识，后续移动仍可复用身份。
		if err := writeProjectMarker(layout.CommonDir, existing.ProjectID); err != nil {
			return Project{}, err
		}
		return existing, nil
	}
	if !errors.Is(err, errProjectNotFound) {
		return Project{}, err
	}
	// 旧数据只有主工作区路径时，Worktree 通过公共元数据目录反推主工作区匹配。
	if layout.IsWorktree {
		if mainRoot := mainWorktreeRoot(layout.CommonDir); mainRoot != "" {
			legacy, err := r.projectByRoot(mainRoot)
			if err == nil {
				if err := writeProjectMarker(layout.CommonDir, legacy.ProjectID); err != nil {
					return Project{}, err
				}
				return legacy, nil
			}
			if !errors.Is(err, errProjectNotFound) {
				return Project{}, err
			}
		}
	}
	// 首次由 Worktree 注册时优先记录主工作区路径，避免项目根落在临时工作区。
	root := real
	if layout.IsWorktree {
		if mainRoot := mainWorktreeRoot(layout.CommonDir); mainRoot != "" {
			root = mainRoot
		}
	}
	p := Project{ProjectID: uuid.NewString(), RepoRoot: root, MainRoot: root, Name: filepath.Base(root), CreatedAt: time.Now().UTC().Format(time.RFC3339)}
	_, err = r.writeDB.Exec(`INSERT INTO projects(project_id, repo_root, name, created_at) VALUES(?,?,?,?)`,
		p.ProjectID, p.RepoRoot, p.Name, p.CreatedAt)
	if err != nil {
		// 并发注册冲突时取回已落库项目并补写标识。
		again, err2 := r.projectByRoot(real)
		if err2 == nil {
			if err := writeProjectMarker(layout.CommonDir, again.ProjectID); err != nil {
				return Project{}, err
			}
			return again, nil
		}
		return Project{}, errors.New("注册项目失败")
	}
	claimed, err := claimProjectMarker(layout.CommonDir, p.ProjectID)
	if err != nil {
		_, _ = r.writeDB.Exec(`DELETE FROM projects WHERE project_id = ?`, p.ProjectID)
		return Project{}, err
	}
	if claimed != p.ProjectID {
		// 并发注册时另一实例先写入标识：复用其项目，撤销本次新建记录。
		winner, err := r.projectByID(claimed)
		if err == nil {
			_, _ = r.writeDB.Exec(`DELETE FROM projects WHERE project_id = ?`, p.ProjectID)
			return winner, nil
		}
		if !errors.Is(err, errProjectNotFound) {
			return Project{}, err
		}
		// 标识指向已不存在的项目：覆盖为本次新建项目。
		if err := writeProjectMarker(layout.CommonDir, p.ProjectID); err != nil {
			_, _ = r.writeDB.Exec(`DELETE FROM projects WHERE project_id = ?`, p.ProjectID)
			return Project{}, err
		}
	}
	return p, nil
}

// mainWorktreeRoot 从 Worktree 的公共目录反推主工作区路径；无法确定时返回空。
func mainWorktreeRoot(commonDir string) string {
	if filepath.Base(commonDir) != ".git" {
		return ""
	}
	root := filepath.Dir(commonDir)
	if _, err := os.Stat(filepath.Join(root, ".git")); err != nil {
		return ""
	}
	return root
}

func (r *Registry) projectByID(projectID string) (Project, error) {
	var p Project
	err := r.query().QueryRow(`SELECT project_id, repo_root, name, created_at FROM projects WHERE project_id = ?`, projectID).
		Scan(&p.ProjectID, &p.RepoRoot, &p.Name, &p.CreatedAt)
	if errors.Is(err, sql.ErrNoRows) {
		return Project{}, errProjectNotFound
	}
	if err != nil {
		return Project{}, errors.New("查询注册表失败")
	}
	return p, nil
}

func (r *Registry) projectByRoot(repoRoot string) (Project, error) {
	var p Project
	err := r.query().QueryRow(`SELECT project_id, repo_root, name, created_at FROM projects WHERE repo_root = ?`, repoRoot).
		Scan(&p.ProjectID, &p.RepoRoot, &p.Name, &p.CreatedAt)
	if errors.Is(err, sql.ErrNoRows) {
		return Project{}, errProjectNotFound
	}
	if err != nil {
		return Project{}, errors.New("查询注册表失败")
	}
	return p, nil
}

// refreshRepoRoot 仅在主工作区注册时更新路径；Worktree 不覆盖已记录的主工作区路径。
func (r *Registry) refreshRepoRoot(existing Project, real string, isWorktree bool) (Project, error) {
	if isWorktree || existing.RepoRoot == real {
		return existing, nil
	}
	name := filepath.Base(real)
	if _, err := r.writeDB.Exec(`UPDATE projects SET repo_root = ?, name = ? WHERE project_id = ?`,
		real, name, existing.ProjectID); err != nil {
		return Project{}, errors.New("更新项目路径失败")
	}
	existing.RepoRoot = real
	existing.MainRoot = real
	existing.Name = name
	return existing, nil
}
