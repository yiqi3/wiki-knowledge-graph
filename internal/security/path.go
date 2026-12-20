// Package security 提供项目内路径与仓库根的安全校验。
package security

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
)

// ErrOutOfRoot 表示路径逃出允许的根目录。
var ErrOutOfRoot = errors.New("路径超出允许的根目录")

// ResolveInside 校验 rel 解析后仍在 root 内，并防止符号链接逃逸。
// 必须依次做清理、相对路径包含判断和真实路径判断，只做字符串前缀会被类似 /root-evil 的目录绕过。
func ResolveInside(root, rel string) (string, error) {
	if strings.TrimSpace(rel) == "" {
		return "", errors.New("路径不能为空")
	}
	if strings.ContainsRune(rel, 0) {
		return "", errors.New("路径不能包含 NUL 字节")
	}
	if filepath.IsAbs(rel) {
		return "", errors.New("只接受相对路径")
	}
	realRoot, err := filepath.EvalSymlinks(root)
	if err != nil {
		return "", fmt.Errorf("根目录不可解析: %w", err)
	}
	realRoot, err = filepath.Abs(realRoot)
	if err != nil {
		return "", err
	}
	abs := filepath.Clean(filepath.Join(realRoot, rel))
	if !inside(realRoot, abs) {
		return "", ErrOutOfRoot
	}
	realTarget, err := filepath.EvalSymlinks(abs)
	if err != nil {
		return "", err
	}
	if !inside(realRoot, realTarget) {
		return "", ErrOutOfRoot
	}
	return realTarget, nil
}

// EnsureInside 在目标尚不存在时校验其父目录解析后仍在 root 内。
func EnsureInside(root, target string) error {
	realRoot, err := filepath.EvalSymlinks(root)
	if err != nil {
		return err
	}
	abs, err := filepath.Abs(filepath.Clean(target))
	if err != nil {
		return err
	}
	if !inside(realRoot, abs) {
		return ErrOutOfRoot
	}
	// 待创建路径的父目录可能尚不存在：向上找到最近已存在的祖先再校验，
	// 否则 MkdirAll 之前会被 EvalSymlinks 的 ENOENT 挡住。
	ancestor := filepath.Dir(abs)
	for {
		resolved, err := filepath.EvalSymlinks(ancestor)
		if err == nil {
			if !inside(realRoot, resolved) {
				return ErrOutOfRoot
			}
			return nil
		}
		if !errors.Is(err, os.ErrNotExist) {
			return err
		}
		next := filepath.Dir(ancestor)
		if next == ancestor {
			return ErrOutOfRoot
		}
		ancestor = next
	}
}

// IsRepoRoot 校验 dir 是一个 Git 仓库根目录，防止把子目录当项目根。
func IsRepoRoot(dir string) error {
	real, err := filepath.EvalSymlinks(dir)
	if err != nil {
		return err
	}
	gitDir := filepath.Join(real, ".git")
	info, err := os.Stat(gitDir)
	if err != nil || !info.IsDir() {
		return fmt.Errorf("不是 Git 仓库根目录: %s", filepath.Base(real))
	}
	return nil
}

func inside(root, target string) bool {
	rel, err := filepath.Rel(root, target)
	if err != nil {
		return false
	}
	if rel == "." {
		return true
	}
	return rel != ".." && !strings.HasPrefix(rel, ".."+string(filepath.Separator)) && !filepath.IsAbs(rel)
}

// ResolveForWrite 校验待写入文件的目标路径：允许目标及其父目录尚不存在，
// 但最近已存在的祖先必须解析在 root 之内，防止经由符号链接写到根外。
func ResolveForWrite(root, rel string) (string, error) {
	if strings.TrimSpace(rel) == "" {
		return "", errors.New("路径不能为空")
	}
	if strings.ContainsRune(rel, 0) {
		return "", errors.New("路径不能包含 NUL 字节")
	}
	if filepath.IsAbs(rel) {
		return "", errors.New("只接受相对路径")
	}
	realRoot, err := filepath.EvalSymlinks(root)
	if err != nil {
		return "", fmt.Errorf("根目录不可解析: %w", err)
	}
	realRoot, err = filepath.Abs(realRoot)
	if err != nil {
		return "", err
	}
	abs := filepath.Clean(filepath.Join(realRoot, rel))
	if !inside(realRoot, abs) {
		return "", ErrOutOfRoot
	}
	if err := EnsureInside(realRoot, abs); err != nil {
		return "", err
	}
	return abs, nil
}
