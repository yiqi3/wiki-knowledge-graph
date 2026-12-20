package context

import (
	"repo-wiki/internal/model"
	"strings"
)

type historyStore interface {
	RelatedHistory(keys, paths []string, limit int) ([]model.DocMeta, error)
}

func (s *itemInserter) stale(path string) {
	s.resp.Gaps.Items = append(s.resp.Gaps.Items, GapItem{Type: model.StatusPossiblyStale, Path: path, Reason: "来源发生变化，请复核后再采用"})
}

func (s *itemInserter) addHistory() error {
	store, ok := s.e.store.(historyStore)
	if !ok || !s.resp.History.Enabled || len(s.resp.Knowledge) == 0 {
		return nil
	}
	keys, paths := []string{}, []string{}
	direct := map[string]bool{}
	for _, it := range s.resp.Knowledge {
		if isCodeKind(it.Kind) {
			paths = append(paths, it.Path)
		} else {
			keys = append(keys, it.DocKey)
			direct[it.DocKey] = true
		}
	}
	items, err := store.RelatedHistory(keys, paths, s.maxItems)
	if err != nil {
		return err
	}
	if len(items) > 0 {
		s.resp.History.Note = ""
	}
	for _, m := range items {
		tk := EstimateTokens(m.Name + m.Summary + m.Basis + strings.Join(m.SourceFiles, " "))
		if tk > s.maxItemTokens || s.used+tk > s.budget {
			reason := "budget_exhausted"
			if tk > s.maxItemTokens {
				reason = "item_too_large"
			}
			s.omit(GapItem{Type: "found_not_read", Path: m.Key, Tokens: tk, Reason: reason, Tier: "history"})
			continue
		}
		if m.Status == model.StatusPossiblyStale && !direct[m.Key] {
			s.stale(m.Key)
		}
		s.resp.History.Items = append(s.resp.History.Items, HistoryItem{DocKey: m.Key, Version: m.Version, Topic: m.Name, Summary: m.Summary, Status: m.Status, SourceFiles: m.SourceFiles, Basis: m.Basis, Tokens: tk})
		s.used += tk
	}
	return nil
}
