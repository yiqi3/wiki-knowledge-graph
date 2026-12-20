package wikiexport

import (
	"go/token"
	"regexp"
	"strings"
)

var (
	emptySliceClaim = regexp.MustCompile("返回(?:一个)?空(?:的)?(?:字节)?切片")
	neverError      = regexp.MustCompile("(?:不会|从不|不)(?:返回|产生|报告|抛出)(?:任何)?错误|(?:始终|总是)返回\\s*nil\\s*(?:的)?(?:错误|err)")
	errorOnFailure  = regexp.MustCompile("(?:失败|出错|异常)(?:时|后|则|分支)?(?:会|将|直接|立即)?返回(?:非\\s*nil\\s*的?)?(?:错误|err)")
	scopedClaim     = regexp.MustCompile("成功|正常|仅当|只有|如果|若|可能|也许|推测|失败|出错|异常")
	qualifiedMethod = regexp.MustCompile("([A-Za-z_][A-Za-z0-9_]*)\\.([A-Za-z_][A-Za-z0-9_]*)")
)

// 逐句核对，避免把上一句的限定条件当成下一句的断言。
func sentences(text string) []string {
	return strings.FieldsFunc(text, func(r rune) bool { return strings.ContainsRune("。；！？\n", r) })
}

// 只核对片段能直接证明相反的断言；限定条件和无法解析的片段保持沉默。
func (p Prompt) factClaim(s articleSection, facts []*funcFact) bool {
	for _, sentence := range sentences(s.Text) {
		if uncertainCost.MatchString(sentence) {
			continue
		}
		var cited []*funcFact
		for _, id := range s.Refs {
			if id >= 1 && id <= len(facts) && facts[id-1] != nil {
				cited = append(cited, facts[id-1])
			}
		}
		if len(cited) == 0 {
			continue
		}
		if emptySliceClaim.MatchString(sentence) && everyFact(cited, func(f *funcFact) bool { return f.sliceResult }, func(f *funcFact) bool { return f.cleanReturns && !f.nonNilSlice }) {
			return true
		}
		if neverError.MatchString(sentence) && !scopedClaim.MatchString(sentence) && anyFact(cited, func(f *funcFact) bool { return f.errorResult }, func(f *funcFact) bool { return f.nonNilError }) {
			return true
		}
		if errorOnFailure.MatchString(sentence) && everyFact(cited, func(f *funcFact) bool { return f.errorResult }, func(f *funcFact) bool { return f.cleanReturns && !f.nonNilError }) {
			return true
		}
		if p.receiverClaim(sentence, cited) {
			return true
		}
	}
	return false
}

func everyFact(cited []*funcFact, has func(*funcFact) bool, ok func(*funcFact) bool) bool {
	seen := false
	for _, f := range cited {
		if !has(f) {
			continue
		}
		seen = true
		if !ok(f) {
			return false
		}
	}
	return seen
}

func anyFact(cited []*funcFact, has func(*funcFact) bool, ok func(*funcFact) bool) bool {
	for _, f := range cited {
		if has(f) && ok(f) {
			return true
		}
	}
	return false
}

// 只核对片段中以方法接收者形式出现的类型，避免把本段提到的其他类型当成误称。
func (p Prompt) receiverClaim(sentence string, cited []*funcFact) bool {
	words := map[string]bool{}
	for _, w := range identifier.FindAllString(sentence, -1) {
		words[w] = true
	}
	for _, m := range qualifiedMethod.FindAllStringSubmatch(sentence, -1) {
		typ, method := m[1], m[2]
		if !token.IsExported(typ) || p.packageNamed(typ) {
			continue
		}
		declared, matched, mentionsOther := false, false, false
		for _, f := range cited {
			if f.name != method || f.receiver == "" {
				continue
			}
			declared = true
			if f.receiver == typ {
				matched = true
			} else if words[f.receiver] {
				mentionsOther = true
			}
		}
		if declared && !matched && !mentionsOther {
			return true
		}
	}
	return false
}

func (p Prompt) packageNamed(name string) bool {
	for _, ex := range p.Excerpts {
		if ex.Package == name {
			return true
		}
	}
	return false
}
