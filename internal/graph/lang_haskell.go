package graph

import (
	sitter "github.com/tree-sitter/go-tree-sitter"
	tree_sitter_haskell "github.com/tree-sitter/tree-sitter-haskell/bindings/go"
)

func init() {
	registerGrammar("haskell", func() *sitter.Language { return sitter.NewLanguage(tree_sitter_haskell.Language()) })
	registerLanguage("haskell", "haskell", haskellCall, haskellDefine)
	registerExtensions("haskell", ".hs")
}

func haskellCall(n *sitter.Node, src []byte) string {
	if n.Kind() != "apply" {
		return ""
	}
	return haskellCallee(n.ChildByFieldName("function"), src)
}

// haskellCallee 支持变量与限定名；柯里化外层 apply 由内层负责，避免重复记呼叫点。
func haskellCallee(n *sitter.Node, src []byte) string {
	if n == nil {
		return ""
	}
	switch n.Kind() {
	case "variable":
		return nodeText(n, src)
	case "qualified":
		id := n.ChildByFieldName("id")
		if id != nil && id.Kind() == "variable" {
			return nodeText(id, src)
		}
	}
	return ""
}

// haskellDefine 识别函数、顶层绑定与类型类声明；局部 let/where 绑定不当作文件符号。
func haskellDefine(n *sitter.Node, _ string, src []byte) string {
	switch n.Kind() {
	case "function":
		return nodeText(n.ChildByFieldName("name"), src)
	case "bind":
		if parent := n.Parent(); parent != nil && parent.Kind() == "declarations" {
			return nodeText(n.ChildByFieldName("name"), src)
		}
	case "class", "data_type", "newtype", "type_synonym":
		return nodeText(n.ChildByFieldName("name"), src)
	}
	return ""
}
