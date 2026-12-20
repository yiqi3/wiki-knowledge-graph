package wikiexport

import (
	"bytes"
	"context"
	"fmt"

	"go.yaml.in/yaml/v3"
	"os"
	"path/filepath"
	"sync/atomic"
	"testing"

	"repo-wiki/internal/model"
)

func TestDraftCacheIsolationAndReferences(t *testing.T) {
	a := &source{FileEntry: model.FileEntry{Path: "a.go", Hash: "aaaa"}, Symbols: []model.GraphNode{{Name: "Alpha"}}}
	b := &source{FileEntry: model.FileEntry{Path: "b.go", Hash: "bbbb"}, Symbols: []model.GraphNode{{Name: "Beta"}}}
	c := catalog{Units: []*unit{{ID: "a", Files: []*source{a}}, {ID: "b", Files: []*source{b}}}}
	var calls atomic.Int32
	o := Options{Provider: "first", Workers: 2, Author: func(ctx context.Context, p Prompt) (string, bool) {
		calls.Add(1)
		if len(p.Symbols) != 1 || len(p.Calls) != 0 {
			t.Error("发送了额外信息")
		}
		return "S1 待核实", true
	}}
	var m manifest
	run := func() Result {
		var r Result
		next := manifest{}
		if err := c.drafts(context.Background(), m, &next, o, &r); err != nil {
			t.Fatal(err)
		}
		m = next
		return r
	}
	if r := run(); r.Generated != 2 {
		t.Fatal(r)
	}
	if r := run(); r.Cached != 2 || calls.Load() != 2 {
		t.Fatal(r)
	}
	a.Hash = "changed"
	if r := run(); r.Generated != 1 || r.Cached != 1 {
		t.Fatal(r)
	}
	o.Provider = "new"
	o.Author = func(context.Context, Prompt) (string, bool) { return "E99 无依据", true }
	if r := run(); r.Failed != 2 || len(m.Drafts) != 0 {
		t.Fatal(r)
	}
}

func TestRefsAndUnsafeOutput(t *testing.T) {
	lines := map[string]int{"a (b).go": 3}
	if !validRefs([]byte(link("a (b).go", 3)), lines) {
		t.Fatal("合法引用未通过")
	}
	for _, s := range []string{"../outside", "a%20%28b%29.go#L0", "a%20%28b%29.go#L4", "a%20%28b%29.go#L3-L1"} {
		if validRefs([]byte("[x](file://"+s+")"), lines) {
			t.Fatal(s)
		}
	}
	root := t.TempDir()
	if err := os.WriteFile(filepath.Join(root, inventory), []byte(`{"version":1,"outputs":{"../escape":"x"}}`), 0600); err != nil {
		t.Fatal(err)
	}
	if _, err := previous(root); err == nil {
		t.Fatal("清单越界")
	}
	if os.Symlink(t.TempDir(), filepath.Join(root, "wiki")) == nil {
		if _, _, err := acquire(root, false); err == nil {
			t.Fatal("允许输出目录链接逃逸")
		}
	}
}

func TestCompactIndexAndSectionSources(t *testing.T) {
	for _, n := range []int{64, 420} {
		index := moduleIndex{}
		for i := 0; i < n; i++ {
			id := fmt.Sprint(i)
			index[id] = Module{ID: id, Title: "引号, [符号]", Sources: []string{"x (a).go"}}
		}
		b, err := yaml.Marshal(map[string]any{"modules": index})
		var parsed struct{ Modules map[string]Module }
		if err != nil || bytes.Count(b, []byte("\n")) > 400 || yaml.Unmarshal(b, &parsed) != nil || len(parsed.Modules) != n || parsed.Modules["1"].Title != index["1"].Title {
			t.Fatal(n, err)
		}
	}
	m := unit{}
	evidence := link("x (a).go", 42)
	if m.sectionRefs(evidence+evidence) != evidence {
		t.Fatal("章节未按实际调用行引用")
	}
}
