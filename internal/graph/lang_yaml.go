package graph

import (
	tree_sitter_yaml "github.com/tree-sitter-grammars/tree-sitter-yaml/bindings/go"
	sitter "github.com/tree-sitter/go-tree-sitter"
)

func init() {
	registerGrammar("yaml", func() *sitter.Language { return sitter.NewLanguage(tree_sitter_yaml.Language()) })
	registerLanguage("yaml", "yaml", nil, nil)
	registerExtensions("yaml", ".yaml", ".yml")
}
