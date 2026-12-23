package graph

import (
	sitter "github.com/tree-sitter/go-tree-sitter"
	tree_sitter_cpp "github.com/tree-sitter/tree-sitter-cpp/bindings/go"
)

func init() {
	registerGrammar("cpp", func() *sitter.Language { return sitter.NewLanguage(tree_sitter_cpp.Language()) })
	registerLanguage("cpp", "cpp", cFamilyCall, cFamilyDefine)
	registerExtensions("cpp", ".cc", ".cpp", ".cxx", ".hpp", ".hh", ".hxx")
}
