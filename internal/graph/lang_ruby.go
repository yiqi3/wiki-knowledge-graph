package graph

import (
	sitter "github.com/tree-sitter/go-tree-sitter"
	tree_sitter_ruby "github.com/tree-sitter/tree-sitter-ruby/bindings/go"
)

func init() {
	registerGrammar("ruby", func() *sitter.Language { return sitter.NewLanguage(tree_sitter_ruby.Language()) })
	registerLanguage("ruby", "ruby", rubyCall, rubyDefine)
	registerExtensions("ruby", ".rb")
}

// rubyCall 只取静态方法名；send/public_send 的目标由运行期参数决定。
func rubyCall(n *sitter.Node, src []byte) string {
	if n.Kind() != "call" {
		return ""
	}
	name := nodeText(n.ChildByFieldName("method"), src)
	if name == "send" || name == "public_send" {
		return ""
	}
	return name
}

func rubyDefine(n *sitter.Node, _ string, src []byte) string {
	switch n.Kind() {
	case "method", "singleton_method", "class", "module":
		return nodeText(n.ChildByFieldName("name"), src)
	}
	return ""
}
