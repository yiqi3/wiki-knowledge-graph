package graph

import (
	sitter "github.com/tree-sitter/go-tree-sitter"
	tree_sitter_bash "github.com/tree-sitter/tree-sitter-bash/bindings/go"
)

func init() {
	registerGrammar("bash", func() *sitter.Language { return sitter.NewLanguage(tree_sitter_bash.Language()) })
	registerLanguage("bash", "bash", bashCall, bashDefine)
	registerExtensions("bash", ".sh", ".bash")
}

func bashDefine(n *sitter.Node, _ string, src []byte) string {
	if n.Kind() != "function_definition" {
		return ""
	}
	return nodeText(n.ChildByFieldName("name"), src)
}

// bashCall 只识别字面命令名；变量展开、路径或复合命令名视为动态调用。
func bashCall(n *sitter.Node, src []byte) string {
	if n.Kind() != "command" {
		return ""
	}
	name := n.ChildByFieldName("name")
	if name == nil || name.Kind() != "command_name" || name.NamedChildCount() != 1 {
		return ""
	}
	word := name.NamedChild(0)
	if word == nil || word.Kind() != "word" {
		return ""
	}
	text := nodeText(word, src)
	if !bashIdentifier(text) {
		return ""
	}
	return text
}

func bashIdentifier(name string) bool {
	if name == "" {
		return false
	}
	for i, r := range name {
		switch {
		case r == '_', r >= 'a' && r <= 'z', r >= 'A' && r <= 'Z':
		case i > 0 && (r >= '0' && r <= '9' || r == '-'):
		default:
			return false
		}
	}
	return true
}
