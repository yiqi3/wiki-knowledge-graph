package wikiexport

import (
	"fmt"
	"go/ast"
	"strings"
)

type routeStep struct {
	text, exit string
	line       int
}
type entryRoute struct {
	name, file        string
	start, end, score int
	steps             []routeStep
}

// 只接受可逐句解释的直线段和单返回出口。不能跳过未知控制流再连接前后语句。
func (f *flowFile) route(fn *ast.FuncDecl) entryRoute {
	if fn.Recv != nil || !fn.Name.IsExported() || len(fn.Body.List) > 9 || len(fn.Body.List) < 3 {
		return entryRoute{}
	}
	r := entryRoute{name: fn.Name.Name, start: f.line(fn), end: f.line(fn.Body)}
	r.end = f.fs.PositionFor(fn.End(), false).Line
	for i, s := range fn.Body.List {
		var exit string
		var node ast.Node = s
		switch v := s.(type) {
		case *ast.IfStmt:
			if v.Else != nil || len(v.Body.List) != 1 {
				return entryRoute{}
			}
			ret, ok := v.Body.List[0].(*ast.ReturnStmt)
			if !ok {
				return entryRoute{}
			}
			if v.Init != nil {
				if !r.push(f, v.Init, "") {
					return entryRoute{}
				}
			}
			exit = excerpt(f.fs, ret)
			if exit == "" {
				return entryRoute{}
			}
			node = v.Cond
			r.score += 5
		case *ast.AssignStmt, *ast.ExprStmt, *ast.DeclStmt:
		case *ast.ReturnStmt:
			if i != len(fn.Body.List)-1 {
				return entryRoute{}
			}
		default:
			return entryRoute{}
		}
		if !r.push(f, node, exit) {
			return entryRoute{}
		}
	}
	if _, ok := fn.Body.List[len(fn.Body.List)-1].(*ast.ReturnStmt); !ok || r.score == 0 {
		return entryRoute{}
	}
	r.score += len(r.steps)
	return r
}

func (r *entryRoute) push(f *flowFile, n ast.Node, exit string) bool {
	text := excerpt(f.fs, n)
	if text == "" || len(text) > 90 || len(exit) > 70 || strings.ContainsAny(text+exit, "\"<>\x60#&\\") {
		return false
	}
	r.steps = append(r.steps, routeStep{text, exit, f.line(n)})
	return true
}

func (m *unit) entryDiagram() string {
	var best entryRoute
	for _, src := range m.Files {
		if !src.production() || internalPath(src.Path) || src.flow == nil {
			continue
		}
		for _, fn := range src.flow.decls {
			r := src.flow.route(fn)
			if r.score == 0 {
				continue
			}
			if r.name == src.quick.demo.name {
				r.score += 12
			}
			if r.score > best.score || r.score == best.score && (src.Path < best.file || src.Path == best.file && r.start < best.start) {
				r.file = src.Path
				best = r
			}
		}
	}
	if best.score == 0 {
		return ""
	}
	return best.diagram()
}

func (r entryRoute) diagram() string {
	var b strings.Builder
	fmt.Fprintf(&b, "\n### 入口控制流 · %s\n\n从 %s 的入参开始，菱形表示条件判断，右侧的提前返回会跳过后续步骤。\n\n```mermaid\nflowchart TD\n A0[\"%s\"]\n", literal(r.name), link(r.file, r.start), r.name)
	edge := "-->"
	for i, s := range r.steps {
		open, close := "[", "]"
		if s.exit != "" {
			open, close = "{", "}"
		}
		fmt.Fprintf(&b, " A%d %s A%d%s\"L%d · %s\"%s\n", i, edge, i+1, open, s.line, s.text, close)
		edge = "-->"
		if s.exit != "" {
			fmt.Fprintf(&b, " A%d -->|成立| X%d[\"%s\"]\n", i+1, i+1, s.exit)
			edge = "-->|不成立|"
		}
	}
	fmt.Fprintf(&b, "```\n\n**图表来源** %s\n", strings.TrimSuffix(link(r.file, r.start), ")")+fmt.Sprintf("-L%d)", r.end))
	return b.String()
}
