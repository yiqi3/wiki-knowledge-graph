package retrieval

import (
	"regexp"
	"strconv"
	"strings"
)

// 只把静态字面量当作定位线索。保留分号和引号界限，防止不同语句、值及注释相互拼接。
var sqlToken = regexp.MustCompile(`(?is)--[^\n]*|/\*.*?(?:\*/|$)|'(?:''|[^'])*(?:'|$)|"(?:""|[^"])*"|\[[^\]]*\]|\x60[^\x60]*\x60|[:@$][a-z_]\w*|[a-z_][a-z_0-9$]*|\S`)
var sqlBeginning = regexp.MustCompile(`(?is)^\s*(?:--|/\*|(?:select|replace|insert|delete|update|with|create)\b)`)

type sqlWord struct {
	text  string
	start int
}

func sqlLocation(literal string, q SiteQuery) (int, bool) {
	text, err := strconv.Unquote(literal)
	if err != nil || !sqlBeginning.MatchString(text) {
		return 0, false
	}
	const maxTokens = 8192
	spans := sqlToken.FindAllStringIndex(text, maxTokens+1)
	if len(spans) > maxTokens {
		return 0, false
	}
	var stmt []sqlWord
	for _, idx := range spans {
		word := text[idx[0]:idx[1]]
		if strings.HasPrefix(word, "--") || strings.HasPrefix(word, "/*") {
			continue
		}
		if word != ";" {
			stmt = append(stmt, sqlWord{word, idx[0]})
			continue
		}
		if at := sqlMatch(stmt, q); at >= 0 {
			return sqlOffset(literal, text, at), true
		}
		stmt = stmt[:0]
	}
	if at := sqlMatch(stmt, q); at >= 0 {
		return sqlOffset(literal, text, at), true
	}
	return 0, false
}

func sqlOffset(literal, text string, at int) int {
	if literal[0] != '`' {
		return 0
	}
	// Go 语法树里的原始字符串已移除 CR，按换行计算兼容 CRLF 文件。
	return strings.Count(text[:at], "\n")
}

func sqlMatch(words []sqlWord, q SiteQuery) int {
	if len(words) < 3 {
		return -1
	}
	switch strings.ToUpper(words[0].text) {
	case "SELECT", "REPLACE", "INSERT", "DELETE", "UPDATE", "WITH":
		if q.Kind == TableSchema {
			return -1
		}
	case "CREATE":
		if q.Kind != TableSchema {
			return -1
		}
	default:
		return -1
	}
	field, table := -1, false
	tables := 0
	qualified := false
	for i := 0; i < len(words); i++ {
		idx := tableIndex(words, i, q.Kind)
		if idx >= 0 {
			tables++
			i = idx
			if q.Kind != ColumnAccess && sqlName(words, i, q.Name) {
				return words[i].start
			}
			if q.Table == "" || sqlName(words, i, q.Table) {
				table = true
			}
			continue
		}
		if q.Kind != ColumnAccess || !sqlName(words, i, q.Name) || i+1 < len(words) && words[i+1].text == "." {
			continue
		}
		if q.Table != "" && i >= 2 && words[i-1].text == "." {
			if !sqlName(words, i-2, q.Table) {
				continue
			}
			qualified = true
		} else if field >= 0 {
			continue
		}
		field = words[i].start
	}
	if table && (q.Table == "" || tables == 1 || qualified) {
		return field
	}
	return -1
}

func sqlName(words []sqlWord, i int, name string) bool {
	w := words[i].text
	if len(w) > 1 && strings.ContainsRune("\"[`", rune(w[0])) {
		w = w[1 : len(w)-1]
	}
	return strings.EqualFold(w, name) && (i+1 >= len(words) || words[i+1].text != "%")
}

func tableIndex(words []sqlWord, i int, kind SiteKind) int {
	switch strings.ToUpper(words[i].text) {
	case "FROM", "JOIN", "INTO", "UPDATE":
		if kind == TableSchema {
			return -1
		}
	case "TABLE":
		if kind != TableSchema {
			return -1
		}
		if i+3 < len(words) && strings.EqualFold(words[i+1].text, "IF") && strings.EqualFold(words[i+2].text, "NOT") && strings.EqualFold(words[i+3].text, "EXISTS") {
			i += 3
		}
	default:
		return -1
	}
	i++
	if i+2 < len(words) && words[i+1].text == "." {
		i += 2
	}
	if i >= len(words) || words[i].text == "(" || strings.EqualFold(words[i].text, "SET") {
		return -1
	}
	return i
}
