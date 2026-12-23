package graph

import (
	sitter "github.com/tree-sitter/go-tree-sitter"
	tree_sitter_c_sharp "github.com/tree-sitter/tree-sitter-c-sharp/bindings/go"
)

func init() {
	registerGrammar("csharp", func() *sitter.Language { return sitter.NewLanguage(tree_sitter_c_sharp.Language()) })
	registerLanguage("csharp", "csharp", csharpCall, csharpDefine)
	registerExtensions("csharp", ".cs")
}

func csharpCall(n *sitter.Node, src []byte) string {
	if n.Kind() != "invocation_expression" {
		return ""
	}
	return csharpCallee(n.ChildByFieldName("function"), src)
}

// csharpCallee 只取被调方的最后一段名称，泛型与空条件调用按名称静态识别。
func csharpCallee(n *sitter.Node, src []byte) string {
	if n == nil {
		return ""
	}
	switch n.Kind() {
	case "identifier":
		return nodeText(n, src)
	case "generic_name":
		name := n.ChildByFieldName("name")
		if name == nil && n.NamedChildCount() > 0 {
			name = n.NamedChild(0)
		}
		if name != nil && name.Kind() == "identifier" {
			return nodeText(name, src)
		}
	case "member_access_expression", "member_binding_expression":
		return csharpCallee(n.ChildByFieldName("name"), src)
	case "parenthesized_expression":
		if n.NamedChildCount() > 0 {
			return csharpCallee(n.NamedChild(0), src)
		}
	}
	return ""
}

// csharpDefine 识别函数、本地函数与类型定义。
func csharpDefine(n *sitter.Node, lang string, src []byte) string {
	switch n.Kind() {
	case "method_declaration", "constructor_declaration", "local_function_statement",
		"class_declaration", "struct_declaration", "interface_declaration",
		"enum_declaration", "record_declaration", "delegate_declaration":
		name := n.ChildByFieldName("name")
		if name != nil && name.Kind() == "identifier" {
			return nodeText(name, src)
		}
	}
	return ""
}
