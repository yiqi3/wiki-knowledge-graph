// evaluate 逐题查询并汇总明细，指标口径与独立验收一致。
package quality

import (
	"strings"

	"repo-wiki/internal/model"
)

// evalQuestions 对题目集中的每道题发起真实查询并计算单题指标。
func evalQuestions(env *Env, qs QuestionSet) ([]QuestionResult, error) {
	docs, err := env.DocByPath()
	if err != nil {
		return nil, err
	}
	out := make([]QuestionResult, 0, len(qs.Questions))
	for _, q := range qs.Questions {
		resp, err := env.Ask(q.Query, false)
		if err != nil {
			return nil, err
		}
		paths := make([]string, 0, len(resp.Knowledge))
		for _, k := range resp.Knowledge {
			paths = append(paths, k.Path)
		}
		r, _, _ := scoreQuestion(qs.Project, q, paths)
		r.GapsStatus = resp.Gaps.Status
		r.GapsReason = resp.Gaps.Reason
		r.Confidence = string(resp.Confidence)
		r.SymbolHits = symbolHits(docs, paths, q.ExpectedSymbols)
		if len(q.ExpectedSymbols) > 0 {
			r.SymbolRecall = float64(len(r.SymbolHits)) / float64(len(q.ExpectedSymbols))
		}
		for _, card := range q.ExpectedCards {
			if containsPath(paths, card) {
				r.CardHit = true
			}
		}
		out = append(out, r)
	}
	return out, nil
}

// symbolHits 在返回文档正文或标题中核对期望符号名，按出现与否去重计数。
func symbolHits(docs map[string]model.Doc, paths, expected []string) []string {
	hits := make([]string, 0, len(expected))
	for _, sym := range expected {
		if sym == "" || containsPath(hits, sym) {
			continue
		}
		for _, p := range paths {
			d, ok := docs[p]
			if !ok {
				continue
			}
			if strings.Contains(d.Body, sym) || strings.Contains(d.Title, sym) {
				hits = append(hits, sym)
				break
			}
		}
	}
	return hits
}

func containsPath(list []string, target string) bool {
	for _, s := range list {
		if s == target {
			return true
		}
	}
	return false
}
