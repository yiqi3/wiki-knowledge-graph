package wikiexport

import (
	"encoding/json"
	"fmt"
	"go/ast"
	"go/parser"
	"go/token"
	"path"
	"strings"

	"repo-wiki/internal/retrieval"
)

// 编号只在本次总览内有效。路径、行号和原文只留在本地。
type bridge struct {
	From   int    `json:"from"`
	To     int    `json:"to"`
	Caller string `json:"caller"`
	Callee string `json:"callee"`
	site   call
}

type overviewPlan struct {
	modules []snippet
	links   []bridge
}

func (o *overviewPlan) prompt() Prompt {
	return Prompt{Overview: true, Excerpts: o.modules, Links: o.links, Format: "七项，每项字数约120，每项只选最直接的1至6个整数编号。第四项只使用引用组的 package 和 entry 给出的公开函数，写成包名.函数名，禁止额外写包名.类型名，参数用中文解释，不复述类型签名。类型写字节切片，不出现半角方括号、反引号、尖括号。各组摘要可能截断，不能将省略内容视为事实。成本仅列举有完整依据的具体函数和分支，保留数值类型、条件与范围，不把单个入口推广到整包，不推断主要瓶颈。"}
}

// 续跑时给出与校验器相同的入口及编号，避免同包的多个分组互相借用引用。
func (p Prompt) guidedStart() Prompt {
	for _, s := range p.Excerpts {
		if s.Test || s.Package == "" || s.Entry == "" {
			continue
		}
		name, _, _ := strings.Cut(strings.TrimPrefix(s.Entry, "func "), "(")
		name, _, _ = strings.Cut(name, "[")
		p.Format += fmt.Sprintf(" 第四项只写 %s.%s 这一项的具体用法，第四项 refs 只填 [%d]。其余项覆盖不同的生产组，避免编写任何类型签名。", s.Package, name, s.ID)
		break
	}
	return p
}

func (m *unit) sourcePairs() [][2]string {
	var pairs [][2]string
	for _, e := range m.sample(12) {
		if retrieval.IsTestPath(e.From.Path) || retrieval.IsTestPath(e.To.Path) {
			continue
		}
		if len(e.From.Name)+len(e.To.Name) <= 128 {
			pairs = append(pairs, [2]string{e.From.Name, e.To.Name})
		}
	}
	return pairs
}

// 只把有完整签名的导出包级函数作为上手入口，方法需要额外的接收者构造证据。
func signature(s snippet) string {
	if s.Test || internalPath(s.file) {
		return ""
	}
	head, _, ok := strings.Cut(s.Code, "{")
	if !ok || len(head) > 190 {
		return ""
	}
	f, err := parser.ParseFile(token.NewFileSet(), "", "package p\n"+head+"{}", parser.SkipObjectResolution)
	if err != nil || len(f.Decls) != 1 {
		return ""
	}
	fn, ok := f.Decls[0].(*ast.FuncDecl)
	if !ok || fn.Recv != nil || !fn.Name.IsExported() {
		return ""
	}
	return strings.Join(strings.Fields(head), " ")
}

func shorten(s string, n int) string {
	text := []rune(s)
	if len(text) > n {
		return string(text[:n]) + "…"
	}
	return s
}

func (m *unit) brief(limit int) snippet {
	doc := m.article
	primary := m.excerpts[0]
	if doc != nil {
		primary = m.excerpts[doc.Sections[0].Refs[0]-1]
	}
	s := snippet{Package: primary.Package, Test: primary.Test, Condition: primary.Condition, file: primary.file, line: primary.line, module: m}
	for _, ex := range m.excerpts {
		if ex.Effect != "" {
			s.Effect = ex.Effect
			break
		}
	}
	for _, ex := range m.excerpts {
		if entry := signature(ex); entry != "" {
			s.Entry = entry
			s.file, s.line = ex.file, ex.line
			break
		}
	}
	if doc == nil {
		s.Summary = "仅静态证据，未取得模块分析。只引用给定签名与调用，禁止推断缺少关系。"
	} else {
		size := max(12, (limit-25)/4)
		s.Summary = shorten(doc.Title, 24) + "。" + shorten(doc.Sections[0].Text, size) + " 协作：" + shorten(doc.Sections[2].Text, size) + " 依赖：" + shorten(doc.Sections[4].Text, size) + " 成本：" + shorten(doc.Sections[5].Text, size)
	}
	return s
}

// 先收齐模块，再分配全局编号。并发返回次序不得改变引用、图或缓存键。
func (c *catalog) summarize(drafts map[string]Draft) *overviewPlan {
	var modules []*unit
	for _, m := range c.Units {
		d := drafts[m.ID]
		m.article = nil
		if d.Article {
			m.article = Prompt{Excerpts: m.excerpts}.parseArticle(d.Text)
		}
		if len(m.excerpts) > 0 {
			modules = append(modules, m)
		}
	}
	o := &overviewPlan{}
	if len(modules) == 0 {
		return o
	}
	limit := min(240, max(40, 2600/len(modules)))
	left := 13300
	owners := map[string]int{}
	for _, test := range []bool{false, true} {
		for _, m := range modules {
			if m.excerpts[0].Test != test {
				continue
			}
			s := m.brief(limit)
			s.ID = len(o.modules) + 1
			data, _ := json.Marshal(s)
			if len(data)+1 > left {
				s.Summary = shorten(s.Summary, 32)
				data, _ = json.Marshal(s)
				if len(data)+1 > left {
					continue
				}
			}
			left -= len(data) + 1
			o.modules = append(o.modules, s)
			for _, f := range m.Files {
				if f.production() {
					owners[f.Path] = s.ID
				}
			}
		}
	}
	o.crossCalls(c.Whole.directProduction(), owners)
	return o
}

func (o *overviewPlan) crossCalls(edges []call, owners map[string]int) {
	seen := map[[2]int]bool{}
	for _, e := range edges {
		a, b := owners[e.From.Path], owners[e.To.Path]
		pair := [2]int{a, b}
		if a == 0 || b == 0 || a == b || seen[pair] || path.Dir(e.From.Path) == path.Dir(e.To.Path) {
			continue
		}
		if retrieval.IsTestPath(e.From.Path) || retrieval.IsTestPath(e.To.Path) {
			continue
		}
		edge := bridge{a, b, e.From.Name, e.To.Name, e}
		data, _ := json.Marshal(edge)
		if len(data) > 160 {
			continue
		}
		o.links = append(o.links, edge)
		seen[pair] = true
		if len(o.links) >= 16 {
			break
		}
	}
}
