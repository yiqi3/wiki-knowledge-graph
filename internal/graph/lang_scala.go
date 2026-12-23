package graph

import (
	sitter "github.com/tree-sitter/go-tree-sitter"
	tree_sitter_scala "github.com/tree-sitter/tree-sitter-scala/bindings/go"
)

func init() {
	registerGrammar("scala", func() *sitter.Language { return sitter.NewLanguage(tree_sitter_scala.Language()) })
	registerLanguage("scala", "scala", scalaCall, scalaDefine)
	registerExtensions("scala", ".scala", ".sc")
}

func scalaCall(n *sitter.Node, src []byte) string {
	if n.Kind() != "call_expression" {
		return ""
	}
	return scalaCallee(n.ChildByFieldName("function"), src)
}

// scalaCallee 支持顶层函数、字段选择与泛型函数；其他表达式返回空。
func scalaCallee(n *sitter.Node, src []byte) string {
	if n == nil {
		return ""
	}
	switch n.Kind() {
	case "identifier":
		return nodeText(n, src)
	case "field_expression":
		field := n.ChildByFieldName("field")
		if field != nil && field.Kind() == "identifier" {
			return nodeText(field, src)
		}
	case "generic_function":
		return scalaCallee(n.ChildByFieldName("function"), src)
	case "parenthesized_expression":
		if n.NamedChildCount() > 0 {
			return scalaCallee(n.NamedChild(0), src)
		}
	}
	return ""
}

// scalaDefine 识别函数与类、对象、特质、枚举定义。
func scalaDefine(n *sitter.Node, lang string, src []byte) string {
	switch n.Kind() {
	case "function_definition", "class_definition", "object_definition",
		"trait_definition", "enum_definition":
		name := n.ChildByFieldName("name")
		if name != nil && name.Kind() == "identifier" {
			return nodeText(name, src)
		}
	}
	return ""
}
