package wikiexport

import (
	"fmt"
	"strings"
	"testing"

	"repo-wiki/internal/model"
)

func flowNode(file, name string, line int) model.GraphNode {
	return model.GraphNode{ID: fmt.Sprintf("%s:%s:%d", file, name, line), Path: file, Name: name, StartLine: line}
}

func flowSource(t *testing.T, name, text string) *source {
	t.Helper()
	a := newAudit("fixture")
	f := newFlowFile(a.fs, a.add(name, []byte(text)))
	if f == nil {
		t.Fatal("语法树解析失败")
	}
	return &source{FileEntry: model.FileEntry{Path: name}, flow: f}
}

func TestFlowUsesPhysicalEvidence(t *testing.T) {
	src := flowSource(t, "app/main.go", `package app
func Run(n int) int {
 if n < 0 { return -1 }
//line secret.go:90
 if n > 0 {
  return step(n+1)
 }
 return 0
}
func step(v int) int {
 if v == 0 { return 0 } else {
  return end(v, "sensitive")
 }
}
func end(x int, s string) int { return x }
`)
	start := flowNode(src.Path, "Run", 2)
	step := flowNode(src.Path, "step", 10)
	end := flowNode(src.Path, "end", 15)
	m := unit{Files: []*source{src}, Calls: []call{{step, end, 12}, {start, step, 6}}}
	got := m.flowAnalysis()
	for _, want := range []string{"从 `Run` 到 `end`", "func(n int) int", "n < 0", "return -1", "n > 0", "step(n + 1)", "v == 0", "不成立", "2 个实参表达式", "return x", "**图表来源**", "F0 -->|调用 L6| F1", "F1 -->|调用 L12| F2"} {
		if !strings.Contains(got, want) {
			t.Errorf("缺少 %s\n%s", want, got)
		}
	}
	for _, line := range []int{2, 3, 5, 6, 10, 11, 12, 15} {
		if strings.Count(got, link(src.Path, line)) != 1 {
			t.Errorf("行号 %d 引用有误\n%s", line, got)
		}
	}
	if !validRefs([]byte(got), map[string]int{src.Path: 15}) || strings.Contains(got, "sensitive") || strings.Contains(got, "secret.go") {
		t.Fatal(got)
	}
}

func TestFlowRejectsAmbiguousOrExcludedCalls(t *testing.T) {
	src := flowSource(t, "a.go", `package p
func Run(){
 _ = func() { Do() }
 Do(); Do()
 Do()
}
`)
	start := flowNode(src.Path, "Run", 2)
	test := flowNode("a_test.go", "Do", 1)
	other := &source{FileEntry: model.FileEntry{Path: "other.go"}}
	other.Build.Ignored = true
	end := flowNode(other.Path, "Do", 1)
	m := unit{Files: []*source{src, other}, Calls: []call{{start, test, 5}, {start, end, 5}}}
	for _, calls := range [][]call{m.Calls, {{start, test, 5}}, {{start, end, 5}}, {{start, flowNode("prod.go", "Do", 1), 3}}, {{start, flowNode("prod.go", "Do", 1), 4}}} {
		m.Calls = calls
		if got := m.flowAnalysis(); got != "" {
			t.Fatal(got)
		}
	}
}

func TestFlowPathSelectionAndLimits(t *testing.T) {
	m := unit{ID: "project"}
	for _, dir := range []string{"one", "two"} {
		var prev model.GraphNode
		for i := 0; i < 5; i++ {
			name := fmt.Sprintf("%s/%d/file.js", dir, i)
			m.Files = append(m.Files, &source{FileEntry: model.FileEntry{Path: name}})
			node := flowNode(name, fmt.Sprintf("step%d", i), 1)
			if i > 0 {
				m.Calls = append(m.Calls, call{prev, node, 3})
			}
			prev = node
		}
	}
	m.Calls = append(m.Calls, call{m.Calls[3].To, m.Calls[0].From, 2})
	got := m.flowAnalysis()
	if strings.Count(got, "**图表来源**") != 2 || strings.Count(got, "-->") != 8 || strings.Count(got, "\n") > 45 || got != m.flowAnalysis() {
		t.Fatal(got)
	}
	m.ID = "module"
	if got = m.flowAnalysis(); strings.Count(got, "**图表来源**") != 1 || strings.Count(got, "\n") > 28 || strings.Contains(got, "two/") {
		t.Fatal(got)
	}
}

func TestFlowPicksCrossDirectoryAndChecksOtherCaller(t *testing.T) {
	src := flowSource(t, "api.go", `package api
func Start(n int) int { return local(n) }
func local(n int) int { return finish(n) }
func finish(n int) int { return n }
func Handle(n int) int {
 if n > 1 {
  if n < 4 { return child(n) }
 }
 return 0
}
func child(n int) int { return worker.Do(n) }
func Retry(n int) int { return worker.Do(n) }
`)
	start, local, finish := flowNode(src.Path, "Start", 2), flowNode(src.Path, "local", 3), flowNode(src.Path, "finish", 4)
	handle, child, retry := flowNode(src.Path, "Handle", 5), flowNode(src.Path, "child", 11), flowNode(src.Path, "Retry", 12)
	work := flowNode("worker/do.go", "Do", 3)
	m := unit{Files: []*source{src}, Calls: []call{{start, local, 2}, {local, finish, 3}, {handle, child, 7}, {child, work, 11}, {retry, work, 12}}}
	got := m.flowAnalysis()
	for _, want := range []string{"从 `Handle` 到 `Do`", "n < 4", "变更影响", "`Retry`", link(src.Path, 12), link(work.Path, 3)} {
		if !strings.Contains(got, want) {
			t.Errorf("缺少 %s\n%s", want, got)
		}
	}
	if strings.Contains(got, "local") || strings.Contains(got, "Start") {
		t.Fatal(got)
	}
}
