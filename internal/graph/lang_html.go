package graph

import (
	sitter "github.com/tree-sitter/go-tree-sitter"
	tree_sitter_html "github.com/tree-sitter/tree-sitter-html/bindings/go"
)

func init() {
	registerGrammar("html", func() *sitter.Language { return sitter.NewLanguage(tree_sitter_html.Language()) })
	registerLanguage("html", "html", nil, nil)
	registerExtensions("html", ".html")
}
