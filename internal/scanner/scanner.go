// Package scanner 按统一口径遍历目录，产出源码文件清单及其哈希、大小、修改时间与语言。
package scanner

import (
	"context"
	"errors"
	"io/fs"
	"os"
	"path/filepath"
	"sort"
	"strings"

	"repo-wiki/internal/model"
)

// Options 控制扫描时的额外忽略目录与单文件大小上限。
type Options struct {
	// ExtraIgnoreDirs 是额外按目录名忽略的目录（不区分大小写）。
	ExtraIgnoreDirs []string
	// MaxFileBytes 是单文件字节上限，小于等于 0 表示不限制。
	MaxFileBytes int64
}

// Scanner 是按固定口径扫描目录的扫描器，创建后可并发重复使用。
type Scanner struct {
	maxFileBytes int64
	extraIgnore  map[string]struct{}
}

// New 用给定选项创建扫描器。
func New(opts Options) *Scanner {
	return &Scanner{
		maxFileBytes: opts.MaxFileBytes,
		extraIgnore:  extraSet(opts.ExtraIgnoreDirs),
	}
}

// Scan 返回 root 下命中的源码文件，按相对路径升序排列。
// root 不存在、无法解析或不是目录时返回错误；遍历中子条目级的权限/读取错误跳过该条目。
func (s *Scanner) Scan(root string) ([]model.FileEntry, error) {
	return s.ScanContext(context.Background(), root)
}
func (s *Scanner) ScanContext(ctx context.Context, root string) ([]model.FileEntry, error) {
	realRoot, err := resolveRoot(root)
	if err != nil {
		return nil, err
	}
	entries := make([]model.FileEntry, 0)
	_, modErr := os.Stat(filepath.Join(realRoot, "go.mod"))
	_, ignoreStorage := s.extraIgnore["storage"]
	goPackages := modErr == nil && !ignoreStorage
	walkErr := filepath.WalkDir(realRoot, func(path string, d fs.DirEntry, err error) error {
		if err != nil {
			if path == realRoot {
				return err
			}
			if d != nil && d.IsDir() {
				return fs.SkipDir
			}
			return nil
		}
		if ctx.Err() != nil {
			return ctx.Err()
		}
		if path == realRoot {
			return nil
		}
		rel, relErr := filepath.Rel(realRoot, path)
		if relErr != nil {
			return nil
		}
		rel = filepath.ToSlash(rel)
		// Go 模块的 internal 或 pkg 下可能存在同名源码包，仅允许包内直接包含的普通 Go 文件。
		if goPackages && storagePackage(rel) && d.IsDir() {
			return nil
		}
		if goPackages && storagePackage(filepath.ToSlash(filepath.Dir(rel))) {
			if d.IsDir() {
				return fs.SkipDir
			}
			if !d.Type().IsRegular() || extOf(rel) != "go" {
				return nil
			}
		}
		if d.IsDir() {
			if ignoredDirPath(d.Name(), s.extraIgnore) || IsSensitivePath(rel) || IsSensitivePath(rel+"/") {
				return fs.SkipDir
			}
			return nil
		}
		if entry, ok := s.entryOf(realRoot, path, rel); ok {
			entries = append(entries, entry)
		}
		return nil
	})
	if ctx.Err() != nil {
		return nil, ctx.Err()
	}
	if walkErr != nil {
		return nil, errors.New("遍历扫描根失败")
	}
	sort.Slice(entries, func(i, j int) bool { return entries[i].Path < entries[j].Path })
	return entries, nil
}

// resolveRoot 校验根目录并返回真实绝对路径；符号链接形式的根会解析到链接目标。
func resolveRoot(root string) (string, error) {
	if strings.TrimSpace(root) == "" {
		return "", errors.New("扫描根不能为空")
	}
	info, err := os.Stat(root)
	if err != nil {
		return "", errors.New("扫描根不存在或不可访问")
	}
	if !info.IsDir() {
		return "", errors.New("扫描根必须是目录")
	}
	realRoot, err := filepath.EvalSymlinks(root)
	if err != nil {
		return "", errors.New("扫描根无法解析")
	}
	realRoot, err = filepath.Abs(realRoot)
	if err != nil {
		return "", errors.New("扫描根无法解析")
	}
	return realRoot, nil
}

// entryOf 判定并构造单条文件记录；不符合口径或读取失败时返回 false 跳过。
func (s *Scanner) entryOf(realRoot, abs, rel string) (model.FileEntry, bool) {
	if !IsSourceExt(rel) || IsSensitivePath(rel) {
		return model.FileEntry{}, false
	}
	target, ok := s.resolveTarget(realRoot, abs)
	if !ok {
		return model.FileEntry{}, false
	}
	info, err := os.Stat(target)
	if err != nil || !info.Mode().IsRegular() {
		return model.FileEntry{}, false
	}
	if s.maxFileBytes > 0 && info.Size() > s.maxFileBytes {
		return model.FileEntry{}, false
	}
	hash, err := HashFile(target)
	if err != nil {
		return model.FileEntry{}, false
	}
	return model.FileEntry{
		Path:     rel,
		Hash:     hash,
		Size:     info.Size(),
		ModTime:  info.ModTime().UnixMilli(), // Unix 毫秒，与旧快照 mtimeMs 同单位
		Language: LanguageOf(rel),
	}, true
}

// resolveTarget 处理符号链接：目标必须在 root 内，且不落在忽略或敏感路径。
func (s *Scanner) resolveTarget(realRoot, abs string) (string, bool) {
	info, err := os.Lstat(abs)
	if err != nil {
		return "", false
	}
	if info.Mode()&os.ModeSymlink == 0 {
		return abs, true
	}
	target, err := filepath.EvalSymlinks(abs)
	if err != nil || !withinRoot(realRoot, target) {
		return "", false
	}
	rel, err := filepath.Rel(realRoot, target)
	if err != nil {
		return "", false
	}
	rel = filepath.ToSlash(rel)
	if IsSensitivePath(rel) {
		return "", false
	}
	// 只按父目录段判断忽略，避免把名为 tmp-*.go 的正常文件误当忽略目录。
	if i := strings.LastIndex(rel, "/"); i > 0 && ignoredDirPath(rel[:i], s.extraIgnore) {
		return "", false
	}
	return target, true
}

// withinRoot 判断 target 是否位于 root 之内；不能用字符串前缀，/root 会误匹配 /root-evil。
func withinRoot(root, target string) bool {
	rel, err := filepath.Rel(root, target)
	if err != nil {
		return false
	}
	return rel != ".." && !strings.HasPrefix(rel, ".."+string(filepath.Separator)) && !filepath.IsAbs(rel)
}

func storagePackage(rel string) bool {
	return rel == "internal/storage" || rel == "pkg/storage"
}
