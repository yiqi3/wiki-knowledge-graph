package wikiexport

import (
	"fmt"
	"go/ast"
	"go/token"
	"strings"
)

// 只用声明和已核对的示例入参，不猜协议对象如何构造。复杂参数使用声明中的局部形参名。
func usageLine(fs *token.FileSet, pkg string, fn *ast.FuncDecl, demo quickDemo) string {
	if fn.Type.TypeParams != nil {
		return ""
	}
	var args []string
	for _, p := range fn.Type.Params.List {
		if len(p.Names) == 0 {
			return ""
		}
		for _, n := range p.Names {
			if n.Name == "_" {
				return ""
			}
			arg := n.Name
			if _, ok := p.Type.(*ast.Ellipsis); ok {
				arg += "..."
			}
			args = append(args, arg)
		}
	}
	input := strings.Join(args, ", ")
	label := "调用形式"
	if demo.name != "" {
		input = demo.args
		label = "示例调用"
	}
	call := pkg + "." + fn.Name.Name + "(" + input + ")"
	var returns []string
	if fn.Type.Results != nil {
		for _, r := range fn.Type.Results.List {
			typ := excerpt(fs, r.Type)
			if typ == "" {
				return ""
			}
			for range max(1, len(r.Names)) {
				returns = append(returns, typ)
			}
		}
	}
	if len(returns) == 0 {
		return label + " " + literal(call)
	}
	last := len(returns) - 1
	err := returns[last] == "error"
	if err {
		returns = returns[:last]
	}
	var names []string
	for j := range returns {
		name := "value"
		if len(returns) > 1 {
			name = fmt.Sprintf("v%d", j+1)
		}
		names = append(names, name)
	}
	if err {
		names = append(names, "err")
	}
	out := label + " " + literal(strings.Join(names, ", ")+" := "+call)
	if err {
		out += "，先检查 " + literal("err != nil")
	}
	if len(returns) > 0 {
		out += "，" + map[bool]string{true: "成功后", false: ""}[err] + "取得 " + literal(strings.Join(returns, ", "))
	}
	return out
}
