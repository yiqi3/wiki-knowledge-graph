package wikiexport

import (
	"go/build"
	"testing"

	"repo-wiki/internal/graph"
	"repo-wiki/internal/model"
)

func TestDefaultBuildAuditAndSamples(t *testing.T) {
	a := newAudit("p")
	c := &catalog{}
	add := func(name, src string) *source {
		data := []byte(src)
		s := &source{FileEntry: model.FileEntry{Path: name}, Build: graph.GoScope(name, data)}
		s.Test = s.Build.Test
		s.prepareSource(a, data)
		c.Whole.Files = append(c.Whole.Files, s)
		return s
	}
	base := "package p\nfunc Work() int { return 1 }\n"
	ignored := add("ignored.go", "//go:build ignore\n\n"+base)
	future := add("future.go", "//go:build go1.999\n\n"+base)
	inactive := add("inactive.go", "//go:build !"+build.Default.GOOS+"\n\n"+base)
	add("use.go", "package p\nfunc Use()int{return Work()}\n")
	current := add("work_"+build.Default.GOOS+".go", base)
	add("work_test.go", "package p\nfunc TestWork(){Work()}\n")
	a.prepare(c)
	a.check()
	if len(a.calls) != 2 || !a.calls[goSite{"use.go", 2, current.Path, 2, "Work"}] {
		t.Fatal(a.calls)
	}
	if got := c.Whole.samples(); len(got) != 2 || got[0].Test || got[1].Test || got[1].Condition != build.Default.GOOS {
		t.Fatal(got)
	}
	for _, s := range []*source{ignored, future, inactive} {
		if s.production() || len(s.samples) != 1 || !s.samples[0].Test || s.samples[0].Condition == "" || s.flow != nil {
			t.Fatal(s)
		}
	}
}

func TestProductionAuditIsolatedFromPackageTests(t *testing.T) {
	a := newAudit("p")
	a.add("a_test.go", []byte("package p\nfunc Work() {}\nfunc TestWork() { Use() }"))
	a.add("lib.go", []byte("package p\nfunc Work() {}\nfunc Use() { Work() }"))
	a.check()
	if !a.calls[goSite{"lib.go", 3, "lib.go", 2, "Work"}] || !a.calls[goSite{"a_test.go", 3, "lib.go", 3, "Use"}] {
		t.Fatal(a.calls)
	}
}
