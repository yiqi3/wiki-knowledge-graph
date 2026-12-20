package wikiexport

import (
	"fmt"
	"go/ast"
	"go/token"
	"strings"

	"repo-wiki/internal/model"
)

type flowKey struct {
	line int
	name string
}

type flowFile struct {
	fs    *token.FileSet
	decls map[flowKey]*ast.FuncDecl
	calls map[flowKey]*ast.CallExpr
}

// 图谱按行记录位置。同一行有多个同名调用时无法确定实参，闭包也不能归到外层函数。
func newFlowFile(fs *token.FileSet, file *ast.File) *flowFile {
	if file == nil {
		return nil
	}
	f := &flowFile{fs, map[flowKey]*ast.FuncDecl{}, map[flowKey]*ast.CallExpr{}}
	for _, d := range file.Decls {
		fn, ok := d.(*ast.FuncDecl)
		if !ok || fn.Body == nil {
			continue
		}
		f.decls[flowKey{f.line(fn), fn.Name.Name}] = fn
		ast.PreorderStack(fn.Body, nil, func(n ast.Node, parents []ast.Node) bool {
			c, ok := n.(*ast.CallExpr)
			if !ok || callIdent(c.Fun) == nil {
				return true
			}
			key := flowKey{f.line(c), callIdent(c.Fun).Name}
			if _, seen := f.calls[key]; seen {
				c = nil
			}
			for _, p := range parents {
				if _, closure := p.(*ast.FuncLit); closure {
					c = nil
					break
				}
			}
			f.calls[key] = c
			return true
		})
	}
	return f
}

func (f *flowFile) line(n ast.Node) int {
	return f.fs.PositionFor(n.Pos(), false).Line
}

func (f *flowFile) site(e *call) *ast.CallExpr {
	fn := f.decls[flowKey{e.From.StartLine, e.From.Name}]
	c := f.calls[flowKey{e.Line, e.To.Name}]
	if fn == nil || c == nil || c.Pos() < fn.Body.Pos() || c.End() > fn.Body.End() {
		return nil
	}
	return c
}

func (f *flowFile) describe(n model.GraphNode, e *call, cite func(int) string) string {
	if f == nil {
		return ""
	}
	fn := f.decls[flowKey{n.StartLine, n.Name}]
	if fn == nil {
		return ""
	}
	var b strings.Builder
	if fn.Recv != nil && len(fn.Recv.List) > 0 {
		if typ := excerpt(f.fs, fn.Recv.List[0].Type); typ != "" {
			b.WriteString("接收者 " + literal(typ) + "。")
		}
	}
	if sig := excerpt(f.fs, fn.Type); sig != "" {
		b.WriteString("签名 " + literal(sig) + "。")
	}
	var site *ast.CallExpr
	if e != nil {
		site = f.site(e)
	}
	if site != nil {
		b.WriteString(f.enclosing(fn, site, cite))
		b.WriteString(f.callContext(fn, site, cite))
		if exit := f.exitAfter(fn, site, cite); exit != "" {
			return b.String() + exit
		}
	}
	b.WriteString(f.localReturn(fn, site, cite))
	return b.String()
}

// 只解释包围调用点的最近一层判断，条件表达式和初始化语句自身不属于真分支。
func (f *flowFile) callContext(fn *ast.FuncDecl, site *ast.CallExpr, cite func(int) string) string {
	var condition, mode string
	var conditionLine int
	var statement ast.Node = site
	ast.Inspect(fn.Body, func(n ast.Node) bool {
		if n == nil || site.Pos() < n.Pos() || site.End() > n.End() {
			return false
		}
		switch v := n.(type) {
		case *ast.IfStmt:
			if test := excerpt(f.fs, v.Cond); test != "" && site.Pos() > v.Body.Pos() {
				state := "成立"
				if site.Pos() > v.Body.End() {
					state = "不成立"
				}
				condition = fmt.Sprintf("调用位于 %s %s的分支", literal(test), state)
				conditionLine = f.line(v)
			}
		case *ast.GoStmt:
			if v.Call == site {
				mode = "并发"
			}
		case *ast.DeferStmt:
			if v.Call == site {
				mode = "延迟"
			}
		case *ast.ReturnStmt, *ast.AssignStmt:
			if excerpt(f.fs, v) != "" {
				statement = v
			}
		}
		return n != site
	})
	if conditionLine > 0 {
		condition += cite(conditionLine) + "。"
	}
	if text := excerpt(f.fs, statement); text != "" {
		return condition + mode + "调用见 " + literal(text) + "。"
	}
	return condition + mode + f.callShape(site)
}

// 仅展示函数体第一层的单语句返回分支，避免将嵌套约束展开成独立判断。
func (f *flowFile) localReturn(fn *ast.FuncDecl, site *ast.CallExpr, cite func(int) string) string {
	body := fn.Body.List
	for _, s := range body {
		v, ok := s.(*ast.IfStmt)
		if !ok || len(v.Body.List) != 1 {
			continue
		}
		ret, ok := v.Body.List[0].(*ast.ReturnStmt)
		if !ok || site != nil && ret.Pos() <= site.Pos() && site.End() <= ret.End() {
			continue
		}
		test := excerpt(f.fs, v.Cond)
		if test == "" {
			continue
		}
		value := "返回"
		if text := excerpt(f.fs, ret); text != "" {
			value = "执行 " + literal(text)
		}
		return fmt.Sprintf("局部判断 %s%s，成立时%s%s。", literal(test), cite(f.line(v)), value, cite(f.line(ret)))
	}
	if len(body) > 0 {
		if ret, ok := body[len(body)-1].(*ast.ReturnStmt); ok && (site == nil || site.End() < ret.Pos()) {
			if text := excerpt(f.fs, ret); text != "" {
				return "末尾为 " + literal(text) + cite(f.line(ret)) + "。"
			}
		}
	}
	return ""
}
