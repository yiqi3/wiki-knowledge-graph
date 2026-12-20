package quality

import (
	"fmt"
	"go/ast"
	"go/parser"
	"go/token"
	"slices"
	"strings"

	"repo-wiki/internal/graph"
	"repo-wiki/internal/model"
)

type ChainCheck struct {
	Project  string   `json:"project"`
	ID       string   `json:"id"`
	Nodes    []string `json:"nodes"`
	Lines    []int    `json:"call_lines"`
	Extra    int      `json:"extra_targets"`
	Shortcut bool     `json:"false_shortcut"`
	Matched  bool     `json:"matched"`
}

type callIndex map[string]map[string][]int

// 用独立的 Go 语法解析器核对标注行，不把静态同名推断当作类型检查的结果。
func indexCalls(files map[string]string, chains []chainSpec) (callIndex, error) {
	idx := callIndex{}
	parsed := map[string]bool{}
	for _, c := range chains {
		for _, node := range c.Nodes {
			path, _, _ := strings.Cut(node, "#")
			if parsed[path] {
				continue
			}
			parsed[path] = true
			fset := token.NewFileSet()
			f, err := parser.ParseFile(fset, path, files[path], parser.SkipObjectResolution)
			if err != nil {
				return nil, fmt.Errorf("无法解析调用链文件 %s", path)
			}
			for _, decl := range f.Decls {
				fn, ok := decl.(*ast.FuncDecl)
				if !ok || fn.Body == nil {
					continue
				}
				key := path + "#" + fn.Name.Name
				if idx[key] == nil {
					idx[key] = map[string][]int{}
				}
				ast.Inspect(fn.Body, func(n ast.Node) bool {
					call, ok := n.(*ast.CallExpr)
					if !ok {
						return true
					}
					name := calleeName(call.Fun)
					idx[key][name] = append(idx[key][name], fset.PositionFor(call.Pos(), false).Line)
					return true
				})
			}
		}
	}
	return idx, nil
}

func calleeName(expr ast.Expr) string {
	switch v := expr.(type) {
	case *ast.SelectorExpr:
		return v.Sel.Name
	case *ast.Ident:
		return v.Name
	case *ast.IndexExpr:
		return calleeName(v.X)
	case *ast.IndexListExpr:
		return calleeName(v.X)
	case *ast.ParenExpr:
		return calleeName(v.X)
	}
	return ""
}

func checkChain(env *Env, spec chainSpec, calls callIndex) (ChainCheck, error) {
	result := ChainCheck{ID: spec.ID, Project: env.Key, Nodes: spec.Nodes, Matched: true}
	_, start, _ := strings.Cut(spec.Nodes[0], "#")
	nodes, edges, err := graph.QueryNeighbors(env.Store, start, len(spec.Nodes)-1)
	if err != nil {
		return result, err
	}
	names := map[string]string{}
	for _, n := range nodes {
		names[n.ID] = n.Path + "#" + n.Name
	}
	var previous string
	for i, to := range spec.Nodes[1:] {
		from := spec.Nodes[i]
		_, callee, _ := strings.Cut(to, "#")
		lines := calls[from][callee]
		if len(lines) == 0 || calls[to] == nil {
			return result, fmt.Errorf("%s 缺少源码直接调用 %s → %s", spec.ID, from, to)
		}
		edge, extra := matchingEdge(edges, names, from, to, previous, lines)
		result.Lines = append(result.Lines, edge.StartLine)
		result.Extra += extra
		result.Matched = result.Matched && edge.StartLine > 0
		previous = edge.Dst
	}
	if len(spec.Nodes) > 2 {
		to := spec.Nodes[len(spec.Nodes)-1]
		_, name, _ := strings.Cut(to, "#")
		if len(calls[spec.Nodes[0]][name]) > 0 {
			return result, fmt.Errorf("%s 首尾已有直接调用，需复核反例", spec.ID)
		}
		for _, e := range edges {
			if e.RelType == "calls" && names[e.Src] == spec.Nodes[0] && names[e.Dst] == to {
				result.Shortcut = true
			}
		}
	}
	result.Matched = result.Matched && !result.Shortcut
	return result, nil
}

// 限定起止文件、调用位置和连续节点。同一调用点多指的候选另计，不能用错误目标替代正确目标。
func matchingEdge(edges []model.GraphEdge, names map[string]string, from, to, previous string, lines []int) (model.GraphEdge, int) {
	var match model.GraphEdge
	extra := 0
	source, _, _ := strings.Cut(from, "#")
	for _, e := range edges {
		if names[e.Src] != from || previous != "" && e.Src != previous || e.RelType != "calls" || e.SourcePath != source || !slices.Contains(lines, e.StartLine) {
			continue
		}
		if names[e.Dst] != to {
			_, a, _ := strings.Cut(names[e.Dst], "#")
			_, b, _ := strings.Cut(to, "#")
			if a == b {
				extra++
			}
			continue
		}
		if e.EvidenceType == "static_analysis" && e.Confidence == "static" && (match.StartLine == 0 || e.StartLine < match.StartLine) {
			match = e
		}
	}
	return match, extra
}
