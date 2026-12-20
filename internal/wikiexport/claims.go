package wikiexport

import (
	"go/token"
	"regexp"
	"slices"
	"strconv"
	"strings"
)

// 静态片段没有逃逸分析或运行测量数据。只拦截明确的性能断言，保留否定和待核验的限定。
var unfoundedCost = regexp.MustCompile(`高性能|低依赖|零分配|零开销|在栈上|用栈上|栈上分配|分配在堆上|只分配|仅分配|(?:性能|耗时|开销|成本)(?:瓶颈|主要来自|主要在)|必然复用|不会扩容`)
var uncertainCost = regexp.MustCompile(`无法|未能|不能|不足以|不保证|待验证|未证明|不代表|是否|不确定|不能据此|有待|需验证`)
var reuseScope = regexp.MustCompile(`切片|底层数组|append|缓冲区`)
var reuseGuard = regexp.MustCompile(`容量[^。；]{0,14}(?:足|够|能容纳|不足|充裕|允许|不小于)|未超过[^。；]{0,10}容量|不超过[^。；]{0,10}容量|取决于[^。；]{0,10}容量|可能[^。；]{0,6}(?:扩容|重新分配)|不能保证复用|不保证复用`)

func missingCapacity(s string) bool {
	for _, line := range strings.Split(s, "。") {
		if strings.Contains(line, "复用") && reuseScope.MatchString(line) && !reuseGuard.MatchString(line) {
			return true
		}
	}
	return false
}

var methodDecl = regexp.MustCompile(`^func\s*\([^)]+\)\s*([A-Z][A-Za-z_0-9]*)\s*\(`)
var ambiguousMeasure = regexp.MustCompile(`字符长度|(?:做|执行|产生|发生|进行)(?:一次|两次|[0-9]+次)[^，。；]{0,6}分配`)

// 接口和实现方法常只差 r 或 er。不能把某个实现的具体操作写成接口的统一行为。
func (p Prompt) ambiguousMethod(s articleSection) bool {
	empty := strings.Contains(s.Text, "返回空切片")
	for _, ref := range s.Refs {
		if ref < 1 || ref > len(p.Excerpts) {
			continue
		}
		ex := p.Excerpts[ref-1]
		fact := snippetFact(ex.Code)
		name := ""
		if fact != nil {
			name = fact.name
		} else if m := methodDecl.FindStringSubmatch(ex.Code); m != nil {
			name = m[1]
		}
		// 片段截断或无法解析时退回文本判断；可解析时只看每个返回分支的 nil 事实。
		if empty && (fact == nil || !fact.cleanReturns) {
			if strings.Contains(ex.Code, "return nil,") || strings.Contains(ex.Tail, "return nil,") {
				return true
			}
		}
		if empty && fact != nil && fact.cleanReturns && fact.sliceResult && !fact.nonNilSlice {
			return true
		}
		if name == "" || !token.IsExported(name) {
			continue
		}
		role := strings.TrimSuffix(name, "e") + "er"
		words := identifier.FindAllString(s.Text, -1)
		if slices.Contains(words, role) && !slices.Contains(words, name) {
			return true
		}
	}
	return false
}

func (p Prompt) flagged(doc *article) string {
	var ids []string
	facts := snippetFacts(p.Excerpts)
	for i, s := range doc.Sections {
		if p.Overview && i == 6 && changedComparison(doc.Sections[3].Text, s.Text) {
			ids = append(ids, "7")
			continue
		}
		if (i == 3 || i == 6) && p.recommendsInternal(s.Text) {
			ids = append(ids, strconv.Itoa(i+1))
			continue
		}
		if missingCapacity(s.Text) || (i == 5 && (p.mixedCosts(s) || p.foreignCost(s))) || p.fixedClaim(s) || p.ambiguousMethod(s) || p.factClaim(s, facts) || ambiguousMeasure.MatchString(s.Text) {
			ids = append(ids, strconv.Itoa(i+1))
			continue
		}
		for _, part := range strings.FieldsFunc(s.Text, func(r rune) bool { return strings.ContainsRune("。；，！？", r) }) {
			if unfoundedCost.MatchString(part) && !uncertainCost.MatchString(part) {
				ids = append(ids, strconv.Itoa(i+1))
				break
			}
		}
	}
	return strings.Join(ids, ",")
}

// 同名包的多份截断摘要容易被拼接成一条虚构的执行路径。每个包只选一个分组说明成本。
func (p Prompt) mixedCosts(s articleSection) bool {
	if !p.Overview {
		return false
	}
	seen := map[string]int{}
	for _, id := range s.Refs {
		if id < 1 || id > len(p.Excerpts) {
			continue
		}
		ex := p.Excerpts[id-1]
		if ex.Package == "" || !strings.Contains(ex.Summary, "…") {
			continue
		}
		if prev := seen[ex.Package]; prev != 0 && prev != id {
			return true
		}
		seen[ex.Package] = id
	}
	return false
}
