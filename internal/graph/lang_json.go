package graph

import (
	sitter "github.com/tree-sitter/go-tree-sitter"
	tree_sitter_json "github.com/tree-sitter/tree-sitter-json/bindings/go"
)

func init() {
	registerGrammar("json", func() *sitter.Language { return sitter.NewLanguage(tree_sitter_json.Language()) })
	registerLanguage("json", "json", nil, nil)
	registerExtensions("json", ".json")
}
