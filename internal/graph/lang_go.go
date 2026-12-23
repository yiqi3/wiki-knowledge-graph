package graph

import (
	sitter "github.com/tree-sitter/go-tree-sitter"
	tree_sitter_go "github.com/tree-sitter/tree-sitter-go/bindings/go"
)

func init() {
	registerGrammar("go", func() *sitter.Language { return sitter.NewLanguage(tree_sitter_go.Language()) })
	registerLanguage("go", "go", goCall, nil)
	registerExtensions("go", ".go")
}

func goCall(n *sitter.Node, src []byte) string {
	if n.Kind() == "call_expression" {
		return goCallee(n.ChildByFieldName("function"), src)
	}
	return ""
}
