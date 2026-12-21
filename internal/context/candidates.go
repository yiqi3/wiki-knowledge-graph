package context

import (
	"context"
	"path"
	"regexp"
	"strings"

	"repo-wiki/internal/model"
	"repo-wiki/internal/retrieval"
)

type symbolStore interface {
	SearchSymbol(string, bool, int) ([]model.DocHit, error)
}

var identifiers = regexp.MustCompile(`[A-Za-z_][A-Za-z_0-9]*`)
var questions = regexp.MustCompile(`在哪里|在哪个|在哪|哪里|哪个|哪些|什么|怎么|如何|为什么|多少|谁|[?？]|调用关系`)
var sourceIntent = regexp.MustCompile(`配置|链路|调用链|实现|定义|计算|校验|接口|函数|流程`)
var asksCaller = regexp.MustCompile(`谁调用|哪个[^？? ]*调用|调用方|被谁调用|哪些[^？? ]*调用|(?i:\bwho\s+calls?\b|\bcallers?\s+of\b|\bcalled\s+by\b|\bwho\s+uses?\b)`)

// 图谱区分大小写，必须先查原始标识符。中文问句的二元组通常不对应图谱节点。
func relationTerms(query string, keywords []string) []string {
	ids := identifiers.FindAllString(query, maxKeywords)
	if len(ids) > 0 {
		return dropGenericTerms(ids)
	}
	return keywords
}

var genericTerms = map[string]bool{
	"go": true, "record": true, "get": true, "set": true, "add": true, "remove": true, "delete": true,
	"read": true, "write": true, "list": true, "open": true, "close": true, "run": true, "start": true,
	"stop": true, "new": true, "create": true, "update": true, "handle": true, "process": true,
	"init": true, "load": true, "save": true, "find": true, "check": true, "test": true, "call": true, "calls": true,
	"who": true, "what": true, "how": true, "why": true, "where": true, "when": true, "which": true, "is": true, "are": true, "the": true,
}

// 多个标识符并存时，通用动词或名词常是普通措辞；只留更具体的名字，避免关系段连到无关同名函数。
func dropGenericTerms(ids []string) []string {
	var specific []string
	for _, id := range ids {
		if !genericTerms[strings.ToLower(id)] {
			specific = append(specific, id)
		}
	}
	if len(specific) == 0 {
		return ids
	}
	return specific
}

func (e *Engine) candidates(ctx context.Context, query string, tokens []string, limit int, resp *Response) ([]model.DocHit, error) {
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
				name = qualified
			}
		}
		if len(hits) > 0 {
			resp.Task.RelatedSymbols = []string{name}
		}
		return preferProduction(hits, query), nil
	}
	if sites, err := e.sourceSites(query, ids, resp); err != nil || len(sites) > 0 {
		return sites, err
	}
	// 限定名查不到声明时，不能降级到注释或其他包的同名声明。
	if qualified := declarationIDs(query); len(qualified) > 0 {
		return e.namedSources(query, qualified, false, resp)
	}
	if uses := wantsUses(query); uses || locateName.MatchString(query) || declarationIntent.MatchString(query) {
		if exact, err := e.namedSources(query, ids, uses, resp); err != nil || len(exact) > 0 {
			if err == nil && orderedTopics.MatchString(query) && relatedUses.MatchString(query) {
				more, err := e.topicHits(ctx, query, ids, limit)
				return append(exact, more...), err
			}
			return exact, err
		}
	}
	// 点名单个源码标识符并附带中文问法时，声明文件就是答案；测试数据里的同名问句不能抢占。
	if len(ids) == 1 && questions.MatchString(query) && looksLikeGoSymbol(ids[0]) {
		if exact, err := e.namedSources(query, ids, false, resp); err != nil || len(exact) > 0 {
			return exact, err
		}
	}
	if orderedTopics.MatchString(query) && len(queryNames(query, ids)) == 0 {
		if hits, err := e.topicHits(ctx, query, ids, limit); err != nil || len(hits) > 0 {
			return hits, err
		}
	}
	// 中文业务短语常需译成英文符号名；问句夹带可查的英文术语、又没有源码符号时优先采用译词。
	if len(ids) > 0 && len(queryNames(query, ids)) == 0 && sourceIntent.MatchString(query) && questions.MatchString(query) && canTranslate(query, ids) && len(conceptGroups(query, ids)) >= 2 {
		if hits, err := e.topicHits(ctx, query, ids, limit); err != nil || len(hits) > 0 {
			return hits, err
		}
	}
	return e.textCandidates(ctx, query, ids, tokens, limit)
}

func (e *Engine) textCandidates(ctx context.Context, query string, ids, tokens []string, limit int) ([]model.DocHit, error) {
	hits, err := e.store.SearchDocs(tokens, limit)
	if err != nil {
		return nil, err
	}
	isUI := len(hits) == 0 && uiIntent.MatchString(query)
	if isUI {
		hits, _, err = e.relaxedUIHits(ctx, query, ids, limit)
		if err != nil {
			return nil, err
		}
	}
	if len(hits) == 0 && !isUI && (questions.MatchString(query) || len(ids) == 1) {
		hits, err = e.questionHits(ctx, query, ids, limit)
		if err != nil {
			return nil, err
		}
	}
	// 口语或英文词较多的查询在严格 AND 下常查空，再按逐词覆盖回落一次；
	// 否定问句和点名找定义的问句不回退，避免把「范围内只有引用」糊成命中。
	if len(hits) == 0 && !uiNegation.MatchString(query) && !(len(ids) > 0 && declarationIntent.MatchString(query)) {
		hits, err = e.relaxedQueryHits(ctx, query, ids, limit)
		if err != nil {
			return nil, err
		}
	}
	if len(hits) == 0 {
		if phrase := englishSubject(query); phrase != nil {
			hits, err = e.store.SearchDocs(phrase, limit)
			if err != nil {
				return nil, err
			}
		}
	}
	if len(hits) == 0 {
		if more, err := e.conditionHits(query, ids, limit); err != nil || len(more) > 0 {
			return more, err
		}
	}
	if len(hits) == 0 && canTranslate(query, ids) {
		if translated, err := e.topicHits(ctx, query, ids, limit); err != nil || len(translated) > 0 {
			return translated, err
		}
	}
	if g, hasGraph := e.store.(symbolStore); hasGraph && len(ids) == 1 {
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
	hits = preferPlatform(query, hits)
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

func declarations(hits []model.DocHit) []model.DocHit {
	var out []model.DocHit
	for _, h := range hits {
		if h.ExactSymbol {
			out = append(out, h)
		}
	}
	return out
}
