package wikiexport

import (
	"go/ast"
	"go/format"
	"go/parser"
	"go/token"
	"strings"
)

// 只从单个片段提取返回事实；不做类型检查，也不推断被调函数的行为。
type funcFact struct {
	name, receiver           string
	sliceResult, errorResult bool
	cleanReturns             bool
	nonNilSlice, nonNilError bool
}

func receiverName(recv *ast.FieldList) string {
	if recv == nil || len(recv.List) == 0 {
		return ""
	}
	return baseTypeName(recv.List[0].Type)
}

// 去掉指针、泛型参数和括号后取类型名，嵌入包名时只保留类型部分。
func baseTypeName(e ast.Expr) string {
	switch t := e.(type) {
	case *ast.StarExpr:
		return baseTypeName(t.X)
	case *ast.IndexExpr:
		return baseTypeName(t.X)
	case *ast.IndexListExpr:
		return baseTypeName(t.X)
	case *ast.ParenExpr:
		return baseTypeName(t.X)
	case *ast.Ident:
		return t.Name
	case *ast.SelectorExpr:
		return t.Sel.Name
	}
	return ""
}

func typeText(fs *token.FileSet, e ast.Expr) string {
	var b strings.Builder
	if format.Node(&b, fs, e) != nil {
		return ""
	}
	return b.String()
}

// 返回类型只区分切片、error 与其他；有名称的返回字段按名称个数展开。
func resultKinds(fs *token.FileSet, results *ast.FieldList) []int {
	if results == nil {
		return nil
	}
	var kinds []int
	for _, field := range results.List {
		kind := 0
		switch typ := typeText(fs, field.Type); {
		case strings.HasPrefix(typ, "[]"):
			kind = 1
		case typ == "error":
			kind = 2
		}
		for range max(1, len(field.Names)) {
			kinds = append(kinds, kind)
		}
	}
	return kinds
}

func nilIdent(e ast.Expr) bool {
	id, ok := ast.Unparen(e).(*ast.Ident)
	return ok && id.Name == "nil"
}

func snippetFact(code string) *funcFact {
	if strings.TrimSpace(code) == "" {
		return nil
	}
	fs := token.NewFileSet()
	file, err := parser.ParseFile(fs, "snippet.go", "package p\n"+code, parser.SkipObjectResolution)
	if err != nil || len(file.Decls) != 1 {
		return nil
	}
	fn, ok := file.Decls[0].(*ast.FuncDecl)
	if !ok || fn.Body == nil {
		return nil
	}
	f := &funcFact{name: fn.Name.Name, receiver: receiverName(fn.Recv), cleanReturns: true}
	kinds := resultKinds(fs, fn.Type.Results)
	for _, kind := range kinds {
		f.sliceResult = f.sliceResult || kind == 1
		f.errorResult = f.errorResult || kind == 2
	}
	returns := 0
	ast.Inspect(fn.Body, func(n ast.Node) bool {
		if _, ok := n.(*ast.FuncLit); ok {
			return false
		}
		ret, ok := n.(*ast.ReturnStmt)
		if !ok {
			return true
		}
		returns++
		// 裸返回或数量不符时无法逐位对应，整条片段的事实都放弃。
		if len(ret.Results) != len(kinds) {
			f.cleanReturns = false
			return true
		}
		for i, e := range ret.Results {
			switch kinds[i] {
			case 1:
				f.nonNilSlice = f.nonNilSlice || !nilIdent(e)
			case 2:
				f.nonNilError = f.nonNilError || !nilIdent(e)
			}
		}
		return true
	})
	f.cleanReturns = f.cleanReturns && returns > 0
	return f
}

func snippetFacts(ex []snippet) []*funcFact {
	out := make([]*funcFact, len(ex))
	for i, s := range ex {
		// 截断片段只保留前缀，后面的返回分支看不到，不能据此断言全部返回形状。
		if s.Partial {
			continue
		}
		out[i] = snippetFact(s.Code)
	}
	return out
}
