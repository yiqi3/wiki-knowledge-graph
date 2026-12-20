package wikiexport

import (
	"path"
	"slices"
	"strings"
)

type sourceChoice struct {
	pkg, file   string
	line, score int
}

// 总览先按包分配来源，再按实际提及的调用点、声明和模块分析选择。多包段落不裁成同一包的三条引用。
func (m *unit) overviewRefs(i int, used map[string]bool) string {
	sec := m.article.Sections[i]
	words := map[string]bool{}
	for _, w := range identifier.FindAllString(sec.Text, -1) {
		words[w] = true
	}
	wanted := map[string]bool{}
	for _, ex := range m.excerpts {
		if !ex.Test && ex.Package != "" && (words[ex.Package] || words[strings.ToUpper(ex.Package)]) {
			wanted[ex.Package] = true
		}
	}
	var order []string
	best := map[string]sourceChoice{}
	add := func(x sourceChoice) {
		if x.file == "" || x.pkg == "" {
			return
		}
		if used[link(x.file, x.line)] {
			x.score--
		}
		prev, ok := best[x.pkg]
		if !ok {
			order = append(order, x.pkg)
		}
		if !ok || prev.score < x.score {
			best[x.pkg] = x
		}
	}
	var edges []sourceChoice
	var trace []string
	if i == 2 || i == 4 {
		for _, b := range m.bridges {
			e := b.site
			if !(words[b.Caller] || words[b.Callee]) || b.From < 1 || b.From > len(m.excerpts) {
				continue
			}
			pkg := m.excerpts[b.From-1].Package
			ch := sourceChoice{pkg, e.From.Path, e.Line, 10}
			add(ch)
			edges = append(edges, ch)
		}
	}
	for _, ex := range m.excerpts {
		named := wanted[ex.Package]
		cited := slices.Contains(sec.Refs, ex.ID)
		if ex.Test || (!cited && !named) || (i == 3 && !cited) {
			continue
		}
		rank := 0
		if cited {
			rank = 2
		}
		if named {
			rank += 2
		}
		add(sourceChoice{ex.Package, ex.file, ex.line, rank})
		if i == 3 || ex.module == nil || ex.module.article == nil {
			continue
		}
		sub := ex.module
		refs := sub.article.Sections[i].Refs
		for _, s := range sub.excerpts {
			if s.Test {
				continue
			}
			score := rank
			if slices.Contains(refs, s.ID) {
				score += 2
			}
			if name := declarationName.FindStringSubmatch(s.Code); len(name) > 1 && words[name[1]] {
				score += 6
			}
			if name := s.qualifiedName(); strings.Contains(name, ".") && strings.Contains(sec.Text, name) {
				score += 20
			}
			if i == 5 && cited && s.effectMatches(words) {
				score += 15
				trace = append(trace, s.trace.refs...)
			}
			add(sourceChoice{ex.Package, s.file, s.line, score})
		}
		for _, f := range sub.Files {
			if !f.production() {
				continue
			}
			for _, n := range f.Symbols {
				if words[n.Name] && strings.Contains(sec.Text, ex.Package+"."+n.Name) {
					add(sourceChoice{ex.Package, n.Path, n.StartLine, 12})
				}
			}
		}
	}
	var refs []string
	seen := map[string]bool{}
	emit := func(x sourceChoice) {
		l := link(x.file, x.line)
		if seen[l] || len(refs) >= 12 {
			return
		}
		seen[l] = true
		if used != nil {
			used[l] = true
		}
		if path.Dir(x.file) != "." {
			l = literal(x.pkg) + " " + l
		}
		refs = append(refs, l)
	}
	for _, named := range []bool{true, false} {
		for _, pkg := range order {
			if wanted[pkg] == named {
				emit(best[pkg])
			}
		}
	}
	for _, e := range edges {
		emit(e)
	}
	for _, l := range trace {
		if !seen[l] {
			refs = append(refs, l)
			seen[l] = true
		}
	}
	return strings.Join(refs, "、")
}
