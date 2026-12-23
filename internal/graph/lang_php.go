package graph

import (
	sitter "github.com/tree-sitter/go-tree-sitter"
	tree_sitter_php "github.com/tree-sitter/tree-sitter-php/bindings/go"
)

func init() {
	registerGrammar("php", func() *sitter.Language { return sitter.NewLanguage(tree_sitter_php.LanguagePHP()) })
	registerLanguage("php", "php", phpCall, nil)
	registerExtensions("php", ".php")
}

func phpCall(n *sitter.Node, src []byte) string {
	switch n.Kind() {
	case "function_call_expression", "member_call_expression", "nullsafe_member_call_expression", "scoped_call_expression":
		return phpCallee(n, src)
	}
	return ""
}
