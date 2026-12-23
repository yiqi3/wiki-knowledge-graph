package graph

import (
	sitter "github.com/tree-sitter/go-tree-sitter"
	tree_sitter_rust "github.com/tree-sitter/tree-sitter-rust/bindings/go"
)

func init() {
	registerGrammar("rust", func() *sitter.Language { return sitter.NewLanguage(tree_sitter_rust.Language()) })
	registerLanguage("rust", "rust", rustCall, rustDefine)
	registerExtensions("rust", ".rs")
}

// rustCall 只识别静态可确认的调用名；宏调用与动态函数指针不生成边。
func rustCall(n *sitter.Node, src []byte) string {
	if n.Kind() == "call_expression" {
		return rustCallee(n.ChildByFieldName("function"), src)
	}
	return ""
}

func rustCallee(n *sitter.Node, src []byte) string {
	if n == nil {
		return ""
	}
	switch n.Kind() {
	case "identifier", "field_identifier":
		return nodeText(n, src)
	case "scoped_identifier":
		return rustCallee(n.ChildByFieldName("name"), src)
	case "field_expression":
		return rustCallee(n.ChildByFieldName("field"), src)
	case "generic_function":
		return rustCallee(n.ChildByFieldName("function"), src)
	case "parenthesized_expression":
		if n.NamedChildCount() > 0 {
			return rustCallee(n.NamedChild(0), src)
		}
	}
	return ""
}

// rustDefine 识别函数、方法、结构体、枚举、trait 与类型别名定义。
func rustDefine(n *sitter.Node, lang string, src []byte) string {
	switch n.Kind() {
	case "function_item", "function_signature_item", "macro_definition",
		"struct_item", "enum_item", "union_item", "trait_item", "type_item":
		return nodeText(n.ChildByFieldName("name"), src)
	}
	return ""
}
