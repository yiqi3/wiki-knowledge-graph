package graph

import (
	"testing"

	sitter "github.com/tree-sitter/go-tree-sitter"
)

func TestAnalyzeFileRuby(t *testing.T) {
	src := []byte(`class Greeter
  def run
    helper("x")
  end

  def self.build
    make()
  end
end

def helper(name)
  puts(name)
end

def make
  helper("y")
end
`)
	p := sitter.NewParser()
	defer p.Close()
	if err := p.SetLanguage(grammarLanguage("ruby")); err != nil {
		t.Fatal(err)
	}
	tree := p.Parse(src, nil)
	defer tree.Close()
	if tree.RootNode().HasError() {
		t.Fatal("Ruby 语法应无错误")
	}
	a := NewAnalyzer()
	defer a.Close()
	nodes, edges, err := a.AnalyzeFile("greeter.rb", src, "ruby")
	if err != nil {
		t.Fatalf("解析 Ruby 失败: %v", err)
	}
	for _, name := range []string{"Greeter", "run", "build", "helper", "make"} {
		assertHasNode(t, nodes, KindSymbol, name)
	}
	calls := findEdges(edges, RelCalls)
	if len(calls) == 0 {
		t.Fatal("Ruby 应产生调用边")
	}
	found := false
	for _, e := range calls {
		if findNode(nodes, e.Src).Name == "run" && findNode(nodes, e.Dst).Name == "helper" {
			found = true
		}
	}
	if !found {
		t.Fatalf("缺少 run -> helper 调用边: %+v", calls)
	}
}
