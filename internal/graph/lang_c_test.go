package graph

import "testing"

func TestAnalyzeFileC(t *testing.T) {
	src := []byte(`struct Point {
    int x;
};

static int helper(int x) {
    return x + 1;
}

int main(void) {
    struct Point p;
    p.x = 1;
    return helper(p.x);
}
`)
	assertRustParsesCleanly(t, "c", src)
	a := NewAnalyzer()
	defer a.Close()
	nodes, edges, err := a.AnalyzeFile("point.c", src, "c")
	if err != nil {
		t.Fatalf("解析 C 失败: %v", err)
	}
	assertHasNode(t, nodes, KindFile, "point.c")
	assertHasNode(t, nodes, KindSymbol, "Point")
	assertHasNode(t, nodes, KindSymbol, "helper")
	assertHasNode(t, nodes, KindSymbol, "main")
	calls := findEdges(edges, RelCalls)
	if len(calls) != 1 {
		t.Fatalf("C 应产生一条 main->helper 调用边: %+v", calls)
	}
	assertCFamilyCallEdge(t, nodes, calls, "main", "helper")
}

func TestAnalyzeFileCHeaderExtension(t *testing.T) {
	a := NewAnalyzer()
	defer a.Close()
	nodes, _, err := a.AnalyzeFile("point.h", []byte("int helper(int x);\n"), "")
	if err != nil {
		t.Fatalf("按扩展名解析 C 头文件失败: %v", err)
	}
	assertHasNode(t, nodes, KindFile, "point.h")
}
