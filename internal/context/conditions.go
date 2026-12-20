package context

import (
	"fmt"
	"regexp"
	"strings"

	"repo-wiki/internal/model"
	"repo-wiki/internal/retrieval"
)

type conditionStore interface {
	SearchConditions([][]string, int) ([]model.DocHit, error)
}

var englishQuestion = regexp.MustCompile(`(?i)^\s*(?:how|why|when|where|what)\s+(?:do|does|did|is|are|can|will|would)\b`)
var symptoms = []struct{ zh, terms string }{
	{"缺少|缺失|缺了", "missing absent"},
	{"太小|过短|不足", "short insufficient small"},
	{"无效|非法", "invalid illegal"},
	{"未知|未识别", "unknown unrecognized"},
	{"过期|失效", "expired stale"},
	{"拒绝|禁止", "reject deny disallow forbid"},
	{"重复", "duplicate repeated"},
	{"溢出", "overflow"},
}

// 问句只在精确和短语检索均失败后尝试。保留限定域和全部英文实词，避免只靠通用动词命中。
func (e *Engine) conditionHits(query string, ids []string, limit int) ([]model.DocHit, error) {
	s, ok := e.store.(conditionStore)
	if !ok || len(ids) == 0 || len(ids) >= maxKeywords || orderedTopics.MatchString(query) {
		return nil, nil
	}
	var groups [][]string
	if len(ids) >= 2 && englishQuestion.MatchString(query) {
		groups = englishGroups(ids[2:])
	} else if questions.MatchString(query) {
		groups = mixedGroups(query, ids)
	}
	if len(groups) < 3 || len(groups) > 12 {
		return nil, nil
	}
	hits, err := s.SearchConditions(groups, limit)
	if err != nil {
		return nil, err
	}
	var files []model.DocHit
	for _, h := range hits {
		if h.Kind != "file" {
			continue
		}
		h.Coverage = 1
		files = append(files, h)
	}
	return e.localConditions(preferProduction(files, query), groups)
}

func englishGroups(ids []string) [][]string {
	var groups [][]string
	for _, id := range ids {
		word := strings.ToLower(id)
		switch word {
		case "a", "an", "the", "in", "on", "for", "by", "of", "to", "with", "from", "it", "we", "i":
			continue
		case "reject", "rejects", "deny", "disallow", "forbid":
			groups = append(groups, strings.Fields("reject rejects deny disallow forbid"))
		default:
			terms := []string{word}
			if strings.HasSuffix(word, "s") && !strings.HasSuffix(word, "ss") && len(word) > 4 && !compoundName.MatchString(id) {
				terms = append(terms, strings.TrimSuffix(word, "s"))
			}
			groups = append(groups, terms)
		}
	}
	return groups
}

func mixedGroups(query string, ids []string) [][]string {
	var groups [][]string
	for _, id := range ids {
		if compoundName.MatchString(id) || strings.Contains(id, "_") {
			return nil
		}
		groups = append(groups, []string{id})
	}
	for _, rule := range symptoms {
		for _, term := range strings.Split(rule.zh, "|") {
			if strings.Contains(query, term) {
				groups = append(groups, strings.Fields(rule.terms))
				break
			}
		}
	}
	if len(groups) == len(ids) {
		return nil
	}
	// 异常类型的定义与触发异常的操作可能分处两个文件，保留对象、条件和领域约束。
	for _, words := range conceptGroups(query, nil) {
		switch words[0] {
		case "error", "encode", "decode", "file":
			continue
		}
		groups = append(groups, words)
	}
	return groups
}

// 文件级交集可能把一个函数的返回类型与另一个函数的异常拼在一起。仅对有限候选复核局部词距。
func (e *Engine) localConditions(hits []model.DocHit, groups [][]string) ([]model.DocHit, error) {
	reader, ok := e.store.(documentReader)
	if !ok {
		return hits, nil
	}
	out := hits[:0]
	left := 8 << 20
	for _, h := range hits[:min(len(hits), 24)] {
		doc, found, err := reader.GetDoc(h.Key)
		if err != nil {
			return nil, err
		}
		left -= len(doc.Body)
		if left < 0 {
			break
		}
		if !found {
			continue
		}
		lines := strings.Split(doc.Body, "\n")
		start, end := conditionWindow(h.Path, lines, groups)
		if start < 0 {
			continue
		}
		h.SourceHint = fmt.Sprintf("条件组在第 %d–%d 行及文件路径内共同命中，需复核执行路径", start+1, end+1)
		h.Snippet = strings.Join(lines[max(0, start-1):min(len(lines), end+2)], "\n")
		out = append(out, h)
	}
	return out, nil
}

func conditionWindow(path string, lines []string, groups [][]string) (int, int) {
	words := map[string]int{}
	for i, alts := range groups {
		for _, w := range alts {
			words[strings.ToLower(w)] |= 1 << i
		}
	}
	mask := func(text string) int {
		m := 0
		for _, w := range retrieval.NormalizeQuery(text) {
			m |= words[w]
		}
		return m
	}
	domain := mask(path)
	all := 1<<len(groups) - 1
	bestStart, bestEnd, width := -1, -1, 10
	var recent [10]int
	for i, line := range lines {
		recent[i%len(recent)] = mask(line)
		if recent[i%len(recent)] == 0 {
			continue
		}
		seen := domain
		for j := i; j >= 0 && i-j < width; j-- {
			seen |= recent[j%len(recent)]
			if seen == all {
				bestStart, bestEnd, width = j, i, i-j
				if width == 0 {
					return j, i
				}
				break
			}
		}
	}
	return bestStart, bestEnd
}
