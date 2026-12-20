package graph

import (
	"go/token"
	pathpkg "path"
	"strconv"

	"repo-wiki/internal/model"
)

// 显式包调用只能指向导入目录。未确定包的调用仍优先选择本文件同语言同名符号。
func resolveCalls(calls []callRef, language, path string, symbols map[string][]model.GraphNode) []model.GraphEdge {
	if len(calls) == 0 || len(symbols) == 0 {
		return nil
	}
	edges := make([]model.GraphEdge, 0, len(calls))
	seen := make(map[string]bool, len(calls))
	for _, c := range calls {
		candidates := symbols[c.callee]
		if len(candidates) == 0 {
			continue
		}
		local := make([]model.GraphNode, 0, len(candidates))
		for _, n := range candidates {
			if n.Language == language && n.Path == path {
				local = append(local, n)
			}
		}
		if c.targetDir == "" && len(local) > 0 {
			candidates = local
		}
		// 未导出的 Go 名称只在所属包可见。未知接收者也不能跨目录绑定私有同名符号。
		target := c.targetDir
		if language == "go" && !token.IsExported(c.callee) {
			if target != "" && target != pathpkg.Dir(path) {
				continue
			}
			target = pathpkg.Dir(path)
		}
		for _, dst := range candidates {
			if dst.Language != language || target != "" && pathpkg.Dir(dst.Path) != target {
				continue
			}
			key := c.callerID + "|" + dst.ID + "|" + RelCalls + "|" + path + "|" + strconv.Itoa(c.line)
			if seen[key] {
				continue
			}
			seen[key] = true
			edges = append(edges, model.GraphEdge{
				Src: c.callerID, Dst: dst.ID, RelType: RelCalls, SourcePath: path,
				StartLine: c.line, EndLine: c.endLine, CallMode: c.mode,
				EvidenceType: EvidenceStaticAnalysis, Confidence: ConfidenceStatic,
			})
		}
	}
	return edges
}

func indexSymbols(nodes []model.GraphNode) map[string]map[string][]model.GraphNode {
	index := make(map[string]map[string][]model.GraphNode)
	for _, n := range nodes {
		if n.Kind != KindSymbol {
			continue
		}
		names := index[n.Language]
		if names == nil {
			names = make(map[string][]model.GraphNode)
			index[n.Language] = names
		}
		names[n.Name] = append(names[n.Name], n)
	}
	return index
}

func dedupeNodes(nodes []model.GraphNode) []model.GraphNode {
	seen := make(map[string]bool, len(nodes))
	out := make([]model.GraphNode, 0, len(nodes))
	for _, n := range nodes {
		if seen[n.ID] {
			continue
		}
		seen[n.ID] = true
		out = append(out, n)
	}
	return out
}

func dedupeEdges(edges []model.GraphEdge) []model.GraphEdge {
	seen := make(map[string]bool, len(edges))
	out := make([]model.GraphEdge, 0, len(edges))
	for _, e := range edges {
		key := e.Src + "|" + e.Dst + "|" + e.RelType + "|" + e.SourcePath + "|" + strconv.Itoa(e.StartLine)
		if seen[key] {
			continue
		}
		seen[key] = true
		out = append(out, e)
	}
	return out
}
