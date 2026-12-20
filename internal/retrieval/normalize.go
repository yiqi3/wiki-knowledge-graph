// Package retrieval 负责检索第二阶段的文本规范化、任务权重排序、置信度判定与低相关过滤。
package retrieval

import (
	"strings"
	"unicode"
)

const (
	maxIndexTokens = 4096
	maxQueryTokens = 128
)

// NormalizeText 是索引侧分词：CJK 连续文本拆单字与相邻二元组，ASCII/数字按分隔符、下划线和驼峰拆分，
// 并保留小写整体；token 只含字母、数字或 CJK，便于 FTS5 unicode61 与查询侧对齐。
func NormalizeText(text string) []string {
	return tokenize(text, maxIndexTokens)
}

// NormalizeQuery 与 NormalizeText 同一套规范化，保留二元组词元供存储层做 AND/OR 查询。
func NormalizeQuery(query string) []string {
	return tokenize(query, maxQueryTokens)
}

type tokenSink struct {
	seen  map[string]struct{}
	out   []string
	limit int
}

func (s *tokenSink) add(tok string) {
	if tok == "" || len(s.out) >= s.limit {
		return
	}
	if _, ok := s.seen[tok]; ok {
		return
	}
	s.seen[tok] = struct{}{}
	s.out = append(s.out, tok)
}

func (s *tokenSink) full() bool {
	return len(s.out) >= s.limit
}

func tokenize(text string, limit int) []string {
	sink := &tokenSink{seen: make(map[string]struct{}), limit: limit}
	runes := []rune(text)
	for i := 0; i < len(runes) && !sink.full(); {
		switch r := runes[i]; {
		case unicode.Is(unicode.Han, r):
			j := i
			for j < len(runes) && unicode.Is(unicode.Han, runes[j]) {
				j++
			}
			emitHan(sink, runes[i:j])
			i = j
		case isWordRune(r):
			j := i
			for j < len(runes) && isWordRune(runes[j]) {
				j++
			}
			emitWord(sink, string(runes[i:j]))
			i = j
		default:
			i++
		}
	}
	return sink.out
}

// emitHan 逐字发单字并紧跟相邻二元组，交错输出保证截断时二元组不被单字挤光；
// 二元组让「项目定位」与「项目 与 定位」可区分。
func emitHan(sink *tokenSink, run []rune) {
	for i, r := range run {
		sink.add(string(r))
		if i+1 < len(run) {
			sink.add(string(run[i : i+2]))
		}
		if sink.full() {
			return
		}
	}
}

func isWordRune(r rune) bool {
	// 汉字走独立的单字/二元组通道，不能被英文标识符循环吞并。
	if unicode.Is(unicode.Han, r) {
		return false
	}
	return unicode.IsLetter(r) || unicode.IsDigit(r) || r == '_'
}

// emitWord 先保留标识符整体（去掉下划线再小写），再按下划线与驼峰拆分出片段。
func emitWord(sink *tokenSink, raw string) {
	segments := strings.Split(raw, "_")
	kept := segments[:0]
	for _, seg := range segments {
		if seg != "" {
			kept = append(kept, seg)
		}
	}
	if len(kept) == 0 {
		return
	}
	sink.add(strings.ToLower(strings.Join(kept, "")))
	for _, seg := range kept {
		emitCamel(sink, seg)
	}
}

func emitCamel(sink *tokenSink, seg string) {
	runes := []rune(seg)
	start := 0
	for i := 1; i < len(runes); i++ {
		if !camelBoundary(runes, i) {
			continue
		}
		sink.add(strings.ToLower(string(runes[start:i])))
		start = i
	}
	sink.add(strings.ToLower(string(runes[start:])))
}

// camelBoundary：小写/数字后接大写，或全大写缩写后接「大写+小写」时切分。
func camelBoundary(runes []rune, i int) bool {
	cur, prev := runes[i], runes[i-1]
	if !unicode.IsUpper(cur) {
		return false
	}
	if unicode.IsLower(prev) || unicode.IsDigit(prev) {
		return true
	}
	return unicode.IsUpper(prev) && i+1 < len(runes) && unicode.IsLower(runes[i+1])
}
