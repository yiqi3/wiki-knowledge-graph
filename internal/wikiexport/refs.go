package wikiexport

import (
	"bytes"
	"net/url"
	"strconv"
	"strings"
)

// 只认扫描快照内的路径，引用行号按对应源码行数逐项检查。
func validRefs(body []byte, lines map[string]int) bool {
	for {
		_, tail, found := bytes.Cut(body, []byte("](file://"))
		if !found {
			return true
		}
		dest, rest, closed := bytes.Cut(tail, []byte(")"))
		if !closed {
			return false
		}
		raw, anchor, has := strings.Cut(string(dest), "#")
		file, err := url.PathUnescape(raw)
		n, ok := lines[file]
		if err != nil || !ok {
			return false
		}
		if has {
			start, end, pair := strings.Cut(anchor, "-")
			a, err := strconv.Atoi(strings.TrimPrefix(start, "L"))
			if err != nil || a < 1 || a > n {
				return false
			}
			if pair {
				b, err := strconv.Atoi(strings.TrimPrefix(end, "L"))
				if err != nil || b < a || b > n {
					return false
				}
			}
		}
		body = rest
	}
}

// 优先引用本节实际展示的定义和调用点，避免为每个章节重复列出目录的前三个文件。
func (m *unit) sectionRefs(body string) string {
	seen := map[string]bool{}
	var links []string
	for len(links) < 3 {
		_, tail, found := strings.Cut(body, "](file://")
		if !found {
			break
		}
		dest, rest, closed := strings.Cut(tail, ")")
		if !closed {
			break
		}
		body = rest
		raw, anchor, _ := strings.Cut(dest, "#L")
		name, err := url.PathUnescape(raw)
		if err != nil || seen[name] {
			continue
		}
		seen[name] = true
		line, _ := strconv.Atoi(anchor)
		links = append(links, link(name, line))
	}
	if len(links) == 0 {
		return m.refs(3)
	}
	return strings.Join(links, "、")
}
