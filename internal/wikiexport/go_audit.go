package wikiexport

import (
	"errors"
	"go/ast"
	"go/parser"
	"go/token"
	"go/types"
	"maps"
	"path"
	"slices"
	"strings"

	"repo-wiki/internal/model"
)

// 仅解析快照内的本地包，不执行构建脚本，也不加载本机或网络上的依赖。
type goAudit struct {
	fs      *token.FileSet
	module  string
	files   map[string][]*ast.File
	checked map[string]*types.Package
	calls   map[goSite]bool
}
type goSite struct {
	file       string
	line       int
	target     string
	definition int
	name       string
}

func newAudit(module string) *goAudit {
	return &goAudit{token.NewFileSet(), module, map[string][]*ast.File{}, map[string]*types.Package{}, map[goSite]bool{}}
}

func (a *goAudit) add(name string, data []byte) *ast.File {
	if !strings.HasSuffix(name, ".go") {
		return nil
	}
	f, err := parser.ParseFile(a.fs, name, data, parser.SkipObjectResolution)
	if err != nil {
		return nil
	}
	pkg := path.Join(a.module, path.Dir(name))
	if strings.HasSuffix(f.Name.Name, "_test") && strings.HasSuffix(name, "_test.go") {
		pkg += ":test"
	}
	a.files[pkg] = append(a.files[pkg], f)
	return f
}

func (a *goAudit) check() {
	for _, pkg := range slices.Sorted(maps.Keys(a.files)) {
		_, _ = a.Import(pkg)
	}
}

// 未解析的外部类型只影响相关调用。使用物理位置防止行指令改变证据路径。
func (a *goAudit) Import(pkg string) (*types.Package, error) {
	p, seen := a.checked[pkg]
	if seen && p != nil {
		return p, nil
	}
	files := a.files[pkg]
	if seen || len(files) == 0 {
		return nil, errors.New("依赖缺失或循环导入")
	}
	a.checked[pkg] = nil
	info := &types.Info{Uses: map[*ast.Ident]types.Object{}}
	cfg := types.Config{Importer: a, Error: func(error) {}}
	p, _ = cfg.Check(pkg, a.fs, files, info)
	a.checked[pkg] = p
	for _, f := range files {
		ast.Inspect(f, func(n ast.Node) bool {
			c, ok := n.(*ast.CallExpr)
			if !ok {
				return true
			}
			fn, ok := info.Uses[callIdent(c.Fun)].(*types.Func)
			if !ok || !fn.Pos().IsValid() {
				return true
			}
			src := a.fs.PositionFor(c.Pos(), false)
			dst := a.fs.PositionFor(fn.Pos(), false)
			if strings.HasSuffix(dst.Filename, "_test.go") && (!strings.HasSuffix(src.Filename, "_test.go") || path.Dir(src.Filename) != path.Dir(dst.Filename)) {
				return true
			}
			a.calls[goSite{src.Filename, src.Line, dst.Filename, dst.Line, fn.Name()}] = true
			return true
		})
	}
	return p, nil
}

func callIdent(expr ast.Expr) *ast.Ident {
	switch n := ast.Unparen(expr).(type) {
	case *ast.Ident:
		return n
	case *ast.SelectorExpr:
		return n.Sel
	case *ast.IndexExpr:
		return callIdent(n.X)
	case *ast.IndexListExpr:
		return callIdent(n.X)
	}
	return nil
}

func (a *goAudit) permits(e model.GraphEdge, dst model.GraphNode) bool {
	return !strings.HasSuffix(e.SourcePath, ".go") || a.calls[goSite{e.SourcePath, e.StartLine, dst.Path, dst.StartLine, dst.Name}]
}
