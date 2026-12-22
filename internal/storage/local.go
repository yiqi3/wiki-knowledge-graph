// local 让 Git 钩子的同步直接按仓库内标记定位项目库，不经过全局注册表。
package storage

import (
	"errors"
	"os"
	"path/filepath"

	"repo-wiki/internal/security"
)

// OpenLocalWorkspace 依据仓库内项目标记直接打开已初始化的 wiki 项目库；
// 尚未初始化时返回 ok=false，由调用方回退到注册表流程。
func OpenLocalWorkspace(repoRoot string) (Project, *Store, bool, error) {
	layout, err := security.InspectRepoRoot(repoRoot)
	if err != nil {
		return Project{}, nil, false, nil
	}
	mainRoot := repoRoot
	if layout.IsWorktree {
		mainRoot = mainWorktreeRoot(layout.CommonDir)
		if mainRoot == "" {
			return Project{}, nil, false, nil
		}
	}
	projectID, ok, err := readProjectMarker(layout.CommonDir)
	if err != nil || !ok {
		return Project{}, nil, false, nil
	}
	p := Project{ProjectID: projectID, RepoRoot: mainRoot, MainRoot: mainRoot, Name: filepath.Base(mainRoot)}
	if _, err := os.Stat(filepath.Join(p.DataDir(), "project.db")); err != nil {
		return Project{}, nil, false, nil
	}
	if !layout.IsWorktree {
		p.WorkspaceID = projectID
		base, err := openLocalProject(p)
		if err != nil {
			return Project{}, nil, false, err
		}
		return p, base, true, nil
	}
	workspaceID, ok, err := readProjectMarker(layout.GitDir)
	if err != nil || !ok {
		return Project{}, nil, false, nil
	}
	base, err := openLocalProject(p)
	if err != nil {
		return Project{}, nil, false, err
	}
	if workspaceID == projectID {
		p.WorkspaceID = projectID
		return p, base, true, nil
	}
	p.WorkspaceID = workspaceID
	snapshot, root, err := openWorkspaceSnapshot(p, base, workspaceID)
	if err != nil {
		base.Close()
		return Project{}, nil, false, nil
	}
	snapshot.shared, base = base, nil
	p.RepoRoot = root
	return p, snapshot, true, nil
}

func openLocalProject(p Project) (*Store, error) {
	file, err := security.ResolveForWrite(p.DataDir(), "project.db")
	if err != nil {
		return nil, errors.New("项目库路径不合法")
	}
	db, err := openDatabase(file, p.ProjectID)
	if err != nil {
		return nil, err
	}
	return db, nil
}
