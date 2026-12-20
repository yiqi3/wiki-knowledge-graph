package wikiexport

import (
	"fmt"
	"go/ast"
	"strings"
)

// 只描述包含调用点的控制结构，保留 switch 的取值与循环来源。分支可能提前退出。
func (f *flowFile) enclosing(fn *ast.FuncDecl, site *ast.CallExpr, cite func(int) string) string {
	var parts []string
	var tag string
	ast.Inspect(fn.Body, func(n ast.Node) bool {
		if n == nil || n.Pos() > site.Pos() || n.End() < site.End() {
			return false
		}
		switch v := n.(type) {
		case *ast.SwitchStmt:
			tag = ""
			if v.Tag != nil {
				tag = excerpt(f.fs, v.Tag)
			}
		case *ast.CaseClause:
			if site.Pos() < v.Colon {
				return false
			}
			var tests []string
			for _, x := range v.List {
				if t := excerpt(f.fs, x); t != "" {
					tests = append(tests, t)
				}
			}
			if len(tests) > 0 {
				parts = append(parts, "位于 "+literal(strings.TrimSpace("switch "+tag+" / case "+strings.Join(tests, ", ")))+" 分支"+cite(f.line(v)))
			} else if v.List == nil {
				parts = append(parts, "位于默认分支"+cite(f.line(v)))
			}
		case *ast.RangeStmt:
			if x := excerpt(f.fs, v.X); x != "" && site.Pos() > v.Body.Pos() {
				parts = append(parts, "遍历 "+literal(x)+" 时"+cite(f.line(v)))
			}
		case *ast.ForStmt:
			if v.Cond != nil && site.Pos() > v.Body.Pos() {
				if test := excerpt(f.fs, v.Cond); test != "" {
					parts = append(parts, "循环条件为 "+literal(test)+cite(f.line(v)))
				}
			}
		}
		return n != site
	})
	if len(parts) == 0 {
		return ""
	}
	return strings.Join(parts, "，") + "。"
}

// 复合实参仅列字段名，隐藏字符串值、标签和闭包实现。
func (f *flowFile) callShape(site *ast.CallExpr) string {
	name := excerpt(f.fs, site.Fun)
	if name == "" {
		name = callIdent(site.Fun).Name
	}
	var fields []string
	for _, arg := range site.Args {
		obj, ok := arg.(*ast.CompositeLit)
		if !ok {
			continue
		}
		for _, elt := range obj.Elts {
			if kv, ok := elt.(*ast.KeyValueExpr); ok {
				if id, ok := kv.Key.(*ast.Ident); ok && len(fields) < 8 {
					fields = append(fields, id.Name)
				}
			}
		}
	}
	if len(fields) > 0 {
		return "将含 " + literal(strings.Join(fields, "、")) + " 字段的复合值传给 " + literal(name) + "。"
	}
	return "调用 " + literal(name) + "。"
}

// 只展示同一语句块中紧邻调用的错误出口，避免为不同作用域的同名变量建立因果关系。
func (f *flowFile) exitAfter(fn *ast.FuncDecl, site *ast.CallExpr, cite func(int) string) string {
	var out string
	ast.Inspect(fn.Body, func(n ast.Node) bool {
		if n == nil || n.Pos() > site.Pos() || n.End() < site.End() {
			return false
		}
		body, ok := n.(*ast.BlockStmt)
		if !ok {
			return true
		}
		for i, stmt := range body.List {
			assign, ok := stmt.(*ast.AssignStmt)
			if !ok || i+1 >= len(body.List) || len(assign.Rhs) != 1 || assign.Rhs[0] != site {
				continue
			}
			branch, ok := body.List[i+1].(*ast.IfStmt)
			if !ok || branch.Init != nil || len(branch.Body.List) != 1 {
				continue
			}
			ret, ok := branch.Body.List[0].(*ast.ReturnStmt)
			if !ok {
				continue
			}
			for _, lhs := range assign.Lhs {
				id, ok := lhs.(*ast.Ident)
				if !ok || id.Name == "_" {
					continue
				}
				cond := excerpt(f.fs, branch.Cond)
				if cond != id.Name+" != nil" {
					continue
				}
				action := "提前返回"
				if value := excerpt(f.fs, ret); value != "" {
					action = "执行 " + literal(value)
				}
				out = fmt.Sprintf("调用后若 %s%s，%s%s。", literal(cond), cite(f.line(branch)), action, cite(f.line(ret)))
				return false
			}
		}
		return true
	})
	return out
}
