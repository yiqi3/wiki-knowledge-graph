package graph

import (
	sitter "github.com/tree-sitter/go-tree-sitter"
	tree_sitter_css "github.com/tree-sitter/tree-sitter-css/bindings/go"
)

func init() {
	registerGrammar("css", func() *sitter.Language { return sitter.NewLanguage(tree_sitter_css.Language()) })
	registerLanguage("css", "css", nil, nil)
	registerExtensions("css", ".css")
}
