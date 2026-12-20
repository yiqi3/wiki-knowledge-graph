package wikiexport

import (
	"context"
	"encoding/json"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"repo-wiki/internal/model"
)

func report(name string, refs ...int) string {
	doc := article{Title: name}
	for range 7 {
		doc.Sections = append(doc.Sections, articleSection{"调用 Run 读取输入并检查返回错误。", refs})
	}
	b, _ := json.Marshal(doc)
	return string(b)
}

func synthesisCatalog() *catalog {
	c := &catalog{Whole: unit{ID: "project", Title: "项目概述"}}
	for _, name := range []string{"left", "right", "other"} {
		file := name + "/private.go"
		f := &source{FileEntry: model.FileEntry{Path: file, Hash: name}, samples: []snippet{{Package: name, ID: 1, Code: "func Run() { work() }", file: file, line: 4}}}
		c.Whole.Files = append(c.Whole.Files, f)
		c.Units = append(c.Units, &unit{ID: name, Files: []*source{f}})
	}
	c.Whole.Calls = []call{{From: model.GraphNode{Path: "left/private.go", Name: "Run"}, To: model.GraphNode{Path: "right/private.go", Name: "Load", StartLine: 4}, Line: 5}}
	return c
}

func TestModuleBarrierAndOverviewCache(t *testing.T) {
	c := synthesisCatalog()
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	var started, finished atomic.Int32
	ready := make(chan struct{})
	o := Options{Workers: 3, Provider: "example", Author: func(ctx context.Context, p Prompt) (string, bool) {
		if !p.Overview {
			if started.Add(1) == 3 {
				close(ready)
			}
			select {
			case <-ready:
			case <-ctx.Done():
				return "", false
			}
			finished.Add(1)
			return report("模块"+p.Excerpts[0].Package, 1), true
		}
		b, _ := json.Marshal(p)
		if finished.Load() < 3 || strings.Contains(string(b), "private.go") || strings.Contains(string(b), "work()") ||
			len(p.Excerpts) != 3 || !strings.Contains(p.Excerpts[1].Summary, "模块right") || len(p.Links) != 1 || p.Links[0].From != 1 || p.Links[0].To != 2 {
			t.Error("总览必须在所有模块完成后按证据顺序组装")
		}
		return report("整库概述", 1, 2, 3), true
	}}
	var old manifest
	run := func() Result {
		next := manifest{SourceMode: true}
		r := outline(c.Units)
		if err := c.drafts(ctx, old, &next, o, &r); err != nil {
			t.Fatal(err)
		}
		c.attach(&r, next.Drafts)
		old = next
		return r
	}
	if r := run(); r.Generated != 4 || r.Summarized != 3 || r.Articles != 4 {
		t.Fatal(r)
	}
	if r := run(); r.Cached != 4 || r.Generated != 0 {
		t.Fatal(r)
	}
	c.Units[0].Files[0].Hash = "update"
	if r := run(); r.Cached != 2 || r.Generated != 2 {
		t.Fatal(r)
	}
}

func TestOverviewReferencesAndEntry(t *testing.T) {
	c := synthesisCatalog()
	ds := map[string]Draft{}
	for _, m := range c.Units {
		m.excerpts = m.samples()
		ds[m.ID] = Draft{Article: true, Text: report("代码模块", 1)}
	}
	p := c.summarize(ds).prompt()
	if p.Valid(report("错误编号", 1, 4)) || p.Valid(strings.ReplaceAll(report("错误入口", 1, 2), "Run", "RunFake")) {
		t.Fatal("接受了未知入口或不存在的模块")
	}
	c.Whole.excerpts = p.Excerpts
	c.Whole.article = p.parseArticle(report("项目概述", 2, 3))
	if c.Whole.article == nil {
		t.Fatal("合法汇总被拒绝")
	}
	refs := c.Whole.references(3)
	if !strings.Contains(refs, "right/private.go#L4") || strings.Contains(refs, "left/private.go") {
		t.Fatal(refs)
	}
	graph := c.architecture()
	if !strings.Contains(graph, "graph TB") || !strings.Contains(graph, "P1 -->|调用 Load| P2") || strings.Contains(graph, "P2 -->") || !strings.Contains(graph, "left/private.go#L5") {
		t.Fatal(graph)
	}
}

func TestPartialOverviewPreservesStaticEdges(t *testing.T) {
	c := synthesisCatalog()
	for _, m := range c.Units {
		m.excerpts = m.samples()
	}
	ds := map[string]Draft{"left": {Article: true, Text: report("左侧模块", 1)}}
	p := c.summarize(ds).prompt()
	if len(p.Links) != 1 || len(p.Excerpts) != 3 || !strings.Contains(p.Excerpts[1].Summary, "仅静态证据") {
		t.Fatal("降级导致跨包调用丢失")
	}
	c.Whole.article = p.parseArticle(report("整体分析", 1, 2, 3))
	c.Whole.excerpts = p.Excerpts
	if !strings.Contains(c.Whole.references(2), "right/private.go") {
		t.Fatal("缺少降级模块证据")
	}
	m := c.Units[0]
	m.Calls = c.Whole.Calls
	m.Calls[0].From.ID = "caller"
	m.Calls[0].From.StartLine = 4
	m.Calls[0].To.ID = "callee"
	if diagram := m.diagram(); !strings.Contains(diagram, "sequenceDiagram") || !strings.Contains(diagram, "left/private.go#L5") {
		t.Fatal(diagram)
	}
}

func TestCompactPreservesEvidenceAndCacheInput(t *testing.T) {
	code := "func Read(){" + strings.Repeat("变量", 300) + "}"
	original := Prompt{Excerpts: []snippet{{ID: 1, Code: code, file: "data.go", line: 8}}, Calls: [][2]string{{"Read", "Decode"}}}
	p := original.Compact()
	s := p.Excerpts[0]
	if !s.Partial || len(s.Code) > 640 || strings.ContainsRune(s.Code, '�') || s.ID != 1 || s.line != 8 || s.file != "data.go" || len(p.Calls) != 0 {
		t.Fatal("截断后证据不一致")
	}
	if original.Excerpts[0].Code != code || original.Excerpts[0].Partial || len(original.Calls) != 1 {
		t.Fatal("改写了原请求")
	}
}

func TestUnavailableSummaryPreservesModuleProse(t *testing.T) {
	c := synthesisCatalog()
	for _, m := range c.Units {
		m.excerpts = m.samples()
	}
	ds := map[string]Draft{"left": {Article: true, Text: report("左侧模块", 1)}}
	c.overview = c.summarize(ds)
	r := outline(c.Units)
	r.Summarized = 1
	c.attach(&r, ds)
	page := c.Whole.page("")
	if r.Articles != 1 || !strings.Contains(page, "独立汇总稿不可用") || !strings.Contains(page, "func Run()") || !strings.Contains(page, "left/private.go#L4") {
		t.Fatal("未按降级模式汇集模块证据")
	}
}

func TestOverviewSeparatesExternalImports(t *testing.T) {
	c := synthesisCatalog()
	c.Whole.modulePath = "example.org/app"
	c.Whole.Files[0].Imports = []string{"io", "example.org/app/core", "example.org/app2/lib", "example.org/app2/lib"}
	c.Whole.Files[1].Test = true
	c.Whole.Files[1].Imports = []string{"tests.example.org/lib"}
	s := c.Whole.importEvidence()
	if strings.Count(s, "example.org/app2/lib") != 1 || strings.Contains(s, "app/core") || strings.Contains(s, "tests.example") || !strings.Contains(s, "left/private.go") {
		t.Fatal(s)
	}
}
