package wikiexport

import (
	"go/ast"
	"go/types"
	"slices"
	"strings"
)

// make 的长度或容量来自非常量表达式时，不能仅凭上层函数的局部变量断定整体空间固定。
func dynamicMake(c *ast.CallExpr, info *types.Info) bool {
	if len(c.Args) < 2 || info.Uses[callIdent(c.Fun)] != types.Universe.Lookup("make") {
		return false
	}
	t := info.TypeOf(c)
	if t == nil {
		return false
	}
	if _, ok := t.Underlying().(*types.Slice); !ok {
		return false
	}
	size := info.Types[c.Args[len(c.Args)-1]]
	return size.Type != nil && size.Value == nil
}

type allocationFact struct {
	names []string
	refs  []string
}

func (f allocationFact) label() string {
	return strings.Join(f.names, " → ") + " → make（切片容量表达式非常量）"
}

type funcLocation struct {
	file string
	line int
	name string
}

func (s *source) allocations(a *goAudit, out map[funcLocation]allocationFact) {
	if s.flow == nil || !s.production() {
		return
	}
	for k, fn := range s.flow.decls {
		loc := funcLocation{s.Path, k.line, k.name}
		ast.Inspect(fn.Body, func(n ast.Node) bool {
			if _, ok := n.(*ast.FuncLit); ok {
				return false
			}
			if c, ok := n.(*ast.CallExpr); ok && a.variable[c] && len(out[loc].names) == 0 {
				out[loc] = allocationFact{[]string{k.name}, []string{link(s.Path, s.flow.line(c))}}
			}
			return true
		})
	}
}

// 按定义位置逆向传播最短证据链。闭包、歧义调用和测试边不传播，不将静态可达当作必经分支。
func (c *catalog) traceAllocations(a *goAudit) {
	known := map[funcLocation]allocationFact{}
	for _, s := range c.Whole.Files {
		s.allocations(a, known)
	}
	if len(known) == 0 {
		return
	}
	g := c.Whole.flowGraph()
	for range 4 {
		next := map[funcLocation]allocationFact{}
		for _, e := range g.edges {
			from := funcLocation{e.From.Path, e.From.StartLine, e.From.Name}
			to := funcLocation{e.To.Path, e.To.StartLine, e.To.Name}
			tail, ok := known[to]
			if !ok || len(known[from].names) > 0 || len(next[from].names) > 0 {
				continue
			}
			next[from] = allocationFact{slices.Concat([]string{from.name}, tail.names), slices.Concat([]string{link(from.file, e.Line)}, tail.refs)}
		}
		if len(next) == 0 {
			break
		}
		for key, v := range next {
			known[key] = v
		}
	}
	for _, s := range c.Whole.Files {
		for i, ex := range s.samples {
			name := declarationName.FindStringSubmatch(ex.Code)
			if len(name) != 2 {
				continue
			}
			if fact, ok := known[funcLocation{s.Path, ex.line, name[1]}]; ok {
				s.samples[i].Effect = shorten(fact.label(), 120)
				s.samples[i].trace = &fact
				s.facts = append(s.facts, fact)
			}
		}
	}
}

func (m *unit) allocationEvidence() string {
	var facts []allocationFact
	for _, s := range m.Files {
		if s.production() {
			facts = append(facts, s.facts...)
		}
	}
	if len(facts) == 0 {
		return ""
	}
	slices.SortStableFunc(facts, func(a, b allocationFact) int { return len(b.refs) - len(a.refs) })
	var b strings.Builder
	seen := map[string]bool{}
	b.WriteString("**切片分配路径** 下列分支可以到达容量由表达式决定的切片创建点，实际大小取决于该表达式的值。\n\n")
	for _, f := range facts {
		end := f.refs[len(f.refs)-1]
		if seen[end] {
			continue
		}
		seen[end] = true
		b.WriteString("- " + literal(f.label()) + " · " + strings.Join(f.refs, "、") + "\n")
		if len(seen) >= 3 {
			break
		}
	}
	return b.String() + "\n"
}
