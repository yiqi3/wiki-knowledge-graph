package wikiexport

import (
	"repo-wiki/internal/model"
	"strings"
	"testing"
)

func TestGuardedSliceClaims(t *testing.T) {
	for _, s := range []string{"非空时复用底层数组", "先初始化容量，后续 append 复用切片", "只要切片不是 nil 就能复用。"} {
		if !missingCapacity(s) {
			t.Fatal(s)
		}
	}
	for _, s := range []string{"剩余容量足够时 append 复用底层数组。", "复用编解码器。", "不能保证复用切片。"} {
		if missingCapacity(s) {
			t.Fatal(s)
		}
	}
}

func TestTraceAllocationsAndNegatedClaim(t *testing.T) {
	a := newAudit("example.org/b")
	f := &source{FileEntry: model.FileEntry{Path: "load.go"}}
	file := a.add(f.Path, []byte(`package sample
 func Fetch(n int)[]byte{return read(n)}
 func read(n int)[]byte{return bytesFor(n)}
 func bytesFor(n int)[]byte{return make([]byte,0,n)}
 func fixed()[]byte{return make([]byte,5)}
 func closed(n int)func()[]byte{return func()[]byte{return make([]byte,n)}}
 `))
	f.flow = newFlowFile(a.fs, file)
	f.prepareSnippets(a.fs, file)
	a.check()
	start, step, finish := flowNode(f.Path, "Fetch", 2), flowNode(f.Path, "read", 3), flowNode(f.Path, "bytesFor", 4)
	c := catalog{Whole: unit{Files: []*source{f}, Calls: []call{{start, step, 2}, {step, finish, 3}}}}
	c.traceAllocations(a)
	body := c.Whole.costEvidence()
	if !strings.Contains(body, "Fetch → read → bytesFor") || !strings.Contains(body, "load.go#L4") || len(f.facts) != 3 {
		t.Fatal(body)
	}
	p := Prompt{Excerpts: c.Whole.samples()}
	if !p.fixedClaim(articleSection{Text: "Fetch 只作固定大小处理。"}) || p.fixedClaim(articleSection{Text: "不能证明 Fetch 仅有固定大小开销。"}) {
		t.Fatal("下游事实核对失败")
	}
}
func TestSemanticCostScope(t *testing.T) {
	p := Prompt{Overview: true, Excerpts: []snippet{{ID: 1, Package: "one"}, {ID: 2, Package: "two"}}}
	if !p.foreignCost(articleSection{Text: "one 与 two 依次写入", Refs: []int{1}}) || p.foreignCost(articleSection{Text: "one 写入", Refs: []int{1}}) {
		t.Fatal("错误的包名归属")
	}
}
func TestSynchronousProductionOnly(t *testing.T) {
	f := flowSource(t, "a.go", `package app
 func Run(){
 defer Clean()
 go Clean()
 Clean()
 }
 func Clean(){}
 `)
	callAt := func(i int) call { return call{flowNode("a.go", "Run", 2), flowNode("a.go", "Clean", 7), i} }
	m := unit{Files: []*source{f}, Calls: []call{callAt(3), callAt(4), callAt(5)}}
	if got := m.directProduction(); len(got) != 1 || got[0].Line != 5 {
		t.Fatal(got)
	}
}
