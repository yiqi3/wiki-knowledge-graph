package graph

import (
	"testing"

	"repo-wiki/internal/model"
)

func TestAnalyzeFileGoNodesAndCalls(t *testing.T) {
	a := NewAnalyzer()
	defer a.Close()
	src := []byte(`package main

func main() {
	helper()
}

func helper() {
	println("ok")
}
`)
	nodes, edges, err := a.AnalyzeFile("main.go", src, "go")
	if err != nil {
		t.Fatalf("解析 Go 失败: %v", err)
	}
	assertHasNode(t, nodes, KindFile, "main.go")
	assertHasNode(t, nodes, KindSymbol, "main")
	assertHasNode(t, nodes, KindSymbol, "helper")
	calls := findEdges(edges, RelCalls)
	if len(calls) != 1 {
		t.Fatalf("应只有一条 main->helper 调用边: %+v", calls)
	}
	e := calls[0]
	if e.EvidenceType != EvidenceStaticAnalysis || e.Confidence != ConfidenceStatic {
		t.Fatalf("调用边证据不对: %+v", e)
	}
	if findNode(nodes, e.Src).Name != "main" || findNode(nodes, e.Dst).Name != "helper" {
		t.Fatalf("调用边端点不对: %+v", e)
	}
	if len(findEdges(edges, RelDefines)) != 2 {
		t.Fatalf("文件应定义两个符号: %+v", edges)
	}
}

func TestAnalyzeFileJS(t *testing.T) {
	a := NewAnalyzer()
	defer a.Close()
	src := []byte(`function main() {
  helper();
}
function helper() {}
`)
	nodes, edges, err := a.AnalyzeFile("app.js", src, "javascript")
	if err != nil {
		t.Fatalf("解析 JS 失败: %v", err)
	}
	assertHasNode(t, nodes, KindFile, "app.js")
	assertHasNode(t, nodes, KindSymbol, "main")
	assertHasNode(t, nodes, KindSymbol, "helper")
	if len(findEdges(edges, RelCalls)) != 1 {
		t.Fatalf("JS 应产生一条调用边: %+v", edges)
	}
}

func TestAnalyzeFilePythonAndPHP(t *testing.T) {
	a := NewAnalyzer()
	defer a.Close()
	py := []byte(`def main():
    helper()

def helper():
    pass
`)
	nodes, edges, err := a.AnalyzeFile("tool.py", py, "python")
	if err != nil {
		t.Fatalf("解析 Python 失败: %v", err)
	}
	assertHasNode(t, nodes, KindFile, "tool.py")
	assertHasNode(t, nodes, KindSymbol, "main")
	assertHasNode(t, nodes, KindSymbol, "helper")
	if len(findEdges(edges, RelCalls)) != 1 {
		t.Fatalf("Python 应产生一条调用边: %+v", edges)
	}
	php := []byte(`<?php
function main() {
    helper();
}
function helper() {}
`)
	nodes, edges, err = a.AnalyzeFile("tool.php", php, "php")
	if err != nil {
		t.Fatalf("解析 PHP 失败: %v", err)
	}
	assertHasNode(t, nodes, KindSymbol, "main")
	assertHasNode(t, nodes, KindSymbol, "helper")
	if len(findEdges(edges, RelCalls)) != 1 {
		t.Fatalf("PHP 应产生一条调用边: %+v", edges)
	}
}

func TestAnalyzeFileLowercaseLanguageAliases(t *testing.T) {
	a := NewAnalyzer()
	defer a.Close()
	nodes, _, err := a.AnalyzeFile("x.ts", []byte("function f() {}"), "typescript")
	if err != nil {
		t.Fatalf("解析 TS 失败: %v", err)
	}
	assertHasNode(t, nodes, KindSymbol, "f")
	nodes, _, err = a.AnalyzeFile("x.tsx", []byte("function f() { return <div/>; }"), "typescript")
	if err != nil {
		t.Fatalf("解析 TSX 失败: %v", err)
	}
	assertHasNode(t, nodes, KindSymbol, "f")
}

func TestAnalyzeFileSyntaxErrorNoPanic(t *testing.T) {
	a := NewAnalyzer()
	defer a.Close()
	for _, tc := range []struct{ path, lang, src string }{
		{"bad.go", "go", "package main\nfunc main( {\n"},
		{"bad.py", "python", "def main(:\n"},
	} {
		func() {
			defer func() {
				if r := recover(); r != nil {
					t.Fatalf("语法错误不应 panic: %v", r)
				}
			}()
			_, _, err := a.AnalyzeFile(tc.path, []byte(tc.src), tc.lang)
			if err == nil {
				t.Fatalf("语法错误应返回错误: %s", tc.path)
			}
		}()
	}
}

func TestAnalyzeFileDynamicCallNoConfirmedEdge(t *testing.T) {
	a := NewAnalyzer()
	defer a.Close()
	goSrc := []byte(`package main
import "reflect"
func main() {
	eval("x")
	reflect.ValueOf(main)
}
`)
	_, edges, err := a.AnalyzeFile("dyn.go", goSrc, "go")
	if err != nil {
		t.Fatalf("解析失败: %v", err)
	}
	for _, e := range edges {
		if e.Confidence == "confirmed" || e.EvidenceType == "confirmed" {
			t.Fatalf("动态调用不得产生 confirmed 边: %+v", e)
		}
	}
	if len(findEdges(edges, RelCalls)) != 0 {
		t.Fatalf("不存在同名函数时动态调用不应生成边: %+v", edges)
	}
	jsSrc := []byte("function run(f) { eval('x'); f(); }\n")
	_, edges, err = a.AnalyzeFile("dyn.js", jsSrc, "javascript")
	if err != nil {
		t.Fatalf("解析 JS 失败: %v", err)
	}
	for _, e := range edges {
		if e.Confidence == "confirmed" {
			t.Fatalf("动态调用不得产生 confirmed 边: %+v", e)
		}
	}
}

func TestAnalyzeFileRejectsUnknownLanguage(t *testing.T) {
	a := NewAnalyzer()
	defer a.Close()
	if _, _, err := a.AnalyzeFile("x.unknownext", []byte("not code"), ""); err == nil {
		t.Fatal("不支持的扩展名应返回错误")
	}
}

func TestCapabilityNotesNonEmpty(t *testing.T) {
	notes := CapabilityNotes()
	if len(notes) == 0 {
		t.Fatal("必须声明静态分析能力边界")
	}
}

func findNode(nodes []model.GraphNode, id string) model.GraphNode {
	for _, n := range nodes {
		if n.ID == id {
			return n
		}
	}
	return model.GraphNode{}
}

func findEdges(edges []model.GraphEdge, rel string) []model.GraphEdge {
	out := make([]model.GraphEdge, 0)
	for _, e := range edges {
		if e.RelType == rel {
			out = append(out, e)
		}
	}
	return out
}

func assertHasNode(t *testing.T, nodes []model.GraphNode, kind, name string) {
	t.Helper()
	for _, n := range nodes {
		if n.Kind == kind && n.Name == name && n.StartLine > 0 && n.EndLine >= n.StartLine {
			return
		}
	}
	t.Fatalf("缺少节点 kind=%s name=%s: %+v", kind, name, nodes)
}
