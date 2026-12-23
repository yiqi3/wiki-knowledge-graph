package graph

import (
	"testing"

	sitter "github.com/tree-sitter/go-tree-sitter"
)

func TestAnalyzeFileBash(t *testing.T) {
	src := []byte(`#!/bin/bash
deploy() {
  build "$1"
  echo "done"
}

function build {
  local env=$1
  echo "$env"
}

main() {
  deploy prod
}
`)
	p := sitter.NewParser()
	defer p.Close()
	if err := p.SetLanguage(grammarLanguage("bash")); err != nil {
		t.Fatal(err)
	}
	tree := p.Parse(src, nil)
	defer tree.Close()
	if tree.RootNode().HasError() {
		t.Fatal("Bash 语法应无错误")
	}
	a := NewAnalyzer()
	defer a.Close()
	nodes, edges, err := a.AnalyzeFile("deploy.sh", src, "bash")
	if err != nil {
		t.Fatalf("解析 Bash 失败: %v", err)
	}
	for _, name := range []string{"deploy", "build", "main"} {
		assertHasNode(t, nodes, KindSymbol, name)
	}
	calls := findEdges(edges, RelCalls)
	if len(calls) == 0 {
		t.Fatal("Bash 应产生调用边")
	}
	found := false
	for _, e := range calls {
		if findNode(nodes, e.Src).Name == "deploy" && findNode(nodes, e.Dst).Name == "build" {
			found = true
		}
	}
	if !found {
		t.Fatalf("缺少 deploy -> build 调用边: %+v", calls)
	}
}
