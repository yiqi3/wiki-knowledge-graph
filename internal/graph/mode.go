package graph

import sitter "github.com/tree-sitter/go-tree-sitter"

// 图谱保留定义体中的可定位调用点。闭包里的调用不能据此断言在创建闭包时执行。
// go 和 defer 的参数先求值，因此仅标注紧邻语句的调用表达式。
func (e *extractor) callMode(n *sitter.Node) string {
	if e.language != "go" {
		return ""
	}
	mode := ""
	for p := n.Parent(); p != nil; p = p.Parent() {
		switch p.Kind() {
		case "func_literal":
			return "closure"
		case "function_declaration", "method_declaration":
			return mode
		case "go_statement", "defer_statement":
			if p.NamedChildCount() > 0 && p.NamedChild(0).Id() == n.Id() {
				if p.Kind() == "go_statement" {
					mode = "go"
				} else {
					mode = "defer"
				}
			}
		}
	}
	return mode
}
