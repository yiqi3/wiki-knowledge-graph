package wikiexport

import (
	"regexp"
	"strings"
)

var namedMethod = regexp.MustCompile(`^func\s+\((?:\w+\s+)?\*?(\w+)(?:\[[^]]+\])?\)\s+(\w+)\s*\(`)

func (s snippet) qualifiedName() string {
	if m := namedMethod.FindStringSubmatch(s.Code); len(m) == 3 {
		return m[1] + "." + m[2]
	}
	if m := declarationName.FindStringSubmatch(s.Code); len(m) == 2 {
		return m[1]
	}
	return ""
}

// 不用同名入口的默认行号为其他接收者背书。只有调用链和本段名称匹配时才附上下游证据。
func (s snippet) effectMatches(words map[string]bool) bool {
	if s.trace == nil || len(s.trace.names) < 2 {
		return false
	}
	for _, n := range s.trace.names {
		if !words[n] {
			return false
		}
	}
	return true
}

// 总览的性能上下文只从模块该段所引片段中选取。摘要和分配路径必须指向同一实现。
func (m *unit) costScope() string {
	if m.article == nil {
		return ""
	}
	for _, id := range m.article.Sections[5].Refs {
		ex := m.excerpts[id-1]
		if ex.Effect == "" {
			continue
		}
		_, tail, ok := strings.Cut(ex.Effect, " → ")
		if ok {
			return ex.qualifiedName() + " → " + tail
		}
	}
	return ""
}
