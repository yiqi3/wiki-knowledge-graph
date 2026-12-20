// items 把排序结果按预算与上限装入七段结构，并记录被淘汰的缺口。
package context

import "repo-wiki/internal/model"

type itemInserter struct {
	e             *Engine
	resp          *Response
	fileIndex     map[string]model.FileEntry
	maxItems      int
	maxItemTokens int
	budget        int
	used          int
	omitted       int
	truncated     bool
	seen          map[string]bool
}

// addRanked 依次处理候选；超单条上限、超预算或超数量时整条剔除并记缺口，不补齐。
func (s *itemInserter) addRanked(ranked []model.SearchItem) {
	for _, it := range ranked {
		if s.seen[it.Path] {
			continue
		}
		if len(s.resp.Knowledge) >= s.maxItems {
			s.omit(GapItem{Type: "found_not_read", Path: it.Path, Reason: "max_items", Tier: it.Kind})
			continue
		}
		body := s.e.bodyFor(it)
		s.seen[it.Path] = true
		// 超单条上限整条剔除、不截断，避免把长页面摘录成误导性的半句话。
		fullTokens := EstimateTokens(body)
		if fullTokens > s.maxItemTokens {
			s.omit(GapItem{Type: "found_not_read", Path: it.Path, Tokens: fullTokens, Reason: "item_too_large", Tier: it.Kind})
			continue
		}
		ex, tk := excerpt(body, s.maxItemTokens)
		if s.used+tk > s.budget && len(s.resp.Knowledge) > 0 {
			s.omit(GapItem{Type: "found_not_read", Path: it.Path, Tokens: tk, Reason: "budget_exhausted", Tier: it.Kind})
			continue
		}
		status := "unverified"
		if _, ok := s.fileIndex[it.Path]; ok {
			status = "verified_source_present"
		} else if isCodeKind(it.Kind) {
			s.resp.Gaps.Items = append(s.resp.Gaps.Items, GapItem{Type: "source_not_indexed", Path: it.Path, Reason: "路径不在文件索引中"})
		}
		s.resp.Knowledge = append(s.resp.Knowledge, KnowledgeItem{
			Kind: it.Kind, Path: it.Path, Title: it.Title, Excerpt: ex, Tokens: tk,
			Score: it.Score, Confidence: it.Confidence, Why: it.Why,
			SourcePath: it.Path, KnowledgeStatus: status,
		})
		s.used += tk
		if isCodeKind(it.Kind) {
			s.addFile(it)
		}
	}
}

func (s *itemInserter) addFile(it model.SearchItem) {
	fi := FileItem{Path: it.Path, Purpose: it.Why, MatchedBy: "search", SourceStatus: "indexed"}
	if _, ok := s.fileIndex[it.Path]; !ok {
		fi.SourceStatus = "not_indexed"
		s.resp.Gaps.Items = append(s.resp.Gaps.Items, GapItem{Type: "source_not_indexed", Path: it.Path, Reason: "文件未扫描入库"})
	}
	if len(s.resp.Files) < s.maxItems {
		s.resp.Files = append(s.resp.Files, fi)
	}
}

func (s *itemInserter) omit(g GapItem) {
	s.omitted++
	s.truncated = true
	s.resp.Gaps.Items = append(s.resp.Gaps.Items, g)
}

func isCodeKind(kind string) bool {
	return kind == "file" || kind == "symbol"
}
