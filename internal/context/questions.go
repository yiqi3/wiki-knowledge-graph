package context

import (
	"context"
	"repo-wiki/internal/model"
	"repo-wiki/internal/retrieval"
	"strings"
	"unicode"
	"unicode/utf8"
)

// 仅在严格匹配失败后按中文词组召回。显式标识符始终作为必选条件。
func (e *Engine) questionHits(ctx context.Context, query string, ids []string, limit int) ([]model.DocHit, error) {
	terms := questionTerms(query)
	if len(terms) == 0 {
		return nil, nil
	}
	type candidate struct {
		hit     model.DocHit
		matches int
	}
	byKey := map[string]*candidate{}
	best := 0
	for _, term := range terms {
		if err := ctx.Err(); err != nil {
			return nil, err
		}
		hits, err := e.termHits(term, ids, limit)
		if err != nil {
			return nil, err
		}
		for _, hit := range hits {
			c := byKey[hit.Key]
			if c == nil {
				c = &candidate{hit: hit}
				byKey[hit.Key] = c
			}
			if hit.Score > c.hit.Score {
				c.hit = hit
			}
			c.matches++
			best = max(best, c.matches)
		}
	}
	var hits []model.DocHit
	for _, c := range byKey {
		// 长问句只命中一个通用词容易产生误导，保留覆盖率接近最高值的候选。
		if c.matches*3 < best*2 || c.matches*4 < len(terms) {
			continue
		}
		c.hit.Coverage = float64(c.matches) / float64(len(terms))
		hits = append(hits, c.hit)
	}
	return hits, nil
}

func questionTerms(query string) []string {
	text := questions.ReplaceAllString(query, " ")
	text = strings.NewReplacer("和", " ", "的", " ", "里", " ", "了", " ", "时", " ", "在", " ", "是", " ").Replace(text)
	words := retrieval.NormalizeQuery(text)
	var out []string
	for _, word := range words {
		r, n := utf8.DecodeRuneInString(word)
		if !unicode.Is(unicode.Han, r) || n == len(word) {
			continue
		}
		switch word {
		case "定义", "实现", "调用", "文件", "函数", "关系", "流程", "是在", "的是", "记录", "结构":
			continue
		}
		out = append(out, word)
		if len(out) == 16 {
			break
		}
	}
	return out
}
