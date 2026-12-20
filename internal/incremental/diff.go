// diff 按文件哈希比对本次扫描结果与已入库记录，分出新增、修改、未变与删除。
package incremental

import (
	"path/filepath"
	"strings"

	"repo-wiki/internal/model"
)

// changeSet 是本次扫描相对已入库记录的差异分组。
type changeSet struct {
	entries   []model.FileEntry
	added     []model.FileEntry
	modified  []model.FileEntry
	removed   []string
	refreshed []model.FileEntry
	unchanged int
}

// classify 按路径与哈希比对；哈希相同视为未变，不读文件也不重解析图谱。
func classify(stored, entries []model.FileEntry) changeSet {
	known := make(map[string]model.FileEntry, len(stored))
	for _, f := range stored {
		if p := normalizePath(f.Path); p != "" {
			known[p] = f
		}
	}
	set := changeSet{entries: make([]model.FileEntry, 0, len(entries))}
	seen := make(map[string]bool, len(entries))
	for _, raw := range entries {
		path := normalizePath(raw.Path)
		if path == "" || seen[path] {
			continue
		}
		seen[path] = true
		f := raw
		f.Path = path
		set.entries = append(set.entries, f)
		old, ok := known[path]
		if !ok {
			set.added = append(set.added, f)
			continue
		}
		if old.Hash == f.Hash && f.Hash != "" {
			if old != f {
				set.refreshed = append(set.refreshed, f)
			}
			set.unchanged++
			continue
		}
		set.modified = append(set.modified, f)
	}
	for _, f := range stored {
		path := normalizePath(f.Path)
		if path != "" && !seen[path] {
			set.removed = append(set.removed, path)
		}
	}
	return set
}

// normalizePath 统一为正斜杠相对路径；越界或非相对路径返回空串，避免入库。
func normalizePath(p string) string {
	if !filepath.IsLocal(p) {
		return ""
	}
	p = filepath.ToSlash(filepath.Clean(filepath.FromSlash(p)))
	if p == "." || p == ".." || strings.HasPrefix(p, "../") || strings.HasPrefix(p, "/") {
		return ""
	}
	return p
}
