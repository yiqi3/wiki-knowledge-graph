// relations 把图谱中的静态关系装入上下文的关系段；只给带证据的关系。
package context

import (
	"repo-wiki/internal/model"
)

// graphStore 是可选图谱能力；存储未实现时关系段保持为空并如实说明。
type graphStore interface {
	GraphNeighbors(name string, depth int) ([]model.GraphNode, []model.GraphEdge, error)
}

// fillRelations 按查询关键词匹配图谱节点并收集相邻边，最多 maxItems 条。
func (e *Engine) fillRelations(resp *Response, keywords []string, maxItems int) {
	if !resp.Relations.Enabled {
		return
	}
	g, ok := e.store.(graphStore)
	if !ok {
		resp.Relations.Note = "当前存储不支持图谱查询，本条为空，不编造调用关系"
		return
	}
	seen := make(map[int64]bool)
	items := make([]RelationItem, 0)
	for _, kw := range keywords {
		if len(items) >= maxItems {
			break
		}
		nodes, edges, err := g.GraphNeighbors(kw, 1)
		if err != nil {
			continue
		}
		if len(nodes) == 0 {
			continue
		}
		for _, ed := range edges {
			if seen[ed.ID] || len(items) >= maxItems {
				continue
			}
			seen[ed.ID] = true
			items = append(items, RelationItem{
				From: ed.Src, To: ed.Dst, Type: ed.RelType, Source: ed.SourcePath,
				Line: ed.StartLine, Status: ed.EvidenceType + "/" + ed.Confidence,
			})
		}
	}
	resp.Relations.Items = items
	if len(items) == 0 {
		resp.Relations.Note = "图谱中没有与查询词匹配的节点；未匹配不代表不存在调用关系，可读源码确认"
		return
	}
	resp.Relations.Note = "关系来自静态分析（evidence_type=static_analysis），不包含动态调用、反射或依赖注入目标"
}
