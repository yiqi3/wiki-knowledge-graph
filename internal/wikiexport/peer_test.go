package wikiexport

import (
	"context"
	"fmt"
	"strings"
	"sync/atomic"
	"testing"
	"time"
)

const allChecked = `{"checked":[1,2,3,4,5,6,7],"changes":[]}`

func TestPeerDisambiguatesCosts(t *testing.T) {
	p := Prompt{Overview: true, Excerpts: []snippet{{ID: 1, Package: "a", Summary: "前半…"}, {ID: 2, Package: "a", Summary: "另一半…"}, {ID: 3, Package: "b", Summary: "第三组…"}}}
	if !p.mixedCosts(articleSection{Refs: []int{1, 2}}) || p.mixedCosts(articleSection{Refs: []int{1, 3}}) {
		t.Fatal("同名包的截断片段应分开")
	}
}

func TestGuidedStartAndNilEvidence(t *testing.T) {
	p := Prompt{Excerpts: []snippet{{ID: 1, Test: true, Package: "sample", Entry: "func Test()"}, {ID: 2, Package: "reader", Entry: "func Load[T any]() T", Code: "func Load(){return nil, err}"}}}
	if got := p.guidedStart().Format; !strings.Contains(got, "reader.Load") || !strings.Contains(got, "[2]") || strings.Contains(got, "sample") || p.Format != "" {
		t.Fatal(got)
	}
	if !p.ambiguousMethod(articleSection{Text: "失败时返回空切片", Refs: []int{2}}) {
		t.Fatal("应区分 nil 与空切片")
	}
}

func TestPeerGoUnitsAndMethod(t *testing.T) {
	p := Prompt{Excerpts: []snippet{{ID: 1, Code: "func (s *Stream) Read() int {"}}}
	d := &article{Sections: []articleSection{
		{Text: "Reader 先检查指针。", Refs: []int{1}},
		{Text: "Reader 的具体实现 Stream.Read 先检查指针。", Refs: []int{1}},
		{Text: "按字符长度处理。"},
		{Text: "每次调用做一次内存分配。"},
		{Text: "按字节长度检查。"},
	}}
	if got := p.flagged(d); got != "1,3,4" {
		t.Fatal(got)
	}
}

func TestBuildNotesCountsAllActiveFiles(t *testing.T) {
	m := unit{Files: []*source{{}, {}, {Test: true}, {}, {}}}
	m.Files[3].Build.Condition = "go1.20"
	m.Files[3].Build.Active = true
	m.Files[4].Build.Ignored = true
	if !strings.Contains(m.buildNotes(), "生产文件 3 个，其中 1 个带生效的构建条件。测试文件 1 个，另排除 1 个文件") {
		t.Fatal(m.buildNotes())
	}
}

func TestPeerRejectsBrokenPatches(t *testing.T) {
	p := Prompt{Excerpts: []snippet{{ID: 1}}, Candidate: []byte(report("演示模块", 1))}
	for _, v := range []string{
		strings.Replace(allChecked, "6,7", "7,7", 1),
		strings.Replace(allChecked, "[]", "null", 1),
		strings.Replace(allChecked, "[]", `[{"section":6,"text":"越界证据","refs":[2]}]`, 1),
		strings.Replace(allChecked, "[]", `[{"section":2,"text":"外部链接https://x","refs":[1]}]`, 1),
		allChecked + "{}",
	} {
		if _, ok := p.Revise(v); ok {
			t.Fatal("误收无效审校")
		}
	}
}

func TestParallelAuditBeforeSummary(t *testing.T) {
	ctx, cancel := context.WithTimeout(t.Context(), 3*time.Second)
	defer cancel()
	c := synthesisCatalog()
	var checks, writes atomic.Int32
	ready := make(chan struct{})
	o := Options{Workers: 3, PeerID: "peer", Provider: "author"}
	o.Author = func(_ context.Context, p Prompt) (string, bool) {
		writes.Add(1)
		if p.Overview {
			if checks.Load() != 3 || len(p.Links) == 0 || !strings.Contains(p.Excerpts[0].Summary, "已修订") {
				t.Error("汇总未使用复核后的完整证据")
			}
			return report("架构说明", 1, 2, 3), true
		}
		return report("模块说明", 1), true
	}
	o.Peer = func(ctx context.Context, p Prompt) (string, bool) {
		if p.Overview {
			if len(p.Links) == 0 {
				t.Error("总览复核丢失调用依据")
			}
			return allChecked, true
		}
		if checks.Add(1) == 3 {
			close(ready)
		}
		select {
		case <-ready:
		case <-ctx.Done():
			return "", false
		}
		return strings.Replace(allChecked, "[]", `[{"section":1,"text":"已修订的模块说明","refs":[1]}]`, 1), true
	}
	var old manifest
	for i := 0; i < 2; i++ {
		next := manifest{SourceMode: true}
		r := outline(c.Units)
		if err := c.drafts(ctx, old, &next, o, &r); err != nil {
			t.Fatal(err)
		}
		if i == 0 && (r.Checked != 4 || r.Revised != 3) || i == 1 && r.ReusedChecks != 4 || writes.Load() != 4 || checks.Load() != 3 {
			t.Fatal(r)
		}
		old = next
	}
}

func TestPeerResumeSkipsAccepted(t *testing.T) {
	c := synthesisCatalog()
	dir := t.TempDir()
	ctx := t.Context()
	o := Options{Workers: 2, PeerID: "review", Provider: "service"}
	var written, reviewed atomic.Int32
	o.Author = func(_ context.Context, p Prompt) (string, bool) {
		written.Add(1)
		if p.Overview {
			return report("总览", 1, 2), true
		}
		return report("模块", 1), true
	}
	o.Peer = func(_ context.Context, p Prompt) (string, bool) {
		return allChecked, reviewed.Add(1) != 1
	}
	first := manifest{SourceMode: true}
	if err := c.authorPages(ctx, dir, manifest{}, &first, o, &Result{}); err == nil || written.Load() != 3 || reviewed.Load() != 3 {
		t.Fatal("缺复核却继续汇总")
	}
	next := manifest{SourceMode: true}
	result := Result{}
	if err := c.authorPages(ctx, dir, manifest{}, &next, o, &result); err != nil || written.Load() != 4 || reviewed.Load() != 5 || result.ReusedChecks != 2 {
		t.Fatal(err, result)
	}
}

func TestSectionReferencesPreferNamedFunctions(t *testing.T) {
	m := unit{article: &article{Sections: []articleSection{{Text: "需要核对 Load", Refs: []int{1, 2, 3, 4, 4}}}}}
	for i, f := range []string{"a", "b", "c", "Load"} {
		m.excerpts = append(m.excerpts, snippet{ID: i + 1, file: f + ".go", line: 1, Code: "func " + f + "() {}"})
	}
	if got := m.references(0); strings.Count(got, "file://") != 3 || !strings.HasPrefix(got, "[Load.go") {
		t.Fatal(got)
	}
}

func TestResumeReviewPreservesIdentifiers(t *testing.T) {
	c := synthesisCatalog()
	m := c.Units[0]
	m.Files[0].samples[0].Code = "func Run(){\n" + strings.Repeat("work()\n", 180) + "}"
	m.excerpts = m.samples()
	first := Draft{Article: true, Text: report("原稿", 1), Provider: "service", Source: "src"}
	next := manifest{SourceMode: true, Drafts: map[string]Draft{m.ID: first}}
	o := Options{Provider: "service", pending: map[string]Draft{m.ID: first}, Peer: func(_ context.Context, p Prompt) (string, bool) {
		if !p.Excerpts[0].Partial || p.Excerpts[0].ID != 1 || len(p.Candidate) == 0 {
			t.Error("待审稿或证据编号丢失")
		}
		return allChecked, true
	}}
	if err := reviewStage(t.Context(), []*unit{m}, &next, o, &Result{}); err != nil || next.Drafts[m.ID].Audit == "" || m.excerpts[0].Partial {
		t.Fatal(err)
	}
}

func TestAuditDetectsUnsupportedAllocation(t *testing.T) {
	p := Prompt{Excerpts: []snippet{{ID: 1}}}
	p.Candidate = []byte(strings.Replace(report("验证模块", 1), "调用 Run 读取输入并检查返回错误。", "局部数组在栈上分配。", 1))
	if _, ok := p.Revise(allChecked); ok {
		t.Fatal("无逃逸证据却接受栈分配断言")
	}
	fixed := strings.Replace(allChecked, "[]", `[{"section":1,"text":"声明局部数组，无法确定是否在栈上分配。","refs":[1]}]`, 1)
	if _, ok := p.Revise(fixed); !ok {
		t.Fatal("误拒有限定的修订")
	}
}

func TestPeerFocusLocksOtherSections(t *testing.T) {
	p := Prompt{Focus: 1, Excerpts: []snippet{{ID: 1}, {ID: 2}, {ID: 3}}}
	p.Candidate = []byte(strings.Replace(report("模块", 1, 2), "调用 Run 读取输入并检查返回错误。", "局部数组在栈上分配。", 1))
	in := p.ReviewInput()
	if in.Focus != 1 || len(in.Excerpts) == 0 || len(in.Excerpts) > 2 || strings.Contains(string(in.Candidate), "sections") {
		t.Fatal(in)
	}
	for _, bad := range []string{allChecked, `{"section":2,"text":"改变其他段","refs":[1]}`, `{"section":1,"text":"改变引用","refs":[3]}`} {
		if _, ok := p.Revise(bad); ok {
			t.Fatal(bad)
		}
	}
	if _, ok := p.Revise(`{"section":1,"text":"声明局部数组。","refs":[1]}`); !ok {
		t.Fatal("正确的局部修正被拒绝")
	}
}

func TestPeerMultipleCorrections(t *testing.T) {
	p := Prompt{Excerpts: []snippet{{ID: 1}}, Candidate: []byte(strings.Replace(report("模块", 1), "调用 Run 读取输入并检查返回错误。", "在栈上分配。", 2))}
	calls := 0
	peer := func(_ context.Context, input Prompt) (string, bool) {
		calls++
		return fmt.Sprintf(`{"section":%d,"text":"声明局部变量。","refs":[1]}`, input.Focus), true
	}
	got, ok := p.repairAudited(t.Context(), peer)
	if !ok || calls != 2 || strings.Count(got, "声明局部变量。") != 2 {
		t.Fatal(ok, calls)
	}
}
