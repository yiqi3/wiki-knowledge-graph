package wikiexport

import (
	"fmt"
	"path"
	"strings"

	"repo-wiki/internal/model"
)

func (m *unit) flowAnalysis() string {
	g := m.flowGraph()
	p := g.choose(nil)
	if len(p) == 0 {
		return ""
	}
	var b strings.Builder
	b.WriteString("\n### 调用路径与分支\n\n优先选取跨目录、多跳的生产调用，兼顾公开名称与本节引用的入口。箭头按静态调用方向连接，每步只摘录局部条件，实际可达性取决于输入和前置分支。\n")
	g.writePath(&b, p)
	if m.ID == "project" {
		if other := g.choose(p); len(other) > 0 {
			g.writePath(&b, other)
		}
	}
	return b.String()
}

func (g flowGraph) writePath(b *strings.Builder, p flowPath) {
	last := p[len(p)-1].To
	fmt.Fprintf(b, "\n#### 从 %s 到 %s\n\n", literal(p[0].From.Name), literal(last.Name))
	seen := map[string]bool{}
	var refs []string
	for _, e := range p {
		ref := link(e.From.Path, e.Line)
		if !seen[ref] {
			seen[ref] = true
			refs = append(refs, ref)
		}
	}
	for i := 0; i <= len(p); i++ {
		n := last
		var edge *call
		if i < len(p) {
			edge = p[i]
			n = edge.From
		}
		cite := func(line int) string {
			ref := link(n.Path, line)
			if seen[ref] {
				return ""
			}
			seen[ref] = true
			return " " + ref
		}
		fmt.Fprintf(b, "%d. %s%s。", i+1, literal(n.Name), cite(n.StartLine))
		info := g.files[n.Path].describe(n, edge, cite)
		if info == "" && edge != nil {
			info = fmt.Sprintf("第 %d 行调用 %s。", edge.Line, literal(edge.To.Name))
		} else if _, local := g.files[n.Path]; !local {
			info = "目标定义位于本组之外。"
		}
		b.WriteString(info + "\n")
	}
	for _, e := range g.edges {
		if p.includes(e.To.ID) && !p.includes(e.From.ID) {
			ref := link(e.From.Path, e.Line)
			if !seen[ref] {
				fmt.Fprintf(b, "- **变更影响** 若调整 %s，还需检查 %s 在 %s 的调用。\n", literal(e.To.Name), literal(e.From.Name), ref)
				break
			}
		}
	}
	p.chart(b, refs)
}

func (p flowPath) chart(b *strings.Builder, refs []string) {
	label := func(n model.GraphNode) string {
		return fmt.Sprintf("[\"%s · %s L%d\"]", graphLabel(n.Name), graphLabel(path.Base(n.Path)), n.StartLine)
	}
	fmt.Fprintf(b, "\n```mermaid\nflowchart TD\n F0%s\n", label(p[0].From))
	for i, e := range p {
		fmt.Fprintf(b, " F%d -->|调用 L%d| F%d%s\n", i, e.Line, i+1, label(e.To))
	}
	b.WriteString("```\n\n**图表来源** " + strings.Join(refs, "、") + "\n")
}
