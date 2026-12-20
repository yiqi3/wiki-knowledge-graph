package wikiexport

import (
	"go/token"
	"path"
	"slices"
	"strings"

	"repo-wiki/internal/retrieval"
)

type flowGraph struct {
	files   map[string]*flowFile
	edges   []*call
	entries map[flowKey]bool
}

func (m *unit) flowGraph() flowGraph {
	g := flowGraph{map[string]*flowFile{}, nil, map[flowKey]bool{}}
	excluded := map[string]bool{}
	for _, f := range m.Files {
		if f.production() {
			g.files[f.Path] = f.flow
		} else {
			excluded[f.Path] = true
		}
	}
	// 非 Go 图谱可能为一个调用点列出多个同名候选，不能任选一个继续推导。
	type site struct {
		id   string
		line int
		name string
	}
	count := map[site]int{}
	for _, e := range m.Calls {
		count[site{e.From.ID, e.Line, e.To.Name}]++
	}
	for i := range m.Calls {
		e := &m.Calls[i]
		f, ok := g.files[e.From.Path]
		if !ok || excluded[e.To.Path] || e.From.ID == e.To.ID || retrieval.IsTestPath(e.To.Path) || count[site{e.From.ID, e.Line, e.To.Name}] != 1 {
			continue
		}
		if strings.HasSuffix(e.From.Path, ".go") && (f == nil || f.site(e) == nil) {
			continue
		}
		g.edges = append(g.edges, e)
	}
	if m.article != nil && len(m.article.Sections) > 3 {
		for _, id := range m.article.Sections[3].Refs {
			ex := m.excerpts[id-1]
			g.entries[flowKey{ex.line, ex.file}] = true
		}
	}
	return g
}

type flowPath []*call

func (p flowPath) includes(id string) bool {
	return slices.ContainsFunc(p, func(e *call) bool { return e.From.ID == id || e.To.ID == id })
}

func (g flowGraph) rank(p flowPath) int {
	if len(p) == 0 {
		return 0
	}
	score := len(p) * 10
	first := p[0].From
	if token.IsExported(first.Name) || first.Name == "main" {
		score += 6
	}
	if g.entries[flowKey{first.StartLine, first.Path}] {
		score += 8
	}
	if len(p) > 1 {
		score += 30
	}
	for _, e := range p {
		if path.Dir(e.From.Path) != path.Dir(e.To.Path) {
			score += 14
		}
	}
	return score
}

// 按节点 ID 逆向延伸候选，每一轮每个起点仅保留一条，限制稠密调用图的开销。
func (g flowGraph) choose(skip flowPath) flowPath {
	prev := map[string]flowPath{}
	var best flowPath
	for range 4 {
		next := map[string]flowPath{}
		for _, e := range g.edges {
			if skip.includes(e.From.ID) || skip.includes(e.To.ID) {
				continue
			}
			p := flowPath{e}
			if tail := prev[e.To.ID]; !tail.includes(e.From.ID) {
				p = append(p, tail...)
			}
			score := g.rank(p)
			if score > g.rank(next[e.From.ID]) {
				next[e.From.ID] = p
			}
			if score > g.rank(best) {
				best = p
			}
		}
		prev = next
	}
	return best
}
