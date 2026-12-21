package context

import (
	"context"
	"strings"
	"unicode"
	"unicode/utf8"

	"repo-wiki/internal/model"
	"repo-wiki/internal/retrieval"
)

// 口语或英文术语较多的问句按严格 AND 常查空。只在一处命中时退化为逐词 OR，
// 用覆盖率回落；带大写或下划线的标识符必须命中，避免把不存在的符号查出结果。

type relaxedCandidate struct {
	hit     model.DocHit
	matches int
}

// relaxedQueryHits 在严格匹配查空后逐词检索并合并，覆盖率作为置信依据。
func (e *Engine) relaxedQueryHits(ctx context.Context, query string, ids []string, limit int) ([]model.DocHit, error) {
	required := hardIdentifiers(ids)
	terms := relaxedTerms(query)
	if len(terms) == 0 {
		return nil, nil
	}
	byKey := map[string]*relaxedCandidate{}
	for _, term := range terms {
		if err := ctx.Err(); err != nil {
			return nil, err
		}
		hits, err := e.store.SearchDocs(append([]string{term}, required...), max(limit*4, 40))
		if err != nil {
			return nil, err
		}
		for _, hit := range hits {
			c := byKey[hit.Key]
			if c == nil {
				c = &relaxedCandidate{hit: hit}
				byKey[hit.Key] = c
			}
			if hit.Score > c.hit.Score {
				c.hit = hit
			}
			c.matches++
		}
	}
	if len(byKey) == 0 {
		return nil, nil
	}
	// 覆盖率过低时只是撞上一个通用词，容易误召回；要求至少命中两个词且覆盖过半。
	var out []model.DocHit
	for _, c := range byKey {
		coverage := float64(c.matches) / float64(len(terms))
		if c.matches < 2 || coverage < 0.5 {
			continue
		}
		hit := c.hit
		hit.Coverage = min(1, coverage)
		out = append(out, hit)
	}
	return out, nil
}

// hardIdentifiers 把英文标识符列为必选条件；查不到具体词的问句不能靠泛词凑数。
func hardIdentifiers(ids []string) []string {
	var out []string
	for _, id := range ids {
		low := strings.ToLower(id)
		if uiGenericEnglish[low] || genericTerms[low] {
			continue
		}
		if low == id && len(id) < 3 {
			continue
		}
		out = append(out, id)
	}
	return out
}

// relaxedTerms 把查询拆成中文二元组与英文词，剔除问句外壳与通用词。
func relaxedTerms(query string) []string {
	text := questions.ReplaceAllString(query, " ")
	text = strings.NewReplacer("和", " ", "的", " ", "里", " ", "了", " ", "时", " ", "在", " ", "是", " ", "有", " ").Replace(text)
	words := retrieval.NormalizeQuery(text)
	var out []string
	for _, word := range words {
		r, n := utf8.DecodeRuneInString(word)
		if unicode.Is(unicode.Han, r) {
			if n == len(word) {
				continue
			}
			out = append(out, word)
			continue
		}
		if len(word) >= 3 {
			out = append(out, word)
		}
		if len(out) == 16 {
			break
		}
	}
	return out
}
