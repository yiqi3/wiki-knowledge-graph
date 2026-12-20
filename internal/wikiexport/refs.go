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
