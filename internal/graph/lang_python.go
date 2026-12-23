package graph

import (
	sitter "github.com/tree-sitter/go-tree-sitter"
	tree_sitter_python "github.com/tree-sitter/tree-sitter-python/bindings/go"
)

func init() {
	registerGrammar("python", func() *sitter.Language { return sitter.NewLanguage(tree_sitter_python.Language()) })
	registerLanguage("python", "python", pyCall, nil)
	registerExtensions("python", ".py")
}

func pyCall(n *sitter.Node, src []byte) string {
	if n.Kind() == "call" {
		return pyCallee(n.ChildByFieldName("function"), src)
	}
	return ""
}
