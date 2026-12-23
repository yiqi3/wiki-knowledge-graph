package graph

import "testing"

func TestAnalyzeFileCSharp(t *testing.T) {
	src := []byte(`namespace Demo;

public class App {
  public void Main() {
    Helper();
    this.Helper();
  }

  private void Helper() {}
}
`)
	assertGrammarNoError(t, "csharp", src)
	a := NewAnalyzer()
	defer a.Close()
	nodes, edges, err := a.AnalyzeFile("App.cs", src, "csharp")
	if err != nil {
		t.Fatalf("解析 C# 失败: %v", err)
	}
	assertHasNode(t, nodes, KindFile, "App.cs")
	assertHasNode(t, nodes, KindSymbol, "App")
	assertHasNode(t, nodes, KindSymbol, "Main")
	assertHasNode(t, nodes, KindSymbol, "Helper")
	calls := findEdges(edges, RelCalls)
	if len(calls) != 2 {
		t.Fatalf("C# 应产生 Main->Helper 的两条调用边: %+v", calls)
	}
	for _, e := range calls {
		if findNode(nodes, e.Src).Name != "Main" || findNode(nodes, e.Dst).Name != "Helper" {
			t.Fatalf("C# 调用边端点不对: %+v", e)
		}
	}
}
