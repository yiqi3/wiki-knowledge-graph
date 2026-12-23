package graph

import (
	sitter "github.com/tree-sitter/go-tree-sitter"
	tree_sitter_typescript "github.com/tree-sitter/tree-sitter-typescript/bindings/go"
)

func init() {
	registerGrammar("typescript", func() *sitter.Language { return sitter.NewLanguage(tree_sitter_typescript.LanguageTypescript()) })
	registerGrammar("tsx", func() *sitter.Language { return sitter.NewLanguage(tree_sitter_typescript.LanguageTSX()) })
	registerLanguage("typescript", "typescript", jsCall, jsDefine)
	registerExtensions("typescript", ".ts", ".tsx")
}
