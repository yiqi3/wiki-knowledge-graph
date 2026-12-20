package lifecycle

import (
	"sort"
	"strings"

	"repo-wiki/internal/model"
	"repo-wiki/internal/storage"
)

type Impact struct {
	Change          string `json:"change"`
	Status          string `json:"status"`
	DocKey          string `json:"doc_key"`
	DocPath         string `json:"doc_path"`
	DocKind         string `json:"doc_kind"`
	Basis           string `json:"basis"`
	MatchedPath     string `json:"matched_path"`
	KnowledgeStatus string `json:"knowledge_status,omitempty"`
	Source          bool   `json:"source_match"`
}

func normalizePath(path string) string {
	return strings.TrimPrefix(strings.ReplaceAll(strings.TrimSpace(path), "\\", "/"), "./")
}

// 同时考虑改名前后的路径。预览与会话结束共用证据匹配逻辑，预览不修改知识。
func AnalyzeImpact(store *storage.Store, changes []model.Change) ([]Impact, []string, error) {
	byPath := map[string][]int{}
	paths := []string{}
	missing := map[string]bool{}
	for i, ch := range changes {
		missing[ch.Path] = true
		for _, path := range []string{ch.Path, ch.OldPath} {
			p := normalizePath(path)
			if p == "" {
				continue
			}
			if len(byPath[p]) == 0 {
				paths = append(paths, p)
			}
			byPath[p] = append(byPath[p], i)
		}
	}
	refs, err := store.DocReferences(paths)
	if err != nil {
		return nil, nil, err
	}
	impacts := []Impact{}
	for _, d := range refs {
		if err := store.Context().Err(); err != nil {
			return nil, nil, err
		}
		seen := map[int]bool{}
		for j, path := range append(d.Sources, d.Path) {
			for _, index := range byPath[normalizePath(path)] {
				if seen[index] {
					continue
				}
				seen[index] = true
				c := changes[index]
				source := j < len(d.Sources)
				basis := "文档路径命中"
				if source {
					basis = "知识来源文件命中"
					if d.Status != model.StatusDeprecated {
						delete(missing, c.Path)
					}
				}
				impacts = append(impacts, Impact{Change: c.Path, Status: c.Status, DocKey: d.Key, DocPath: d.Path, DocKind: d.Kind, Basis: basis, MatchedPath: path, KnowledgeStatus: d.Status, Source: source})
			}
		}
	}
	gaps := []string{}
	for path := range missing {
		gaps = append(gaps, path)
	}
	sort.Strings(gaps)
	return impacts, gaps, nil
}
