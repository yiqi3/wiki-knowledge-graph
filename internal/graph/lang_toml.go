package graph

import (
	tree_sitter_toml "github.com/tree-sitter-grammars/tree-sitter-toml/bindings/go"
	sitter "github.com/tree-sitter/go-tree-sitter"
)

func init() {
	registerGrammar("toml", func() *sitter.Language { return sitter.NewLanguage(tree_sitter_toml.Language()) })
	registerLanguage("toml", "toml", nil, nil)
	registerExtensions("toml", ".toml")
}
