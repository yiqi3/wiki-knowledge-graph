package wikiexport

import (
	"fmt"
	"regexp"
	"strconv"
	"strings"
	"unicode"

	"repo-wiki/internal/model"
)

var identifier = regexp.MustCompile("[A-Za-z_][A-Za-z_0-9]*")

// 防止编号在范围内，文字却描述了另一条调用。只接受该条证据中的英文标识符。
func (p Prompt) namesMatch(kind string, index int, body string) bool {
	var a, b string
	if kind == "S" {
		if index < 0 || index >= len(p.Symbols) {
			return false
		}
		a = p.Symbols[index]
	} else {
		if index < 0 || index >= len(p.Calls) {
			return false
		}
		a, b = p.Calls[index][0], p.Calls[index][1]
	}
	for _, word := range identifier.FindAllString(body, -1) {
		if word != a && word != b {
			return false
		}
	}
	return true
}

var reviewLine = regexp.MustCompile(`^[-*• ]*[【\[(（]?([ES])([1-9][0-9]?)[】\])）:：.、 ]+(.+)$`)

type note struct {
	kind  string
	index int
	text  string
}

// 模型只选证据和提出核查建议。符号、调用方向和文件行号统一从本地回填。
func (p Prompt) notes(text string) []note {
	if !p.Valid(text) {
		return nil
	}
	var notes []note
	seen := map[string]bool{}
	hasEdge := false
	for _, line := range strings.Split(text, "\n") {
		line = strings.TrimSpace(line)
		if line == "" {
			continue
		}
		m := reviewLine.FindStringSubmatch(line)
		if len(m) == 0 || seen[m[1]+m[2]] || reference.MatchString(m[3]) || strings.ContainsAny(m[3], "`<>[]") {
			return nil
		}
		count := 0
		for _, r := range m[3] {
			if unicode.IsControl(r) {
				return nil
			}
			if unicode.Is(unicode.Han, r) {
				count++
			}
		}
		if count < 8 || len([]rune(m[3])) > 140 {
			return nil
		}
		seen[m[1]+m[2]] = true
		hasEdge = hasEdge || m[1] == "E"
		i, _ := strconv.Atoi(m[2])
		if !p.namesMatch(m[1], i-1, m[3]) {
			return nil
		}
		notes = append(notes, note{m[1], i - 1, m[3]})
	}
	if len(notes) > 3 || len(p.Calls) > 0 && !hasEdge {
		return nil
	}
	return notes
}

func (p Prompt) Review(text string) bool {
	if len(p.Excerpts) > 0 {
		return p.Valid(text)
	}
	return len(p.notes(text)) > 0
}

// 按轮次取文件中的定义，避免大文件和测试抢占全部可用位置。
func (m *unit) examples() []model.GraphNode {
	var out []model.GraphNode
	for _, test := range []bool{false, true} {
		for pos := 0; pos < 12; pos++ {
			before := len(out)
			for _, f := range m.Files {
				if f.Test != test || len(f.Symbols) <= pos {
					continue
				}
				out = append(out, f.Symbols[pos])
				if len(out) == 12 {
					return out
				}
			}
			if len(out) == before {
				break
			}
		}
	}
	return out
}

func (m *unit) draftSection(text string) string {
	if text == "" || m.article != nil {
		return ""
	}
	notes := m.prompt().notes(text)
	if len(notes) == 0 {
		return "\n### AI 草稿（待验证）\n\n" + m.symbolList() + "\n\n" + literal(text) + "\n"
	}
	var b strings.Builder
	b.WriteString("\n### AI 核查建议（待验证）\n\n")
	for _, n := range notes {
		var ref string
		if n.kind == "S" {
			s := m.examples()[n.index]
			ref = literal(s.Name) + " " + link(s.Path, s.StartLine)
		} else {
			c := m.sample(12)[n.index]
			ref = literal(c.From.Name) + " " + link(c.From.Path, c.Line) + " → " + literal(c.To.Name) + " " + link(c.To.Path, c.To.StartLine)
		}
		fmt.Fprintf(&b, "- %s%d · %s\n  %s\n", n.kind, n.index+1, ref, n.text)
	}
	return b.String()
}
