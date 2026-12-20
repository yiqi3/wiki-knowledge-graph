package graph

import (
	"strings"

	sitter "github.com/tree-sitter/go-tree-sitter"
)

func goCallee(n *sitter.Node, src []byte) string {
	if n == nil {
		return ""
	}
	switch n.Kind() {
	case "identifier":
		return nodeText(n, src)
	case "selector_expression":
		return nodeText(n.ChildByFieldName("field"), src)
	case "index_expression", "parenthesized_expression":
		if n.NamedChildCount() > 0 {
			return goCallee(n.NamedChild(0), src)
		}
	}
	return ""
}

func jsCallee(n *sitter.Node, src []byte) string {
	if n == nil {
		return ""
	}
	switch n.Kind() {
	case "identifier":
		return nodeText(n, src)
	case "member_expression":
		prop := n.ChildByFieldName("property")
		if prop != nil && (prop.Kind() == "property_identifier" || prop.Kind() == "private_property_identifier") {
			return nodeText(prop, src)
		}
	case "parenthesized_expression", "non_null_expression":
		if n.NamedChildCount() > 0 {
			return jsCallee(n.NamedChild(0), src)
		}
	}
	return ""
}

func pyCallee(n *sitter.Node, src []byte) string {
	if n == nil {
		return ""
	}
	switch n.Kind() {
	case "identifier":
		return nodeText(n, src)
	case "attribute":
		attr := n.ChildByFieldName("attribute")
		if attr != nil && attr.Kind() == "identifier" {
			return nodeText(attr, src)
		}
	}
	return ""
}

func phpCallee(n *sitter.Node, src []byte) string {
	switch n.Kind() {
	case "function_call_expression":
		fn := n.ChildByFieldName("function")
		if fn == nil {
			return ""
		}
		switch fn.Kind() {
		case "name":
			return nodeText(fn, src)
		case "qualified_name":
			return lastQualifiedPart(nodeText(fn, src))
		}
	default:
		name := n.ChildByFieldName("name")
		if name != nil && name.Kind() == "name" {
			return nodeText(name, src)
		}
	}
	return ""
}

func lastQualifiedPart(name string) string {
	name = strings.TrimSpace(name)
	if i := strings.LastIndex(name, "\\"); i >= 0 {
		name = name[i+1:]
	}
	return name
}
