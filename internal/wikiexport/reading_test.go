package wikiexport

import (
	"context"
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

func TestCostTracksReceiverAndWitness(t *testing.T) {
	sub := &unit{article: &article{Sections: make([]articleSection, 7)}, excerpts: []snippet{
		{ID: 1, file: "a.go", line: 4, Code: "func (r *Writer) Load(){}"},
		{ID: 2, file: "b.go", line: 8, Code: "func (r Reader[T]) Load(){}", Effect: "Load → Copy → make", trace: &allocationFact{[]string{"Load", "Copy"}, []string{link("b.go", 9), link("pool.go", 20)}}},
	}}
	sub.article.Sections[5] = articleSection{Text: "Reader.Load 调用 Copy。", Refs: []int{2}}
	if got := sub.costScope(); got != "Reader.Load → Copy → make" {
		t.Fatal(got)
	}
	m := &unit{ID: "project", article: &article{Sections: make([]articleSection, 7)}, excerpts: []snippet{{ID: 1, Package: "cache", module: sub}}}
	m.article.Sections[5] = articleSection{Text: "cache 的 Reader.Load 调用 Copy。", Refs: []int{1}}
	out := m.references(5)
	if !strings.Contains(out, "b.go#L8") || !strings.Contains(out, "pool.go#L20") || strings.Contains(out, "a.go") {
		t.Fatal(out)
	}
}

func TestNoInternalRecommendation(t *testing.T) {
	p := Prompt{Overview: true, Excerpts: []snippet{{ID: 1, Package: "runtimeops", file: "internal/runtimeops/ops.go"}}}
	doc := &article{Sections: make([]articleSection, 7)}
	doc.Sections[6] = articleSection{Text: "请通过 runtimeops 完成内存写入。", Refs: []int{1}}
	if p.flagged(doc) != "7" || p.recommendsInternal("runtimeops 仅供内部使用。") {
		t.Fatal("未区分公开用法与内部说明")
	}
}
func TestResumeChecksWholeDraftAfterRepair(t *testing.T) {
	m := synthesisCatalog().Units[0]
	m.excerpts = m.samples()
	d := Draft{Article: true, Text: strings.Replace(report("模块", 1), "调用 Run 读取输入并检查返回错误。", "非空切片必然复用底层数组。", 1), Source: "abc", Provider: "key"}
	next := manifest{SourceMode: true, Drafts: map[string]Draft{m.ID: d}}
	calls := 0
	o := Options{Provider: "key", pending: map[string]Draft{m.ID: d}, Peer: func(_ context.Context, p Prompt) (string, bool) {
		calls++
		if p.Focus == 1 {
			return `{"section":1,"text":"容量足够时切片才可复用。","refs":[1]}`, true
		}
		return allChecked, p.Focus == 0 && strings.Contains(string(p.Candidate), "容量足够")
	}}
	if err := reviewStage(t.Context(), []*unit{m}, &next, o, &Result{}); err != nil || calls != 2 || next.Drafts[m.ID].Audit == "" {
		t.Fatal(err, calls)
	}
}
func TestOverviewComparisonMeaning(t *testing.T) {
	p := Prompt{Overview: true}
	doc := &article{Sections: make([]articleSection, 7)}
	doc.Sections[3].Text = "用 records.Match 比较两份记录是否相等。"
	doc.Sections[6].Text = "检查记录有效性可调用 records.Match。"
	if p.flagged(doc) != "7" {
		t.Fatal("结论将比较改成了有效性检查")
	}
	for _, text := range []string{"调用 records.Match 判断两份记录是否相等。", "使用 other.Match 验证一份记录。", "检查记录有效性用 records.Matches。"} {
		doc.Sections[6].Text = text
		if p.flagged(doc) != "" {
			t.Fatal(text)
		}
	}
}
