// cleanup 负责清理项目在仓库 wiki 下的运行数据，保留整库导出产物。
package storage

import (
	"errors"
	"os"
	"path/filepath"
	"strings"

	"repo-wiki/internal/security"
)

// removeProjectData 清理仓库 wiki 下该项目自己的运行数据，保留整库导出文件。
func removeProjectData(repoRoot string) error {
	if strings.TrimSpace(repoRoot) == "" {
		return nil
	}
	info, err := os.Stat(repoRoot)
	if errors.Is(err, os.ErrNotExist) {
		return nil
	}
	if err != nil || !info.IsDir() {
		return errors.New("检查项目目录失败")
	}
	wiki := ProjectDataDir(repoRoot)
	winfo, err := os.Lstat(wiki)
	if errors.Is(err, os.ErrNotExist) {
		return nil
	}
	if err != nil || winfo.Mode()&os.ModeSymlink != 0 || !winfo.IsDir() {
		return errors.New("项目数据目录不能是符号链接")
	}
	real, err := security.ResolveInside(repoRoot, projectDataDirName)
	if err != nil {
		return errors.New("项目数据目录不合法")
	}
	entries, err := os.ReadDir(real)
	if err != nil {
		return errors.New("检查项目数据失败")
	}
	for _, entry := range entries {
		name := entry.Name()
		remove := name == "project.db" || strings.HasPrefix(name, "project.db-") ||
			strings.HasPrefix(name, "snapshot-") || name == "memory"
		if name == "knowledge" {
			if err := removeKnowledgeKinds(filepath.Join(real, name)); err != nil {
				return err
			}
			continue
		}
		if !remove {
			continue
		}
		if entry.Type()&os.ModeSymlink != 0 {
			return errors.New("项目数据不能是符号链接")
		}
		if err := os.RemoveAll(filepath.Join(real, name)); err != nil {
			return errors.New("清理项目数据失败")
		}
	}
	return nil
}

func removeKnowledgeKinds(dir string) error {
	info, err := os.Lstat(dir)
	if errors.Is(err, os.ErrNotExist) {
		return nil
	}
	if err != nil || info.Mode()&os.ModeSymlink != 0 || !info.IsDir() {
		return errors.New("项目知识目录不合法")
	}
	for _, kind := range []string{"card", "page", "memory"} {
		target := filepath.Join(dir, kind)
		kinfo, err := os.Lstat(target)
		if errors.Is(err, os.ErrNotExist) {
			continue
		}
		if err != nil || kinfo.Mode()&os.ModeSymlink != 0 {
			return errors.New("项目知识目录不合法")
		}
		if err := os.RemoveAll(target); err != nil {
			return errors.New("清理项目数据失败")
		}
	}
	return nil
}

// removeLegacyProjectDir 清理旧 data_dir/projects/<id>，拒绝符号链接逃逸。
func removeLegacyProjectDir(dataDir, projectID string) error {
	projectsDir := filepath.Join(dataDir, "projects")
	target := filepath.Join(projectsDir, projectID)
	info, err := os.Lstat(target)
	if errors.Is(err, os.ErrNotExist) {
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
	return nil
}
