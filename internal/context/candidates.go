package context

import (
	"context"
	"path"
	"regexp"
	"strings"
	"unicode"
	"unicode/utf8"

	"repo-wiki/internal/model"
	"repo-wiki/internal/retrieval"
)

type symbolStore interface {
	SearchSymbol(string, bool, int) ([]model.DocHit, error)
}

var identifiers = regexp.MustCompile(`[A-Za-z_][A-Za-z_0-9]*`)
var questions = regexp.MustCompile(`在哪里|在哪个|在哪|哪里|哪个|哪些|什么|怎么|如何|为什么|多少|谁|[?？]|调用关系`)
var sourceIntent = regexp.MustCompile(`配置|链路|调用链|实现|定义|计算|校验|接口|函数`)
var asksCaller = regexp.MustCompile(`谁调用|哪个[^？? ]*调用|调用方|被谁调用|哪些[^？? ]*调用`)

// 图谱区分大小写，必须先查原始标识符。中文问句的二元组通常不对应图谱节点。
func relationTerms(query string, keywords []string) []string {
	ids := identifiers.FindAllString(query, maxKeywords)
	if len(ids) > 0 {
		return ids
	}
	return keywords
}

func (e *Engine) candidates(ctx context.Context, query string, tokens []string, limit int) ([]model.DocHit, error) {
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	ids := identifiers.FindAllString(query, maxKeywords)
	g, hasGraph := e.store.(symbolStore)
	if hasGraph && len(ids) > 0 && asksCaller.MatchString(query) && !combinedIntent.MatchString(query) {
		name := ids[len(ids)-1]
		hits, err := g.SearchSymbol(name, true, limit)
		if err != nil {
			return nil, err
		}
		if len(ids) > 1 {
			qualified := ids[len(ids)-2] + "." + name
			if strings.Contains(query, qualified) {
				hits = qualifiedCalls(hits, qualified)
			}
		}
		return preferProduction(hits, query), nil
	}
	if exact, err := e.namedSources(query, ids); err != nil || len(exact) > 0 {
		if err == nil && orderedTopics.MatchString(query) && relatedUses.MatchString(query) {
			more, err := e.topicHits(ctx, query, ids, limit)
			return append(exact, more...), err
		}
		return exact, err
	}
	if orderedTopics.MatchString(query) && len(queryNames(query, ids)) == 0 {
		if hits, err := e.topicHits(ctx, query, ids, limit); err != nil || len(hits) > 0 {
			return hits, err
		}
	}
	hits, err := e.store.SearchDocs(tokens, limit)
	if err != nil {
		return nil, err
	}
	if len(hits) == 0 && (questions.MatchString(query) || len(ids) == 1) {
		hits, err = e.questionHits(ctx, query, ids, limit)
		if err != nil {
			return nil, err
		}
	}
	if hasGraph && len(ids) == 1 {
		hits, err = withSymbolEvidence(g, hits, query, ids[0], limit)
	}
	if err != nil {
		return nil, err
	}
	// 小语料中常用标识符的词法分接近零，完整词命中仍是有效证据。
	if len(ids) == 1 && ids[0] == strings.TrimSpace(query) {
		for i, h := range hits {
			if h.Kind != "file" || h.ExactSymbol || h.StaticCall {
				continue
			}
			for _, name := range identifiers.FindAllString(h.Snippet, -1) {
				if name == ids[0] {
					hits[i].Coverage = 1
					break
				}
			}
		}
	}
	hits = preferProduction(hits, query)
	if strings.Contains(query, "链路") || strings.Contains(query, "调用链") {
		return e.expandChain(hits, limit)
	}
	return e.focus(query, ids, hits, limit)
}

// 点名符号时优先给出定义和静态调用方。带额外条件时只增强已经匹配条件的文件。
func withSymbolEvidence(g symbolStore, hits []model.DocHit, query, id string, limit int) ([]model.DocHit, error) {
	defs, err := g.SearchSymbol(id, false, limit)
	if err != nil || len(defs) == 0 {
		return hits, err
	}
	if strings.TrimSpace(query) == id || strings.Contains(query, "调用关系") {
		refs, err := g.SearchSymbol(id, true, limit)
		if err != nil {
			return nil, err
		}
		for i := range refs {
			refs[i].ExactSymbol = false
			refs[i].StaticCall = true
		}
		for _, h := range hits {
			if h.Kind != "file" {
				defs = append(defs, h)
			}
		}
		return append(defs, refs...), nil
	}
	paths := make(map[string]bool, len(defs))
	for _, d := range defs {
		paths[d.Path] = true
	}
	for i := range hits {
		hits[i].ExactSymbol = hits[i].Kind == "file" && paths[hits[i].Path]
	}
	return hits, nil
}

// 显式询问测试时保留测试文件。普通查询只有测试命中时也保留线索。
func preferProduction(hits []model.DocHit, query string) []model.DocHit {
	if wantsTests(query) {
		return hits
	}
	var primary, implementation []model.DocHit
	sourceQuery := sourceIntent.MatchString(query) && !strings.Contains(query, "文档")
	for _, hit := range hits {
		if !retrieval.IsTestPath(hit.Path) {
			primary = append(primary, hit)
			if hit.ExactSymbol {
				sourceQuery = true
			}
			switch strings.ToLower(path.Ext(hit.Path)) {
			case ".md", ".markdown", ".txt":
				if hit.Kind == "file" {
					continue
				}
			}
			implementation = append(implementation, hit)
		}
	}
	if sourceQuery && len(implementation) > 0 {
		return implementation
	}
	if len(primary) > 0 || excludesTests.MatchString(query) {
		return primary
	}
	return hits
}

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

func declarations(hits []model.DocHit) []model.DocHit {
	var out []model.DocHit
	for _, h := range hits {
		if h.ExactSymbol {
			out = append(out, h)
		}
	}
	return out
}
