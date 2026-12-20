package wikiexport

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func TestResumeOnlyValidCompletedDrafts(t *testing.T) {
	c := synthesisCatalog()
	dir := t.TempDir()
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	o := Options{Source: true, Provider: "same", Workers: 1, Author: func(_ context.Context, p Prompt) (string, bool) {
		cancel()
		return report("已完成模块", 1), true
	}}
	partial := manifest{SourceMode: true}
	r := Result{}
	if err := c.authorPages(ctx, dir, manifest{}, &partial, o, &r); !errors.Is(err, context.Canceled) || r.Generated != 1 {
		t.Fatal(err, r)
	}
	if _, err := os.Stat(filepath.Join(dir, inventory)); !os.IsNotExist(err) {
		t.Fatal("取消时覆盖了已发布清单")
	}
	o.Author = func(_ context.Context, p Prompt) (string, bool) {
		if p.Overview {
			return report("项目汇总", 1, 2, 3), true
		}
		return report("新生成模块", 1), true
	}
	resume := func(want int) manifest {
		next := manifest{SourceMode: true}
		var result Result
		if err := c.authorPages(context.Background(), dir, manifest{}, &next, o, &result); err != nil || result.Cached != want || result.Generated+result.Cached != 4 {
			t.Fatal(err, result)
		}
		return next
	}
	resume(1)
	o.Provider = "different"
	resume(0)
	o.Provider = "same"
	c.Units[0].Files[0].Hash = "changed"
	last := resume(0)
	if err := finishProgress(dir, last.progress); err != nil {
		t.Fatal(err)
	}
	if b, err := read(dir, interrupted); err != nil || b != nil {
		t.Fatal("未清理临时进度")
	}
}

func TestWorkerTakesNextWithoutWaitingForBatch(t *testing.T) {
	c := synthesisCatalog()
	ctx, cancel := context.WithTimeout(context.Background(), 3*time.Second)
	defer cancel()
	third := make(chan struct{})
	o := Options{Workers: 2, Author: func(ctx context.Context, p Prompt) (string, bool) {
		if p.Overview {
			return report("整库概述", 1, 2, 3), true
		}
		switch p.Excerpts[0].Package {
		case "left":
			select {
			case <-third:
			case <-ctx.Done():
				return "", false
			}
		case "other":
			close(third)
		}
		return report("并行分析模块", 1), true
	}}
	r := Result{}
	if err := c.drafts(ctx, manifest{}, &manifest{SourceMode: true}, o, &r); err != nil || r.Generated != 4 {
		t.Fatal(err, r)
	}
}

func TestExcerptTailAndCompact(t *testing.T) {
	a := newAudit("demo")
	f := a.add("file.go", []byte("package demo\nfunc Start(){\n"+strings.Repeat("work()\n", 400)+"fallback(\"secret\")\n}"))
	ex := extractSnippet(a.fs, candidates(f)[0].fn, false)
	input := Prompt{Excerpts: []snippet{ex}}
	short := input.Compact().Excerpts[0]
	if !ex.Partial || !strings.Contains(ex.Tail, "fallback") || strings.Contains(ex.Tail, "secret") || len(short.Code)+len(short.Tail) > 640 || short.Tail != ex.Tail {
		t.Fatal("缺少末尾分支或字符串未过滤")
	}
}

func TestOverviewEntryPackage(t *testing.T) {
	c := synthesisCatalog()
	for _, m := range c.Units {
		m.excerpts = m.samples()
	}
	p := c.summarize(nil).prompt()
	text := report("整库概述", 1, 2)
	if p.Valid(strings.ReplaceAll(text, "Run", "other.Run")) || !p.Valid(strings.ReplaceAll(text, "Run", "left.Run")) {
		t.Fatal("上手入口没有匹配所引分组")
	}
}

func TestResumeProtectsUnmanagedFile(t *testing.T) {
	dir := t.TempDir()
	file := filepath.Join(dir, interrupted)
	if err := os.WriteFile(file, []byte("user"), 0600); err != nil {
		t.Fatal(err)
	}
	o := Options{Author: func(context.Context, Prompt) (string, bool) { t.Fatal("未知进度仍发请求"); return "", false }}
	if err := synthesisCatalog().authorPages(context.Background(), dir, manifest{}, &manifest{}, o, &Result{}); err == nil {
		t.Fatal("忽略原文件")
	}
	if b, _ := os.ReadFile(file); string(b) != "user" {
		t.Fatal("覆盖原文件")
	}
}

func TestCompactOverviewKeepsEvidence(t *testing.T) {
	full := strings.Repeat("架构", 120)
	original := Prompt{Overview: true, Excerpts: []snippet{
		{ID: 1, Entry: "a.Run", Summary: full},
		{ID: 2, Test: true, Entry: "b.TestRun", Summary: "测试"},
	}, Links: []bridge{{}}}
	small := original.Compact()
	if len(small.Excerpts) != 2 || len(small.Links) != 1 || small.Excerpts[1] != original.Excerpts[1] {
		t.Fatal("丢失模块或关系")
	}
	entry := small.Excerpts[0]
	if entry.ID != 1 || entry.Entry != "a.Run" || entry.Summary != shorten(full, 84) || original.Excerpts[0].Summary != full {
		t.Fatal("摘要未收缩或原始证据被修改")
	}
}

func TestArticleByteLimitKeepsSectionLimits(t *testing.T) {
	p := Prompt{Excerpts: []snippet{{ID: 1}}}
	text := strings.ReplaceAll(report("示例", 1), "调用 Run 读取输入并检查返回错误。", strings.Repeat("中", 450))
	if len(text) <= 8192 || !p.Valid(text) || p.Valid(strings.ReplaceAll(text, strings.Repeat("中", 450), strings.Repeat("中", 501))) || p.Valid(text+strings.Repeat(" ", MaxArticleBytes)) {
		t.Fatal("正文总字节数与分段上限没有分别生效")
	}
}
