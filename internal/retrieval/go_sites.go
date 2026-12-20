package retrieval

import (
	"go/ast"
	"go/parser"
	"go/token"
	"regexp"
	"strconv"
)

// 静态注册、处理函数和参数类型是三种不同的源码线索，不生成运行时调用边。
type SiteKind string

const (
	Registration SiteKind = "静态注册名"
	Handler      SiteKind = "注册处理函数"
	Parameter    SiteKind = "入参类型声明"
	TableSchema  SiteKind = "建表语句"
	TableAccess  SiteKind = "SQL 表引用"
	ColumnAccess SiteKind = "SQL 字段引用"
)

type GoSite struct {
	Package string
	Next    string
	Line    int
}

// 同时点名表与字段时，多表连接须出现显式表限定名，不猜测别名指向。
type SiteQuery struct {
	Name      string
	Table     string
	Kind      SiteKind
	WithInput bool
}

func (q SiteQuery) IsSQL() bool {
	return q.Kind == TableSchema || q.Kind == TableAccess || q.Kind == ColumnAccess
}

func FindGoSite(body string, q SiteQuery) (GoSite, bool) {
	fs := token.NewFileSet()
	f, err := parser.ParseFile(fs, "", body, 0)
	if err != nil || q.Name == "" {
		return GoSite{}, false
	}
	site := GoSite{Package: f.Name.Name}
	ast.Inspect(f, func(n ast.Node) bool {
		if site.Line != 0 && site.Next == "" {
			return false
		}
		if q.IsSQL() {
			if op, ok := n.(*ast.BinaryExpr); ok && op.Op == token.ADD {
				return false
			}
			if lit, ok := n.(*ast.BasicLit); ok && lit.Kind == token.STRING {
				if offset, ok := sqlLocation(lit.Value, q); ok {
					site.Line = fs.PositionFor(lit.Pos(), false).Line + offset
				}
			}
			return true
		}
		if q.Kind == Parameter {
			if _, ok := n.(*ast.FuncDecl); ok {
				return false
			}
			if _, ok := n.(*ast.FuncLit); ok {
				return false
			}
		}
		pos, next := siteAt(n, q.Name, q.Kind)
		if pos.IsValid() {
			if site.Line != 0 {
				site.Next = ""
				return false
			}
			site.Line = fs.PositionFor(pos, false).Line
			site.Next = next
		}
		return true
	})
	return site, site.Line != 0
}

func siteAt(n ast.Node, name string, kind SiteKind) (token.Pos, string) {
	switch node := n.(type) {
	case *ast.CallExpr:
		if kind == Registration {
			return registeredHandler(node, name)
		}
	case *ast.FuncDecl:
		if kind == Handler && node.Recv == nil && node.Name.Name == name && node.Body != nil {
			return node.Name.Pos(), parameterName(node.Type.Params)
		}
	case *ast.TypeSpec:
		if kind == Parameter && node.Name.Name == name {
			return node.Name.Pos(), ""
		}
	}
	return token.NoPos, ""
}

func registeredHandler(c *ast.CallExpr, name string) (token.Pos, string) {
	var fn string
	switch v := c.Fun.(type) {
	case *ast.Ident:
		fn = v.Name
	case *ast.SelectorExpr:
		fn = v.Sel.Name
	}
	if !registrationCall.MatchString(fn) {
		return token.NoPos, ""
	}
	for i, expr := range c.Args {
		if i+1 >= len(c.Args) {
			break
		}
		if addr, ok := expr.(*ast.UnaryExpr); ok && addr.Op == token.AND {
			expr = addr.X
		}
		spec, ok := expr.(*ast.CompositeLit)
		if !ok {
			continue
		}
		handler, ok := c.Args[i+1].(*ast.Ident)
		if !ok || handler.Name == "nil" || handler.Obj != nil && handler.Obj.Kind != ast.Fun {
			continue
		}
		for _, element := range spec.Elts {
			kv, ok := element.(*ast.KeyValueExpr)
			if !ok {
				continue
			}
			key, ok := kv.Key.(*ast.Ident)
			if !ok || (key.Name != "Name" && key.Name != "Method") {
				continue
			}
			lit, ok := kv.Value.(*ast.BasicLit)
			if !ok || lit.Kind != token.STRING {
				continue
			}
			if value, err := strconv.Unquote(lit.Value); err == nil && value == name {
				return lit.Pos(), handler.Name
			}
		}
	}
	return token.NoPos, ""
}

var registrationCall = regexp.MustCompile(`^(?:[Aa]dd|[Rr]egister|[Bb]ind|[Hh]andle)(?:[A-Z_]|$)`)
var requestType = regexp.MustCompile(`(?:Input|Args|Params|Request)$`)

func parameterName(params *ast.FieldList) string {
	if params == nil {
		return ""
	}
	var name string
	for _, p := range params.List {
		expr := p.Type
		if ptr, ok := expr.(*ast.StarExpr); ok {
			expr = ptr.X
		}
		id, ok := expr.(*ast.Ident)
		if !ok || !requestType.MatchString(id.Name) {
			continue
		}
		if name != "" {
			return ""
		}
		name = id.Name
	}
	return name
}
