// layout 定义项目数据位于仓库根 wiki 目录，并负责旧数据迁移与清理。
package storage

import (
	"errors"
	"io/fs"
	"os"
	"path/filepath"
	"strings"

	"repo-wiki/internal/security"
)

const projectDataDirName = "wiki"

// ProjectDataDir 返回项目数据目录：仓库根下 wiki。
func ProjectDataDir(repoRoot string) string { return filepath.Join(repoRoot, projectDataDirName) }

func (p Project) mainRoot() string {
	if p.MainRoot != "" {
		return p.MainRoot
	}
	return p.RepoRoot
}

// DataDir 返回项目运行数据目录；Worktree 共享主仓库目录。
func (p Project) DataDir() string { return ProjectDataDir(p.mainRoot()) }

// KnowledgeDir 返回项目知识目录。
func (p Project) KnowledgeDir() string { return filepath.Join(p.DataDir(), "knowledge") }

// MemoryDir 返回项目长期记忆目录。
func (p Project) MemoryDir() string { return filepath.Join(p.DataDir(), "memory") }

// ProjectKnowledgeDir 返回项目知识目录。
func ProjectKnowledgeDir(repoRoot string) string {
	return filepath.Join(ProjectDataDir(repoRoot), "knowledge")
}

// ProjectMemoryDir 返回项目记忆目录。
func ProjectMemoryDir(repoRoot string) string {
	return filepath.Join(ProjectDataDir(repoRoot), "memory")
}

func ensureProjectDataDir(repoRoot string) (string, error) {
	info, err := os.Stat(repoRoot)
	if err != nil || !info.IsDir() {
		return "", errors.New("项目仓库目录不存在")
	}
	dir := ProjectDataDir(repoRoot)
	if err := security.EnsureInside(repoRoot, dir); err != nil {
		return "", errors.New("项目数据目录不合法")
	}
	if err := os.MkdirAll(dir, 0o700); err != nil {
		return "", errors.New("创建项目数据目录失败")
	}
	return dir, nil
}

// migrateLegacyProjectData 把旧 data_dir/projects/<id> 迁入仓库 wiki；目标已存在时不覆盖。
func migrateLegacyProjectData(dataDir, projectID, repoRoot string) error {
	legacy := filepath.Join(dataDir, "projects", projectID)
	info, err := os.Lstat(legacy)
	if errors.Is(err, os.ErrNotExist) {
		return nil
	}
	if err != nil || info.Mode()&os.ModeSymlink != 0 || !info.IsDir() {
		return errors.New("旧项目数据目录不合法")
	}
	target, err := ensureProjectDataDir(repoRoot)
	if err != nil {
		return err
	}
	if entries, err := os.ReadDir(legacy); err == nil {
		for _, entry := range entries {
			name := entry.Name()
			if name == "knowledge" || name == "memory" {
				if err := mergeDir(filepath.Join(legacy, name), filepath.Join(target, name)); err != nil {
					return err
				}
				continue
			}
			if name == "project.db" || (strings.HasPrefix(name, "snapshot-") && strings.HasSuffix(name, ".db")) {
				if err := migrateDBGroup(legacy, target, name); err != nil {
					return err
				}
			}
		}
	}
	return removeLegacyProjectDir(dataDir, projectID)
}

func mergeDir(src, dst string) error {
	info, err := os.Lstat(src)
	if errors.Is(err, os.ErrNotExist) {
		return nil
	}
	if err != nil || info.Mode()&os.ModeSymlink != 0 || !info.IsDir() {
		return errors.New("旧项目数据目录不合法")
	}
	if err := os.MkdirAll(dst, 0o700); err != nil {
		return errors.New("创建项目数据目录失败")
	}
	entries, err := os.ReadDir(src)
	if err != nil {
		return errors.New("读取旧项目数据失败")
	}
	for _, entry := range entries {
		from, to := filepath.Join(src, entry.Name()), filepath.Join(dst, entry.Name())
		if entry.IsDir() {
			if _, err := os.Lstat(to); errors.Is(err, os.ErrNotExist) {
				if err := os.Rename(from, to); err != nil {
					return moveDir(from, to)
				}
				continue
			}
			if err := mergeDir(from, to); err != nil {
				return err
			}
			continue
		}
		if entry.Type()&fs.ModeSymlink != 0 {
			return errors.New("旧项目数据包含链接")
		}
		if err := moveIfAbsent(from, to); err != nil {
			return err
		}
	}
	return os.Remove(src)
}

// migrateDBGroup 整组迁移数据库主文件与 WAL/SHM 附属文件；目标已有主库时丢弃旧副本。
func migrateDBGroup(legacy, target, name string) error {
	dst := filepath.Join(target, name)
	if _, err := os.Lstat(dst); errors.Is(err, os.ErrNotExist) {
		if err := moveIfAbsent(filepath.Join(legacy, name), dst); err != nil {
			return err
		}
		for _, suffix := range []string{"-wal", "-shm"} {
			if _, err := os.Lstat(filepath.Join(legacy, name+suffix)); err == nil {
				if err := moveIfAbsent(filepath.Join(legacy, name+suffix), dst+suffix); err != nil {
					return err
				}
			}
		}
		return nil
	} else if err != nil {
		return errors.New("检查项目数据失败")
	}
	for _, suffix := range []string{"", "-wal", "-shm"} {
		_ = os.Remove(filepath.Join(legacy, name+suffix))
	}
	return nil
}

func moveIfAbsent(src, dst string) error {
	if _, err := os.Lstat(dst); err == nil {
		_ = os.Remove(src)
		return nil
	} else if !errors.Is(err, os.ErrNotExist) {
		return errors.New("检查项目数据失败")
	}
	if err := os.Rename(src, dst); err == nil {
		return nil
	}
	return copyThenRemove(src, dst)
}

func moveDir(src, dst string) error {
	if err := os.MkdirAll(dst, 0o700); err != nil {
		return errors.New("迁移项目数据失败")
	}
	return mergeDir(src, dst)
}

func copyThenRemove(src, dst string) error {
	in, err := os.Open(src)
	if err != nil {
		return errors.New("迁移项目数据失败")
	}
	defer in.Close()
	tmp, err := os.CreateTemp(filepath.Dir(dst), ".rw-migrate-*")
	if err != nil {
		return errors.New("迁移项目数据失败")
	}
	name := tmp.Name()
	defer os.Remove(name)
	if _, err := tmp.ReadFrom(in); err != nil {
		tmp.Close()
		return errors.New("迁移项目数据失败")
	}
	if err := tmp.Close(); err != nil {
		return errors.New("迁移项目数据失败")
	}
	if err := os.Rename(name, dst); err != nil {
		return errors.New("迁移项目数据失败")
	}
	_ = os.Remove(src)
	return nil
}
