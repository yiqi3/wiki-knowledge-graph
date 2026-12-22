package storage

import (
	"errors"
	"os"
	"path/filepath"

	"github.com/google/uuid"

	"repo-wiki/internal/security"
)

var errWorkspace = errors.New("工作区未注册或已不属于当前项目，请从本地重新初始化")

// 主工作区沿用项目库。关联工作区的标记位于独立的管理目录，移动工作区后可重新绑定。
func (r *Registry) RegisterWorkspace(root string) (Project, error) {
	p, err := r.RegisterProject(root)
	if err != nil {
		return Project{}, err
	}
	real, err := filepath.Abs(root)
	if err != nil {
		return Project{}, errWorkspace
	}
	real, err = filepath.EvalSymlinks(real)
	if err != nil {
		return Project{}, errWorkspace
	}
	p.WorkspaceID = p.ProjectID
	layout, err := security.InspectRepoRoot(real)
	if err != nil {
		return Project{}, errWorkspace
	}
	if !layout.IsWorktree {
		return p, nil
	}
	if !validLinked(p, layout) {
		return Project{}, errWorkspace
	}
	id, err := claimProjectMarker(layout.GitDir, uuid.NewString())
	if err != nil || id == p.ProjectID {
		return Project{}, errWorkspace
	}
	s, err := OpenProjectStore(r.dataDir, p.ProjectID)
	if err != nil {
		return Project{}, errWorkspace
	}
	defer s.Close()
	if err := s.EnsureWorkspace(id, real); err != nil {
		return Project{}, errWorkspace
	}
	p.MainRoot = p.RepoRoot
	p.WorkspaceID, p.RepoRoot = id, real
	return p, nil
}

func validLinked(p Project, layout security.GitLayout) bool {
	if !layout.IsWorktree {
		return false
	}
	main, err := security.InspectRepoRoot(p.RepoRoot)
	if err != nil {
		return false
	}
	a, err := os.Stat(main.CommonDir)
	if err != nil {
		return false
	}
	b, err := os.Stat(layout.CommonDir)
	if err != nil || !os.SameFile(a, b) {
		return false
	}
	if security.EnsureInside(layout.CommonDir, layout.GitDir) != nil {
		return false
	}
	marker, ok, err := readProjectMarker(main.CommonDir)
	return err == nil && ok && marker == p.ProjectID
}

// 客户端只能传注册过的标识。使用前复核 Git 回链和项目标记，避免目录被替换后继续读取。
func OpenWorkspace(dataDir, projectID, id string) (Project, *Store, error) {
	reg, err := OpenRegistry(dataDir)
	if err != nil {
		return Project{}, nil, err
	}
	defer reg.Close()
	p, err := reg.ResolveProject(projectID)
	if err != nil {
		return Project{}, nil, err
	}
	base, err := OpenProjectStore(reg.dataDir, projectID)
	if err != nil {
		return Project{}, nil, errors.New("打开项目库失败")
	}
	p.WorkspaceID = projectID
	if id == "" || id == projectID {
		return p, base, nil
	}
	defer func() {
		if base != nil {
			base.Close()
		}
	}()
	parsed, err := uuid.Parse(id)
	if err != nil || parsed.String() != id {
		return Project{}, nil, errWorkspace
	}
	snapshot, root, err := openWorkspaceSnapshot(p, base, id)
	if err != nil {
		return Project{}, nil, err
	}
	snapshot.shared, base = base, nil
	p.WorkspaceID, p.RepoRoot = id, root
	return p, snapshot, nil
}

// openWorkspaceSnapshot 复核工作区回链与标记后打开独立快照，避免目录被替换后继续读取。
func openWorkspaceSnapshot(p Project, base *Store, id string) (*Store, string, error) {
	var root string
	if err := base.db.QueryRow("SELECT path FROM workspaces WHERE workspace_id=?", id).Scan(&root); err != nil {
		return nil, "", errWorkspace
	}
	layout, err := security.InspectRepoRoot(root)
	if err != nil || !validLinked(p, layout) {
		return nil, "", errWorkspace
	}
	marker, ok, err := readProjectMarker(layout.GitDir)
	if err != nil || !ok || marker != id {
		return nil, "", errWorkspace
	}
	file, err := security.ResolveForWrite(p.DataDir(), "snapshot-"+id+".db")
	if err != nil {
		return nil, "", errWorkspace
	}
	snapshot, err := openDatabase(file, p.ProjectID)
	if err != nil {
		return nil, "", errors.New("打开工作区快照失败")
	}
	return snapshot, root, nil
}

func (s *Store) Shared() *Store {
	if s.shared != nil {
		return s.shared.WithContext(s.Context())
	}
	return s
}
