package graph

import (
	"testing"

	sitter "github.com/tree-sitter/go-tree-sitter"
)

func TestAnalyzeFileJava(t *testing.T) {
	src := []byte(`package demo;

class App {
  void main() {
    helper();
  }

  void helper() {}
}
`)
	assertGrammarNoError(t, "java", src)
	a := NewAnalyzer()
	defer a.Close()
	nodes, edges, err := a.AnalyzeFile("App.java", src, "java")
	if err != nil {
		t.Fatalf("解析 Java 失败: %v", err)
	}
	assertHasNode(t, nodes, KindFile, "App.java")
	assertHasNode(t, nodes, KindSymbol, "App")
	assertHasNode(t, nodes, KindSymbol, "main")
	assertHasNode(t, nodes, KindSymbol, "helper")
	calls := findEdges(edges, RelCalls)
	if len(calls) != 1 {
		t.Fatalf("Java 应只有一条 main->helper 调用边: %+v", calls)
	}
	if findNode(nodes, calls[0].Src).Name != "main" || findNode(nodes, calls[0].Dst).Name != "helper" {
		t.Fatalf("Java 调用边端点不对: %+v", calls[0])
	}
}

func assertGrammarNoError(t *testing.T, grammar string, src []byte) {
	t.Helper()
	p := sitter.NewParser()
	defer p.Close()
	if err := p.SetLanguage(grammarLanguage(grammar)); err != nil {
		t.Fatalf("设置 %s 语法失败: %v", grammar, err)
	}
	tree := p.Parse(src, nil)
	defer tree.Close()
	if tree.RootNode().HasError() {
		t.Fatalf("%s 测试源码应无语法错误", grammar)
	}
}
