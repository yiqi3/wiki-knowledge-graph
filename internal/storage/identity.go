// identity 在仓库 Git 公共元数据目录持久化稳定项目标识，使身份不依赖路径或远程地址。
package storage

import (
	"errors"
	"os"
	"path/filepath"
	"strings"

	"github.com/google/uuid"

	"repo-wiki/internal/security"
)

const projectMarkerName = "repo-wiki-project-id"

var errProjectNotFound = errors.New("项目未注册")

// readProjectMarker 读取共享元数据目录中的稳定标识；标识损坏按无标识处理。
func readProjectMarker(commonDir string) (string, bool, error) {
	path, err := projectMarkerPath(commonDir)
	if err != nil {
		return "", false, err
	}
	info, err := os.Lstat(path)
	if errors.Is(err, os.ErrNotExist) {
		return "", false, nil
	}
	if err != nil {
		return "", false, errors.New("读取仓库项目标识失败")
	}
	if info.Mode()&os.ModeSymlink != 0 || !info.Mode().IsRegular() {
		return "", false, errors.New("仓库项目标识文件不合法")
	}
	data, err := os.ReadFile(path)
	if err != nil || len(data) > 128 {
		return "", false, errors.New("读取仓库项目标识失败")
	}
	id := strings.TrimSpace(string(data))
	if _, err := uuid.Parse(id); err != nil {
		return "", false, nil
	}
	return id, true, nil
}

// claimProjectMarker 原子抢占稳定标识：已存在有效标识时返回其值，由调用方决定复用或覆盖。
func claimProjectMarker(commonDir, projectID string) (string, error) {
	path, err := projectMarkerPath(commonDir)
	if err != nil {
		return "", err
	}
	if info, err := os.Lstat(path); err == nil && info.Mode()&os.ModeSymlink != 0 {
		return "", errors.New("仓库项目标识文件不合法")
	}
	f, err := os.OpenFile(path, os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0o600)
	if err == nil {
		_, werr := f.WriteString(projectID + "\n")
		cerr := f.Close()
		if werr != nil || cerr != nil {
			_ = os.Remove(path)
			return "", errors.New("写入仓库项目标识失败")
		}
		return projectID, nil
	}
	if !errors.Is(err, os.ErrExist) {
		return "", errors.New("写入仓库项目标识失败")
	}
	existing, ok, rerr := readProjectMarker(commonDir)
	if rerr != nil {
		return "", rerr
	}
	if ok {
		return existing, nil
	}
	// 已有标识损坏：覆盖为当前项目。
	if err := writeProjectMarker(commonDir, projectID); err != nil {
		return "", err
	}
	return projectID, nil
}

// writeProjectMarker 原子写入稳定标识；目标为符号链接时拒绝，避免写到仓库外。
func writeProjectMarker(commonDir, projectID string) error {
	path, err := projectMarkerPath(commonDir)
	if err != nil {
		return err
	}
	if info, err := os.Lstat(path); err == nil && info.Mode()&os.ModeSymlink != 0 {
		return errors.New("仓库项目标识文件不合法")
	}
	tmp, err := os.CreateTemp(commonDir, ".repo-wiki-project-id-*")
	if err != nil {
		return errors.New("写入仓库项目标识失败")
	}
	tmpName := tmp.Name()
	defer os.Remove(tmpName)
	if _, err := tmp.WriteString(projectID + "\n"); err != nil {
		tmp.Close()
		return errors.New("写入仓库项目标识失败")
	}
	if err := tmp.Chmod(0o600); err != nil {
		tmp.Close()
		return errors.New("写入仓库项目标识失败")
	}
	if err := tmp.Close(); err != nil {
		return errors.New("写入仓库项目标识失败")
	}
	if err := os.Rename(tmpName, path); err != nil {
		return errors.New("写入仓库项目标识失败")
	}
	return nil
}

// clearProjectMarker 仅在标识仍指向被删除项目时移除，避免误删其他项目标识。
func clearProjectMarker(repoRoot, projectID string) error {
	layout, err := security.InspectRepoRoot(repoRoot)
	if err != nil {
		return nil
	}
	id, ok, err := readProjectMarker(layout.CommonDir)
	if err != nil || !ok || id != projectID {
		return nil
	}
	path, err := projectMarkerPath(layout.CommonDir)
	if err != nil {
		return err
	}
	info, err := os.Lstat(path)
	if errors.Is(err, os.ErrNotExist) {
		return nil
	}
	if err != nil {
		return errors.New("清理仓库项目标识失败")
	}
	if info.Mode()&os.ModeSymlink != 0 || !info.Mode().IsRegular() {
		return errors.New("仓库项目标识文件不合法")
	}
	if err := os.Remove(path); err != nil && !errors.Is(err, os.ErrNotExist) {
		return errors.New("清理仓库项目标识失败")
	}
	return nil
}

func projectMarkerPath(commonDir string) (string, error) {
	path := filepath.Join(commonDir, projectMarkerName)
	if err := security.EnsureInside(commonDir, path); err != nil {
		return "", errors.New("仓库元数据目录不合法")
	}
	return path, nil
}
