package graph

import "testing"

func TestAnalyzeFileScala(t *testing.T) {
	src := []byte(`package demo

class App {
  def main(): Unit = {
    helper()
  }

  def helper(): Unit = {}
}
`)
	assertGrammarNoError(t, "scala", src)
	a := NewAnalyzer()
	defer a.Close()
	nodes, edges, err := a.AnalyzeFile("App.scala", src, "scala")
	if err != nil {
		t.Fatalf("解析 Scala 失败: %v", err)
	}
	assertHasNode(t, nodes, KindFile, "App.scala")
	assertHasNode(t, nodes, KindSymbol, "App")
	assertHasNode(t, nodes, KindSymbol, "main")
	assertHasNode(t, nodes, KindSymbol, "helper")
	calls := findEdges(edges, RelCalls)
	if len(calls) != 1 {
		t.Fatalf("Scala 应只有一条 main->helper 调用边: %+v", calls)
	}
	if findNode(nodes, calls[0].Src).Name != "main" || findNode(nodes, calls[0].Dst).Name != "helper" {
		t.Fatalf("Scala 调用边端点不对: %+v", calls[0])
	}
}
