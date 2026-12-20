package scanner

import (
	"context"
	"os"
	"path"
	"path/filepath"
	"sort"

	"repo-wiki/internal/gitdiff"
	"repo-wiki/internal/model"
	"repo-wiki/internal/security"
)

type Stats struct {
	Mode   string `json:"mode"`
	Reused int    `json:"reused"`
	Hashed int    `json:"hashed"`
}

// Git 给出完整路径集合，避免只依赖本次差异而漏掉上次未提交、随后被撤销的更改。
func (s *Scanner) ScanIncremental(ctx context.Context, root string, previous []model.FileEntry) ([]model.FileEntry, Stats, error) {
	if err := ctx.Err(); err != nil {
		return nil, Stats{}, err
	}
	root, err := resolveRoot(root)
	if err != nil {
		return nil, Stats{}, err
	}
	paths, err := gitdiff.Index(ctx, root)
	if err != nil {
		entries, err := s.ScanContext(ctx, root)
		return entries, Stats{Mode: "walk", Hashed: len(entries)}, err
	}
	known := make(map[string]model.FileEntry, len(previous))
	for _, f := range previous {
		known[f.Path] = f
	}
	stats := Stats{Mode: "git"}
	_, modErr := os.Stat(filepath.Join(root, "go.mod"))
	entries := make([]model.FileEntry, 0, len(previous))
	for rel, oid := range paths {
		if err := ctx.Err(); err != nil {
			return nil, Stats{}, err
		}
		if !s.acceptPath(rel, modErr == nil) {
			continue
		}
		f := known[rel]
		if oid != "" && f.GitOID == oid && f.Hash != "" && (s.maxFileBytes <= 0 || f.Size <= s.maxFileBytes) {
			stats.Reused++
		} else {
			var ok bool
			f, ok = s.readPath(root, rel, oid)
			if !ok {
				continue
			}
			stats.Hashed++
		}
		entries = append(entries, f)
	}
	sort.Slice(entries, func(i, j int) bool { return entries[i].Path < entries[j].Path })
	return entries, stats, nil
}

func (s *Scanner) acceptPath(rel string, goModule bool) bool {
	if !IsSourceExt(rel) || IsSensitivePath(rel) {
		return false
	}
	dir := path.Dir(rel)
	if goModule && storagePackage(dir) {
		_, skip := s.extraIgnore["storage"]
		return !skip && extOf(rel) == "go" && !ignoredDirPath(path.Dir(dir), s.extraIgnore)
	}
	return !ignoredDirPath(dir, s.extraIgnore)
}

func (s *Scanner) readPath(root, rel, oid string) (model.FileEntry, bool) {
	target, err := security.ResolveInside(root, filepath.FromSlash(rel))
	if err != nil {
		return model.FileEntry{}, false
	}
	real, err := filepath.Rel(root, target)
	if err != nil {
		return model.FileEntry{}, false
	}
	if filepath.ToSlash(real) != rel {
		if storagePackage(path.Dir(rel)) || IsSensitivePath(real) || ignoredDirPath(filepath.Dir(real), s.extraIgnore) {
			return model.FileEntry{}, false
		}
		oid = ""
	}
	f, ok := s.entryOf(root, target, rel)
	f.GitOID = oid
	return f, ok
}
