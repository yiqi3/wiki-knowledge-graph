package graph

import (
	"testing"

	sitter "github.com/tree-sitter/go-tree-sitter"
)

func TestAnalyzeFileRust(t *testing.T) {
	src := []byte(`struct Point {
    x: i32,
}

impl Point {
    fn new(x: i32) -> Self {
        Self { x }
    }

    fn value(&self) -> i32 {
        helper(self.x)
    }
}

fn helper(x: i32) -> i32 {
    x + 1
}

fn main() {
    let p = Point::new(2);
    let v = p.value();
    println!("{}", v);
}
`)
	assertRustParsesCleanly(t, "rust", src)
	a := NewAnalyzer()
	defer a.Close()
	nodes, edges, err := a.AnalyzeFile("lib.rs", src, "rust")
	if err != nil {
		t.Fatalf("解析 Rust 失败: %v", err)
	}
	assertHasNode(t, nodes, KindFile, "lib.rs")
	assertHasNode(t, nodes, KindSymbol, "Point")
	assertHasNode(t, nodes, KindSymbol, "new")
	assertHasNode(t, nodes, KindSymbol, "value")
	assertHasNode(t, nodes, KindSymbol, "helper")
	assertHasNode(t, nodes, KindSymbol, "main")
	calls := findEdges(edges, RelCalls)
	if len(calls) < 1 {
		t.Fatalf("Rust 应至少产生一条调用边: %+v", edges)
	}
	assertCFamilyCallEdge(t, nodes, calls, "value", "helper")
	assertCFamilyCallEdge(t, nodes, calls, "main", "value")
}

func TestAnalyzeFileRustExtensionInferred(t *testing.T) {
	a := NewAnalyzer()
	defer a.Close()
	nodes, _, err := a.AnalyzeFile("src/main.rs", []byte("fn main() {}\n"), "")
	if err != nil {
		t.Fatalf("按扩展名解析 Rust 失败: %v", err)
	}
	assertHasNode(t, nodes, KindSymbol, "main")
}

// assertRustParsesCleanly 直接校验语法树没有 error 节点。
func assertRustParsesCleanly(t *testing.T, grammar string, src []byte) {
	t.Helper()
	lang := grammarLanguage(grammar)
	if lang == nil {
		t.Fatalf("语法未注册: %s", grammar)
	}
	p := sitter.NewParser()
	defer p.Close()
	if err := p.SetLanguage(lang); err != nil {
		t.Fatalf("语法版本不兼容: %s %v", grammar, err)
	}
	tree := p.Parse(src, nil)
	if tree == nil {
		t.Fatalf("解析失败: %s", grammar)
	}
	defer tree.Close()
	if tree.RootNode().HasError() {
		t.Fatalf("语法树存在 error: %s", grammar)
	}
}
