package graph

import (
	sitter "github.com/tree-sitter/go-tree-sitter"
	tree_sitter_c "github.com/tree-sitter/tree-sitter-c/bindings/go"
)

func init() {
	registerGrammar("c", func() *sitter.Language { return sitter.NewLanguage(tree_sitter_c.Language()) })
	registerLanguage("c", "c", cFamilyCall, cFamilyDefine)
	registerExtensions("c", ".c", ".h")
}

// cFamilyCall 被 C 与 C++ 共用；动态函数指针调用返回空，不编造调用边。
func cFamilyCall(n *sitter.Node, src []byte) string {
	if n.Kind() == "call_expression" {
		return cFamilyCallee(n.ChildByFieldName("function"), src)
	}
	return ""
}

func cFamilyCallee(n *sitter.Node, src []byte) string {
	if n == nil {
		return ""
	}
	switch n.Kind() {
	case "identifier", "field_identifier":
		return nodeText(n, src)
	case "field_expression":
		return cFamilyName(n.ChildByFieldName("field"), src)
	case "qualified_identifier", "template_function", "template_method":
		return cFamilyName(n.ChildByFieldName("name"), src)
	case "parenthesized_expression":
		if n.NamedChildCount() > 0 {
			return cFamilyCallee(n.NamedChild(0), src)
		}
	}
	return ""
}

// cFamilyDefine 被 C 与 C++ 共用；C++ 才出现的节点在 C 语法中不会命中。
func cFamilyDefine(n *sitter.Node, lang string, src []byte) string {
	switch n.Kind() {
	case "function_definition":
		return cFamilyName(n.ChildByFieldName("declarator"), src)
	case "class_specifier", "struct_specifier", "union_specifier", "enum_specifier":
		// 仅带 body 的才视为定义，避免把 `struct Point p;` 这类类型引用记成符号。
		if n.ChildByFieldName("body") == nil {
			return ""
		}
		return cFamilyName(n.ChildByFieldName("name"), src)
	case "type_definition":
		return cFamilyName(n.ChildByFieldName("declarator"), src)
	case "alias_declaration":
		if lang == "cpp" {
			return cFamilyName(n.ChildByFieldName("name"), src)
		}
	}
	return ""
}

// cFamilyName 剥掉指针、引用、括号与限定符，取声明符最内层的名字。
func cFamilyName(n *sitter.Node, src []byte) string {
	if n == nil {
		return ""
	}
	switch n.Kind() {
	case "identifier", "field_identifier", "type_identifier", "namespace_identifier",
		"operator_name", "destructor_name":
		return nodeText(n, src)
	case "qualified_identifier", "template_function", "template_method", "template_type":
		return cFamilyName(n.ChildByFieldName("name"), src)
	}
	if name := cFamilyName(n.ChildByFieldName("declarator"), src); name != "" {
		return name
	}
	if n.Kind() == "parenthesized_declarator" || n.Kind() == "reference_declarator" {
		for i := uint(0); i < n.NamedChildCount(); i++ {
			if name := cFamilyName(n.NamedChild(i), src); name != "" {
				return name
			}
		}
	}
	return ""
}
