package graph

import (
	sitter "github.com/tree-sitter/go-tree-sitter"
	tree_sitter_javascript "github.com/tree-sitter/tree-sitter-javascript/bindings/go"
)

func init() {
	registerGrammar("javascript", func() *sitter.Language { return sitter.NewLanguage(tree_sitter_javascript.Language()) })
	registerLanguage("javascript", "javascript", jsCall, jsDefine)
	registerExtensions("javascript", ".js", ".mjs", ".cjs", ".jsx")
}

func jsCall(n *sitter.Node, src []byte) string {
	if n.Kind() == "call_expression" {
		return jsCallee(n.ChildByFieldName("function"), src)
	}
	return ""
}

// jsDefine 在通用定义识别外补充变量箭头函数与函数表达式。
func jsDefine(n *sitter.Node, lang string, src []byte) string {
	switch n.Kind() {
	case "function_declaration", "method_declaration", "method_definition", "generator_function_declaration":
		return nodeText(n.ChildByFieldName("name"), src)
	case "function_expression", "function", "generator_function":
		return nodeText(n.ChildByFieldName("name"), src)
	case "variable_declarator":
		value := n.ChildByFieldName("value")
		if value == nil {
			return ""
		}
		switch value.Kind() {
		case "arrow_function", "function_expression", "function", "generator_function":
			name := n.ChildByFieldName("name")
			if name != nil && name.Kind() == "identifier" {
				return nodeText(name, src)
			}
		}
	}
	return ""
}
