package wikiexport

import (
	"path"
	"regexp"
	"slices"
	"strings"
)

func internalPath(file string) bool {
	return strings.Contains("/"+path.Dir(file)+"/", "/internal/")
}

// 目录可见性来自本地路径，外部模型只收到受限标识，不得把内部实现写成使用建议。
func (p Prompt) recommendsInternal(text string) bool {
	if !p.Overview || strings.Contains(text, "内部") || strings.Contains(text, "不对外") {
		return false
	}
	words := identifier.FindAllString(text, -1)
	for _, ex := range p.Excerpts {
		if internalPath(ex.file) && slices.Contains(words, ex.Package) {
			return true
		}
	}
	return false
}

var fixedSize = regexp.MustCompile(`固定大小|固定长度|恒定空间|常量空间|无需分配|不分配|不会分配|无动态分配|无额外分配|零分配|没有分配`)

// effect 仅证明存在这种静态路径，不能推断每一次输入一定分配。
func (p Prompt) fixedClaim(s articleSection) bool {
	if !fixedSize.MatchString(s.Text) {
		return false
	}
	for _, ex := range p.Excerpts {
		if ex.Effect == "" {
			continue
		}
		name, _, _ := strings.Cut(ex.Effect, " → ")
		for _, line := range strings.FieldsFunc(s.Text, func(r rune) bool { return strings.ContainsRune("。；！？", r) }) {
			if fixedSize.MatchString(line) && !uncertainCost.MatchString(line) && (slices.Contains(s.Refs, ex.ID) || slices.Contains(identifier.FindAllString(line, -1), name)) {
				return true
			}
		}
	}
	return false
}

// 避免在只引用一个模块的情况下，给其他包作性能背书。
func (p Prompt) foreignCost(s articleSection) bool {
	if !p.Overview {
		return false
	}
	cited := map[string]bool{}
	for _, id := range s.Refs {
		if id > 0 && id <= len(p.Excerpts) {
			cited[p.Excerpts[id-1].Package] = true
		}
	}
	words := identifier.FindAllString(s.Text, -1)
	for _, ex := range p.Excerpts {
		if !ex.Test && ex.Package != "" && !cited[ex.Package] && slices.Contains(words, ex.Package) {
			return true
		}
	}
	return false
}

// 总览核对成本时提供所引模块的完整分析。避免把截断的两个半句拼成因果关系。
func (p Prompt) reviewCosts() Prompt {
	if !p.Overview {
		return p
	}
	doc := p.parseArticle(string(p.Candidate))
	if doc == nil {
		return p
	}
	p.Excerpts = slices.Clone(p.Excerpts)
	budget := 4900
	for _, id := range doc.Sections[5].Refs {
		ex := &p.Excerpts[id-1]
		if ex.module == nil || ex.module.article == nil {
			continue
		}
		detail := ex.module.article.Sections[5].Text
		if len(detail) > budget {
			continue
		}
		budget -= len(detail)
		ex.Summary += " 【完整成本段】" + detail
	}
	return p
}

var comparison = regexp.MustCompile(`比较|相等|等价|相同|一致|大小关系|排序|是否相符`)
var checkPurpose = regexp.MustCompile(`判定|判断|检测|校验|检查|验证|是否合法|是否有效`)

// 结论压缩用途时，二元比较容易被改写成对单个输入的有效性判断。
// 只对照同一限定名，并要求上手段的句子仅描述一个入口。
func changedComparison(start, conclusion string) bool {
	for _, sentence := range strings.FieldsFunc(start, func(r rune) bool { return strings.ContainsRune("。；！？", r) }) {
		names := qualifiedEntry.FindAllString(sentence, -1)
		if len(names) != 1 || !comparison.MatchString(sentence) {
			continue
		}
		for _, clause := range strings.FieldsFunc(conclusion, func(r rune) bool { return strings.ContainsRune("，。；！？", r) }) {
			if slices.Contains(qualifiedEntry.FindAllString(clause, -1), names[0]) && checkPurpose.MatchString(clause) && !comparison.MatchString(clause) {
				return true
			}
		}
	}
	return false
}
