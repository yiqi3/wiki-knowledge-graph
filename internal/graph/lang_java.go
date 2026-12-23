package graph

import (
	sitter "github.com/tree-sitter/go-tree-sitter"
	tree_sitter_java "github.com/tree-sitter/tree-sitter-java/bindings/go"
)

func init() {
	registerGrammar("java", func() *sitter.Language { return sitter.NewLanguage(tree_sitter_java.Language()) })
	registerLanguage("java", "java", javaCall, javaDefine)
	registerExtensions("java", ".java")
}

func javaCall(n *sitter.Node, src []byte) string {
	if n.Kind() != "method_invocation" {
		return ""
	}
	name := n.ChildByFieldName("name")
	if name == nil || name.Kind() != "identifier" {
		return ""
	}
	return nodeText(name, src)
}

// javaDefine 补充类与接口等类型定义，方法名由各自声明节点提供。
func javaDefine(n *sitter.Node, lang string, src []byte) string {
	switch n.Kind() {
	case "method_declaration", "constructor_declaration",
		"class_declaration", "interface_declaration", "enum_declaration",
		"record_declaration", "annotation_type_declaration":
		name := n.ChildByFieldName("name")
		if name == nil {
			return ""
		}
		return nodeText(name, src)
	}
	return ""
}
