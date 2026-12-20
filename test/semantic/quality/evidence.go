package quality

import (
	"path"
	"regexp"
	"strings"
)

var identRE = regexp.MustCompile(`[A-Za-z_][A-Za-z_0-9]*`)

// 常见语言词不是业务标识符，避免把 nil、error 等词误判为无证据符号。
var commonWords = map[string]bool{
	"nil": true, "err": true, "error": true, "true": true, "false": true,
	"make": true, "append": true, "len": true, "cap": true, "string": true,
	"int": true, "int64": true, "byte": true, "bytes": true, "bool": true,
	"any": true, "func": true, "struct": true, "context": true, "sync": true,
	"if": true, "for": true, "range": true, "map": true, "return": true,
	"go": true, "defer": true, "json": true, "http": true, "io": true,
	"os": true, "fmt": true, "errors": true, "time": true, "ok": true,
	"new": true, "copy": true, "delete": true, "panic": true, "recover": true,
}

type evidenceView struct {
	all      string
	code     string
	summary  string
	effect   string
	words    map[string]bool
	packages map[string]bool
	files    []string
	names    map[string]bool
}

func newEvidence(c Case) evidenceView {
	e := evidenceView{words: map[string]bool{}, packages: map[string]bool{}, names: map[string]bool{}}
	var code, summary, effect []string
	for _, item := range c.Evidence {
		code = append(code, item.Code)
		summary = append(summary, item.Summary)
		effect = append(effect, item.Effect)
		if item.Package != "" {
			e.packages[item.Package] = true
		}
		if item.File != "" {
			e.files = append(e.files, item.File)
		}
		for _, w := range identRE.FindAllString(item.Code+" "+item.Summary+" "+item.Effect+" "+item.File+" "+item.Package, -1) {
			e.words[w] = true
		}
		for _, m := range namedMethodRE.FindAllStringSubmatch(item.Code, -1) {
			e.names[m[2]] = true
			e.words[m[1]] = true
		}
		for _, m := range declRE.FindAllStringSubmatch(item.Code, -1) {
			e.names[m[1]] = true
		}
	}
	e.code = strings.Join(code, "\n")
	e.summary = strings.Join(summary, "\n")
	e.effect = strings.Join(effect, "\n")
	e.all = e.code + "\n" + e.summary + "\n" + e.effect + "\n" + strings.Join(e.files, "\n") + "\n" + strings.Join(mapKeys(e.packages), "\n")
	return e
}

var (
	namedMethodRE = regexp.MustCompile(`^func\s*\((?:\w+\s+)?\*?(\w+)(?:\[[^]]+\])?\)\s*(\w+)\s*\(`)
	declRE        = regexp.MustCompile(`(?m)^func\s+(\w+)\s*\(`)
)

func mapKeys(m map[string]bool) []string {
	out := make([]string, 0, len(m))
	for k := range m {
		out = append(out, k)
	}
	return out
}

func (e evidenceView) hasAny(parts ...string) bool {
	for _, p := range parts {
		if strings.Contains(e.all, p) {
			return true
		}
	}
	return false
}

// 声明里出现但所有证据都未给出的代码标识符，不能视为有证据支持。
func (e evidenceView) unknownSymbols(claim string) []string {
	var reasons []string
	seen := map[string]bool{}
	for _, m := range identRE.FindAllString(claim, -1) {
		if commonWords[m] || len(m) == 1 || seen[m] {
			continue
		}
		seen[m] = true
		if e.words[m] || e.packages[m] {
			continue
		}
		reasons = append(reasons, "声明提到证据中不存在的标识符 "+m)
	}
	return reasons
}

// 证据指向内部包时，面向使用者的推荐不能出现。
func (e evidenceView) recommendsInternal(claim string) bool {
	if strings.Contains(claim, "内部") || strings.Contains(claim, "不对外") {
		return false
	}
	if !strings.Contains(claim, "使用") && !strings.Contains(claim, "调用") && !strings.Contains(claim, "通过") {
		return false
	}
	for _, f := range e.files {
		if strings.Contains("/"+path.Dir(f)+"/", "/internal/") || strings.HasPrefix(f, "internal/") {
			return true
		}
	}
	return false
}

func (e evidenceView) checkAttribution(claim string) []string {
	if e.recommendsInternal(claim) {
		return []string{"把内部包作为对外使用建议"}
	}
	return nil
}
