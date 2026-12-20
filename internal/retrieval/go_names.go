package retrieval

import (
	"go/ast"
	"go/parser"
	"go/token"
	"path"
	"reflect"
	"slices"
	"strconv"
	"strings"
)

// 只在全文索引已筛出的 Go 文件上核对源码，避免将注释、字符串或相似名称当作引用。
type GoMatch struct {
	Import      string
	Name        string
	Line        int
	Declaration bool
	PackageFunc bool
}

func GoNames(body string, names []string) []GoMatch {
	fs := token.NewFileSet()
	f, err := parser.ParseFile(fs, "", body, parser.SkipObjectResolution)
	if err != nil {
		return nil
	}
	found := map[string]GoMatch{}
	add := func(name string, at token.Pos, decl bool) {
		if !slices.Contains(names, name) {
			return
		}
		if old, ok := found[name]; ok && (old.Declaration || !decl) {
			return
		}
		found[name] = GoMatch{Name: name, Line: fs.PositionFor(at, false).Line, Declaration: decl}
	}
	for _, d := range f.Decls {
		switch node := d.(type) {
		case *ast.FuncDecl:
			add(node.Name.Name, node.Name.Pos(), true)
			if m, ok := found[node.Name.Name]; ok && node.Recv == nil {
				m.PackageFunc = true
				m.Line = fs.PositionFor(node.Name.Pos(), false).Line
				found[node.Name.Name] = m
			}
		case *ast.GenDecl:
			for _, spec := range node.Specs {
				declaredNames(spec, add)
			}
		}
	}
	imports := ImportPaths(f)
	ast.Inspect(f, func(n ast.Node) bool {
		if sel, ok := n.(*ast.SelectorExpr); ok {
			if base, ok := sel.X.(*ast.Ident); ok && imports[base.Name] != "" {
				add(sel.Sel.Name, sel.Sel.Pos(), false)
				if m, ok := found[sel.Sel.Name]; ok && !m.Declaration && m.Import == "" {
					m.Import = imports[base.Name]
					found[m.Name] = m
				}
			}
		}
		if id, ok := n.(*ast.Ident); ok && id != f.Name {
			add(id.Name, id.Pos(), false)
		}
		return true
	})
	var matches []GoMatch
	for _, name := range names {
		if m, ok := found[name]; ok {
			matches = append(matches, m)
		}
	}
	return matches
}

func declaredNames(spec ast.Spec, add func(string, token.Pos, bool)) {
	switch s := spec.(type) {
	case *ast.ValueSpec:
		for _, n := range s.Names {
			add(n.Name, n.Pos(), true)
		}
	case *ast.TypeSpec:
		add(s.Name.Name, s.Name.Pos(), true)
		var fields *ast.FieldList
		switch typ := s.Type.(type) {
		case *ast.StructType:
			fields = typ.Fields
		case *ast.InterfaceType:
			fields = typ.Methods
		}
		if fields == nil {
			return
		}
		for _, field := range fields.List {
			for _, n := range field.Names {
				add(n.Name, n.Pos(), true)
			}
			if field.Tag == nil {
				continue
			}
			raw, err := strconv.Unquote(field.Tag.Value)
			if err != nil {
				continue
			}
			for _, key := range []string{"yaml", "json", "toml", "mapstructure"} {
				tag, _, _ := strings.Cut(reflect.StructTag(raw).Get(key), ",")
				if tag != "" && tag != "-" {
					add(tag, field.Pos(), true)
				}
			}
		}
	}
}

// 显式别名优先。没有显式别名时只知道导入路径末段，不能据此推断运行时接收者。
func ImportPaths(f *ast.File) map[string]string {
	imports := map[string]string{}
	for _, spec := range f.Imports {
		value, err := strconv.Unquote(spec.Path.Value)
		if err != nil {
			continue
		}
		alias := path.Base(value)
		if spec.Name != nil {
			alias = spec.Name.Name
		}
		if alias != "." && alias != "_" {
			imports[alias] = value
		}
	}
	return imports
}
