package graph

import (
	tree_sitter_xml "github.com/tree-sitter-grammars/tree-sitter-xml/bindings/go"
	sitter "github.com/tree-sitter/go-tree-sitter"
)

func init() {
	registerGrammar("xml", func() *sitter.Language { return sitter.NewLanguage(tree_sitter_xml.LanguageXML()) })
	registerLanguage("xml", "xml", nil, nil)
	registerExtensions("xml", ".xml")
}
