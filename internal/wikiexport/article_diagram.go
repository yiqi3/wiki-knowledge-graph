package wikiexport

import (
	"fmt"
	"strings"

	"repo-wiki/internal/retrieval"
)

// 用模型选中的架构证据找调用点，先覆盖不同入口，再补同一入口的其他分支。
func (m *unit) articleCalls() []call {
	var out, extra []call
	seen := map[string]bool{}
	for _, id := range m.article.Sections[2].Refs {
		s := m.excerpts[id-1]
		for _, edge := range m.Calls {
			n := edge.From
			if s.file != n.Path || s.line != n.StartLine || retrieval.IsTestPath(edge.To.Path) {
				continue
			}
			key := n.ID + "\x00" + edge.To.ID
			if seen[key] {
				continue
			}
			seen[key] = true
			if seen[n.ID] {
				extra = append(extra, edge)
			} else {
				out = append(out, edge)
				seen[n.ID] = true
			}
		}
	}
	out = append(out, extra...)
	return out[:min(8, len(out))]
}

func (m *unit) sequence(edges []call) string {
	var b strings.Builder
	b.WriteString("每条箭头单独表示一处静态调用，排列顺序不代表实际执行顺序。\n\n```mermaid\nsequenceDiagram\n")
	ids := map[string]int{}
	var refs []string
	for _, edge := range edges {
		for _, n := range []struct{ id, name string }{{edge.From.ID, edge.From.Name}, {edge.To.ID, edge.To.Name}} {
			if ids[n.id] != 0 {
				continue
			}
			ids[n.id] = len(ids) + 1
			fmt.Fprintf(&b, " participant N%d as %s\n", ids[n.id], graphLabel(n.name))
		}
	}
	for _, edge := range edges {
		fmt.Fprintf(&b, " N%d->>N%d: 调用 L%d\n", ids[edge.From.ID], ids[edge.To.ID], edge.Line)
		refs = append(refs, link(edge.From.Path, edge.Line))
	}
	b.WriteString("```\n\n**图表来源** " + strings.Join(refs, "、") + "\n")
	return b.String()
}
