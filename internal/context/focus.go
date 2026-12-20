package context

import (
	"path"
	"regexp"
	"strings"

	"repo-wiki/internal/model"
)

var compoundName = regexp.MustCompile(`[a-z0-9][A-Z_]`)
var usageIntent = regexp.MustCompile(`调用|影响|使用|引用|依赖|链路|测试|文档|示例`)

// 先确定用户要找声明还是使用处。通用单词与调用链查询仍保留多处证据。
func (e *Engine) focus(query string, ids []string, hits []model.DocHit, limit int) ([]model.DocHit, error) {
	if len(ids) == 0 && !questions.MatchString(query) && len(hits) > 1 {
		return e.nearTerms(query, hits)
	}
	if len(hits) == 0 || usageIntent.MatchString(query) {
		return hits, nil
	}
	if strings.Contains(query, "为什么") || strings.Contains(query, "为何") {
		return e.withCauseEvidence(hits, limit)
	}
	if len(ids) == 1 && strings.TrimSpace(query) != ids[0] && compoundName.MatchString(ids[0]) {
		var definitions []model.DocHit
		found := false
		for _, h := range hits {
			if h.ExactSymbol || h.Kind != "file" {
				definitions = append(definitions, h)
			}
			found = found || h.ExactSymbol
		}
		if found {
			return definitions, nil
		}
	}
	if questions.MatchString(query) && (strings.Contains(query, "配置") || strings.Contains(query, "实现")) {
		return declarationFiles(query, hits), nil
	}
	return hits, nil
}

// 自然语言定位配置或实现时，以已匹配正文的文件名进一步消歧。
func declarationFiles(query string, hits []model.DocHit) []model.DocHit {
	names := map[string]bool{}
	if strings.Contains(query, "配置") {
		names["config"], names["settings"] = true, true
	} else {
		for _, term := range questionTerms(query) {
			if alias := technicalNames[term]; alias != "" {
				names[alias] = true
			}
		}
	}
	var preferred []model.DocHit
	for _, h := range hits {
		base := strings.ToLower(path.Base(h.Path))
		if h.Kind == "file" && names[strings.TrimSuffix(base, path.Ext(base))] {
			preferred = append(preferred, h)
		}
	}
	if len(preferred) > 0 {
		return preferred
	}
	return hits
}

type sourceCalls interface {
	EvidenceCalls(string, int) ([]model.DocHit, error)
}

// 因果问题需要看到调用方怎样处理结果。只扩展已验证知识来源之间的真实静态调用。
func (e *Engine) withCauseEvidence(hits []model.DocHit, limit int) ([]model.DocHit, error) {
	s, ok := e.store.(sourceCalls)
	if !ok {
		return hits, nil
	}
	var out []model.DocHit
	for _, h := range hits {
		if h.Status == model.StatusVerified && h.Kind == "card" {
			callers, err := s.EvidenceCalls(h.Key, limit)
			if err != nil {
				return nil, err
			}
			out = append(out, callers...)
		}
		out = append(out, h)
	}
	return out, nil
}

// 长文档的不同章节常常各命中一个词。仅在有同一行的完整短语证据时收窄候选。
func (e *Engine) nearTerms(query string, hits []model.DocHit) ([]model.DocHit, error) {
	words := strings.Fields(query)
	if len(words) < 2 || len(words) > 5 {
		return hits, nil
	}
	for _, word := range words {
		if len([]rune(word)) < 2 {
			return hits, nil
		}
	}
	s, ok := e.store.(interface {
		GetDoc(string) (model.Doc, bool, error)
	})
	if !ok {
		return hits, nil
	}
	var near []model.DocHit
	for _, h := range hits {
		doc, found, err := s.GetDoc(h.Key)
		if err != nil {
			return nil, err
		}
		if !found {
			continue
		}
		for line := range strings.SplitSeq(doc.Body, "\n") {
			if len(line) > 768 || !sameLine(line, words) {
				continue
			}
			h.Snippet = strings.TrimSpace(line)
			h.Coverage = 1
			near = append(near, h)
			break
		}
	}
	if len(near) > 0 {
		return near, nil
	}
	return hits, nil
}

func sameLine(line string, words []string) bool {
	for _, w := range words {
		if !strings.Contains(line, w) {
			return false
		}
	}
	return true
}
