package wikiexport

import (
	"strings"
	"testing"
)

func TestSliceNotesRequireBuiltinAndReset(t *testing.T) {
	a := newAudit("sample")
	a.add("file.go", []byte(`package sample
func Real(dst,src []byte)[]byte{return append(dst[:0],src...)}
func Grow(dst,src []byte)[]byte{return append(dst,src...)}
func Shadow(dst,src []byte, append func([]byte,...byte)[]byte)[]byte{return append(dst[:0],src...)}
`))
	a.check()
	lines := a.appendSites["file.go"]
	if len(lines) != 1 || lines[0] != 2 {
		t.Fatal(lines)
	}
	f := &source{resets: lines}
	f.Path = "file.go"
	m := unit{Files: []*source{f}}
	if !strings.Contains(m.costEvidence(), "file.go#L2") {
		t.Fatal("复用说明缺少证据")
	}
	f.Test = true
	if strings.Contains(m.costEvidence(), "file.go#L2") {
		t.Fatal("测试分支进入生产性能说明")
	}
}

func TestOverviewCoverageTracksOmittedGroups(t *testing.T) {
	c := synthesisCatalog()
	for _, m := range c.Units {
		m.excerpts = m.samples()
	}
	c.overview = c.summarize(nil)
	c.Whole.article = c.overview.prompt().parseArticle(report("项目概述", 1, 2))
	got := c.navigation()
	if !strings.Contains(got, "正文引用 2 个") || strings.Count(got, "正文未引") != 1 || !strings.Contains(got, "other.Run") {
		t.Fatal(got)
	}
}
