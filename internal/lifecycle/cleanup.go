// cleanup 检测引用源码已不存在的知识文档，只返回候选清单，不删除任何内容。
package lifecycle

import (
	"errors"
	"path/filepath"
	"sort"
	"strings"

	"repo-wiki/internal/security"
	"repo-wiki/internal/storage"
)

// CleanupCandidate 是一条引用源码已失效的知识文档候选。
type CleanupCandidate struct {
	DocKey         string   `json:"doc_key"`
	Kind           string   `json:"kind"`
	MissingSources []string `json:"missing_sources"`
}

// CleanupCandidates 返回 source_files 中存在已不存在路径的知识文档，按文档键排序。
func CleanupCandidates(store *storage.Store, repoRoot string) ([]CleanupCandidate, error) {
	if store == nil {
		return nil, errors.New("存储未打开")
	}
	if strings.TrimSpace(repoRoot) == "" {
		return nil, errors.New("仓库根不能为空")
	}
	metas, err := store.ListDocMetas()
	if err != nil {
		return nil, err
	}
	docs, err := store.ListDocs()
	if err != nil {
		return nil, err
	}
	kindByKey := make(map[string]string, len(docs))
	for _, d := range docs {
		kindByKey[d.Key] = d.Kind
	}
	out := make([]CleanupCandidate, 0)
	for _, m := range metas {
		kind := m.Kind
		if kind == "" {
			kind = kindByKey[m.Key]
		}
		if kind == "file" {
			continue
		}
		missing := make([]string, 0)
		for _, src := range m.SourceFiles {
			src = strings.TrimSpace(src)
			if src == "" {
				continue
			}
			// ResolveInside 同时校验路径在仓库内且真实存在，逃逸或缺失都算失效。
			if _, err := security.ResolveInside(repoRoot, filepath.FromSlash(src)); err == nil {
				continue
			}
			missing = append(missing, src)
		}
		if len(missing) > 0 {
			out = append(out, CleanupCandidate{DocKey: m.Key, Kind: kind, MissingSources: missing})
		}
	}
	sort.Slice(out, func(i, j int) bool { return out[i].DocKey < out[j].DocKey })
	return out, nil
}
