package wikiexport

import (
	"strings"
	"testing"
)

func TestOverviewCoversNamedPackagesBeforeRedundantLinks(t *testing.T) {
	m := &unit{ID: "project", article: &article{Sections: []articleSection{{Text: "alpha、beta、gamma 和 delta 分别提供转换。", Refs: []int{1, 2}}}}}
	for i, pkg := range []string{"alpha", "alpha", "beta", "gamma", "delta", "tests"} {
		m.excerpts = append(m.excerpts, snippet{ID: i + 1, file: pkg + "/file.go", Package: pkg, line: i + 1, Test: pkg == "tests"})
	}
	out := m.references(0)
	for _, pkg := range []string{"alpha", "beta", "gamma", "delta"} {
		if strings.Count(out, "file://"+pkg+"/") != 1 {
			t.Fatal(out)
		}
	}
	if strings.Contains(out, "tests") {
		t.Fatal(out)
	}
}
func TestFlowExplainsSwitchRangeErrorAndComposite(t *testing.T) {
	src := flowSource(t, "api.go", `package api
 func Entry(k int, xs []int)error{
 switch k{
 case 2:
 for _,x:=range xs{
 err:=Write(struct{ID int;Text string}{ID:x,Text:"secret"})
 if err!=nil{return err}
 }
 }
 return nil
 }
 func Write(v any)error{return nil}
 `)
	e := call{flowNode("api.go", "Entry", 2), flowNode("api.go", "Write", 12), 6}
	text := src.flow.describe(e.From, &e, func(int) string { return "" })
	for _, want := range []string{"switch k / case 2", "遍历", "xs", "ID、Text", "err != nil", "return err"} {
		if !strings.Contains(text, want) {
			t.Fatal(want, text)
		}
	}
	if strings.Contains(text, "secret") {
		t.Fatal(text)
	}
}
func TestEntryFlowAndInternalScope(t *testing.T) {
	c := quickFixture(t, "example.org/data", map[string]string{
		"internal/impl/x.go": "package impl\nfunc Parse(n int)int{return n}",
		"api/a.go": `package api
 func Parse(data string)(int,error){
  n,err:=convert(data)
  if err!=nil{return 0,err}
  return n,nil
 }
 func convert(s string)(int,error){return 0,nil}
 `,
		"extra/b.go": "package extra\nfunc Valid(x []byte)bool{return true}",
	})
	body := c.Whole.quickStart()
	if strings.Contains(body, "impl") || !strings.Contains(body, "extra.Valid(") || !strings.Contains(body, "api.Parse(") {
		t.Fatal(body)
	}
	chart := c.Whole.entryDiagram()
	for _, s := range []string{"convert(data)", "err != nil", "成立", "不成立", "return 0, err", "return n, nil", "a.go#L2-L6"} {
		if !strings.Contains(chart, s) {
			t.Fatal(s, chart)
		}
	}
}
func TestEntryDiagramRejectsIncompleteControlFlow(t *testing.T) {
	f := flowSource(t, "x.go", `package x
 func Run(xs []int)error{
 if xs==nil{return nil}
 for _,x:=range xs{use(x)}
 return nil
 }`)
	m := unit{Files: []*source{f}}
	if m.entryDiagram() != "" {
		t.Fatal("不能跨过循环伪造直线流程")
	}
}
