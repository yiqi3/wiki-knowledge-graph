package graph

import (
	"testing"

	sitter "github.com/tree-sitter/go-tree-sitter"
)

func TestAnalyzeFileHaskell(t *testing.T) {
	src := []byte(`module Main where

add :: Int -> Int -> Int
add x y = helper x + helper y

helper :: Int -> Int
helper n = n * 2

main :: IO ()
main = do
  print (add 1 (helper 2))
`)
	p := sitter.NewParser()
	defer p.Close()
	if err := p.SetLanguage(grammarLanguage("haskell")); err != nil {
		t.Fatal(err)
	}
	tree := p.Parse(src, nil)
	defer tree.Close()
	if tree.RootNode().HasError() {
		t.Fatal("Haskell 语法应无错误")
	}
	a := NewAnalyzer()
	defer a.Close()
	nodes, edges, err := a.AnalyzeFile("Main.hs", src, "haskell")
	if err != nil {
		t.Fatalf("解析 Haskell 失败: %v", err)
	}
	for _, name := range []string{"add", "helper", "main"} {
		assertHasNode(t, nodes, KindSymbol, name)
	}
	calls := findEdges(edges, RelCalls)
	if len(calls) == 0 {
		t.Fatal("Haskell 应产生调用边")
	}
	found := false
	for _, e := range calls {
		if findNode(nodes, e.Src).Name == "add" && findNode(nodes, e.Dst).Name == "helper" {
			found = true
		}
	}
	if !found {
		t.Fatalf("缺少 add -> helper 调用边: %+v", calls)
	}
}
