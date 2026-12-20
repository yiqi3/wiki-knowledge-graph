package graph

import (
	"fmt"

	sitter "github.com/tree-sitter/go-tree-sitter"

	"repo-wiki/internal/model"
)

type callRef struct {
	targetDir string
	callerID  string
	callee    string
	line      int
	endLine   int
}

type fileAnalysis struct {
	scope    BuildScope
	path     string
	language string
	nodes    []model.GraphNode
	edges    []model.GraphEdge
	calls    []callRef
}

type extractor struct {
	imports  map[string]string
	path     string
	fileID   string
	language string
	source   []byte
	nodes    []model.GraphNode
	edges    []model.GraphEdge
	calls    []callRef
	stack    []string
}

func (e *extractor) walk(n *sitter.Node) {
	if n == nil {
		return
	}
	// 匿名函数没有独立符号。将函数体里的调用归给创建者会虚构同步路径。
	if e.language == "go" && n.Kind() == "func_literal" {
		return
	}
	pushed := false
	if name := e.definedName(n); name != "" {
		start, end := nodeLines(n)
		sym := model.GraphNode{
			ID: fmt.Sprintf("symbol:%s:%s:%d", e.path, name, start), Kind: KindSymbol,
			Name: name, Path: e.path, Language: e.language, StartLine: start, EndLine: end,
		}
		e.nodes = append(e.nodes, sym)
		e.edges = append(e.edges, model.GraphEdge{
			Src: e.fileID, Dst: sym.ID, RelType: RelDefines, SourcePath: e.path,
			StartLine: start, EndLine: end, EvidenceType: EvidenceStaticAnalysis, Confidence: ConfidenceStatic,
		})
		e.stack = append(e.stack, sym.ID)
		pushed = true
	}
	if len(e.stack) > 0 {
		if callee := e.callName(n); callee != "" {
			start, end := nodeLines(n)
			target := e.importTarget(n)
			if target != externalPackage {
				e.calls = append(e.calls, callRef{callerID: e.stack[len(e.stack)-1], callee: callee, line: start, endLine: end, targetDir: target})
			}
		}
	}
	for i := uint(0); i < n.NamedChildCount(); i++ {
		e.walk(n.NamedChild(i))
	}
	if pushed {
		e.stack = e.stack[:len(e.stack)-1]
	}
}

// definedName 识别函数/方法定义；JS/TS 的变量箭头函数按声明名归为符号。
func (e *extractor) definedName(n *sitter.Node) string {
	switch n.Kind() {
	case "function_declaration", "method_declaration", "method_definition", "function_definition", "generator_function_declaration":
		return nodeText(n.ChildByFieldName("name"), e.source)
	case "function_expression", "function", "generator_function":
		if e.language == "javascript" || e.language == "typescript" {
			return nodeText(n.ChildByFieldName("name"), e.source)
		}
	case "variable_declarator":
		if e.language != "javascript" && e.language != "typescript" {
			return ""
		}
		value := n.ChildByFieldName("value")
		if value == nil {
			return ""
		}
		switch value.Kind() {
		case "arrow_function", "function_expression", "function", "generator_function":
			name := n.ChildByFieldName("name")
			if name != nil && name.Kind() == "identifier" {
				return nodeText(name, e.source)
			}
		}
	}
	return ""
}

// callName 提取静态可识别的被调名称；动态表达式返回空串，宁可不生成边。
func (e *extractor) callName(n *sitter.Node) string {
	switch e.language {
	case "go":
		if n.Kind() == "call_expression" {
			return goCallee(n.ChildByFieldName("function"), e.source)
		}
	case "javascript", "typescript":
		if n.Kind() == "call_expression" {
			return jsCallee(n.ChildByFieldName("function"), e.source)
		}
	case "python":
		if n.Kind() == "call" {
			return pyCallee(n.ChildByFieldName("function"), e.source)
		}
	case "php":
		switch n.Kind() {
		case "function_call_expression", "member_call_expression", "nullsafe_member_call_expression", "scoped_call_expression":
			return phpCallee(n, e.source)
		}
	}
	return ""
}

func nodeLines(n *sitter.Node) (int, int) {
	start := int(n.StartPosition().Row) + 1
	end := int(n.EndPosition().Row) + 1
	if end < start {
		end = start
	}
	return start, end
}

func nodeText(n *sitter.Node, src []byte) string {
	if n == nil {
		return ""
	}
	start, end := n.StartByte(), n.EndByte()
	if start > end || end > uint(len(src)) {
		return ""
	}
	return string(src[start:end])
}
