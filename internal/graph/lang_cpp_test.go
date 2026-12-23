package graph

import "testing"

func TestAnalyzeFileCpp(t *testing.T) {
	src := []byte(`namespace math {

class Counter {
public:
    int add(int x) {
        return helper(x);
    }
};

}  // namespace math

int helper(int x) {
    return x + 1;
}

int main() {
    math::Counter c;
    return c.add(2);
}
`)
	assertRustParsesCleanly(t, "cpp", src)
	a := NewAnalyzer()
	defer a.Close()
	nodes, edges, err := a.AnalyzeFile("counter.cpp", src, "cpp")
	if err != nil {
		t.Fatalf("解析 C++ 失败: %v", err)
	}
	assertHasNode(t, nodes, KindFile, "counter.cpp")
	assertHasNode(t, nodes, KindSymbol, "Counter")
	assertHasNode(t, nodes, KindSymbol, "add")
	assertHasNode(t, nodes, KindSymbol, "helper")
	assertHasNode(t, nodes, KindSymbol, "main")
	calls := findEdges(edges, RelCalls)
	if len(calls) != 2 {
		t.Fatalf("C++ 应产生 add->helper 与 main->add 两条调用边: %+v", calls)
	}
	assertCFamilyCallEdge(t, nodes, calls, "add", "helper")
	assertCFamilyCallEdge(t, nodes, calls, "main", "add")
}

func TestAnalyzeFileCppExtensions(t *testing.T) {
	a := NewAnalyzer()
	defer a.Close()
	for _, path := range []string{"a.cc", "a.hpp", "a.hh", "a.hxx", "a.cxx"} {
		nodes, _, err := a.AnalyzeFile(path, []byte("int main() { return 0; }\n"), "")
		if err != nil {
			t.Fatalf("按扩展名解析 C++ 失败 %s: %v", path, err)
		}
		assertHasNode(t, nodes, KindSymbol, "main")
	}
}
