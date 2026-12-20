package wikiexport

import (
	"fmt"
	"go/ast"
	"go/format"
	"go/token"
	"strings"
)

// 只摘录单条返回的局部条件，避免把前置操作、外层约束解释为全局规则。
func guards(fs *token.FileSet, f *ast.File) []string {
	if f == nil {
		return nil
	}
	var out []string
	for _, decl := range f.Decls {
		fn, ok := decl.(*ast.FuncDecl)
		if !ok || fn.Body == nil {
			continue
		}
		ast.Inspect(fn.Body, func(n ast.Node) bool {
			if _, closure := n.(*ast.FuncLit); closure || len(out) >= 12 {
				return false
			}
			branch, ok := n.(*ast.IfStmt)
			if !ok || branch.Init != nil || len(branch.Body.List) != 1 {
				return true
			}
			ret, ok := branch.Body.List[0].(*ast.ReturnStmt)
			if !ok {
				return true
			}
			condition := excerpt(fs, branch.Cond)
			result := excerpt(fs, ret)
			if condition == "" || result == "" {
				return true
			}
			pos := fs.PositionFor(branch.If, false)
			end := fs.PositionFor(ret.Return, false)
			out = append(out, fmt.Sprintf("- %s 在 %s 判断 %s。该分支执行 %s，见 %s。", literal(fn.Name.Name), link(pos.Filename, pos.Line), literal(condition), literal(result), link(end.Filename, end.Line)))
			return true
		})
	}
	return out
}

// 避免在文档中复制字符串常量、复合字面量或闭包正文。摘录不参与远程提示。
func excerpt(fs *token.FileSet, n ast.Node) string {
	if n.End()-n.Pos() > 160 {
		return ""
	}
	safe := true
	ast.Inspect(n, func(node ast.Node) bool {
		switch v := node.(type) {
		case *ast.BasicLit:
			if v.Kind == token.STRING && v.Value != "\"\"" {
				safe = false
			}
		case *ast.FuncLit, *ast.CompositeLit:
			safe = false
		}
		return safe
	})
	var b strings.Builder
	if !safe || format.Node(&b, fs, n) != nil {
		return ""
	}
	return b.String()
}

func (m *unit) branches() string {
	var items []string
	for i := 0; i < 12 && len(items) < 12; i++ {
		added := false
		for _, f := range m.Files {
			if f.Test || len(f.Guards) <= i {
				continue
			}
			items = append(items, f.Guards[i])
			added = true
			if len(items) >= 12 {
				break
			}
		}
		if !added {
			break
		}
	}
	if len(items) == 0 {
		return ""
	}
	return "\n### 条件与返回值\n\n以下为源码中的局部分支。判断是否可达时还需检查外层条件和前面的返回语句。\n\n" + strings.Join(items, "\n") + "\n"
}
