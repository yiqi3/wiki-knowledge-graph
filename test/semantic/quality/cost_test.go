package quality

import (
	"strings"
	"testing"
)

func TestMemoryAndPerformanceRules(t *testing.T) {
	alloc := Evidence{ID: 1, File: "bytes/build.go", Line: 3, Code: "func Build(n int) []byte {\n return make([]byte, 0, n)\n}", Package: "bytes",
		Effect: "Build → make（切片容量表达式非常量）", Summary: "Benchmark 实测分配次数 0。"}
	if got, reasons := Verify(Case{ID: "zero-alloc", Category: "内存分配", Claim: "实测显示 Build 为零分配。", Section: 7, Evidence: []Evidence{alloc}}); got != Unsupported {
		t.Fatalf("有 make 分配却接受零分配: %s %v", got, reasons)
	}
	if got, _ := Verify(Case{ID: "stack", Category: "内存分配", Claim: "Build 在栈上分配切片。", Section: 7, Evidence: []Evidence{alloc}}); got != Supported {
		t.Fatalf("有实测摘要时不应误拒: %s", got)
	}
	if got, _ := Verify(Case{ID: "stack-no-measure", Category: "内存分配", Claim: "Build 在栈上分配切片。", Section: 7, Evidence: []Evidence{{ID: 1, File: "bytes/build.go", Code: "func Build(n int) []byte { return make([]byte, 0, n) }", Package: "bytes"}}}); got != Unsupported {
		t.Fatalf("无逃逸数据却接受栈上断言: %s", got)
	}
	if got, _ := Verify(Case{ID: "guarded", Category: "内存分配", Claim: "容量足够时复用底层数组。", Section: 7, Evidence: []Evidence{alloc}}); got != Supported {
		t.Fatalf("带限定的复用被误拒: %s", got)
	}

	plain := Evidence{ID: 1, File: "math/add.go", Line: 3, Code: "func Add(a int, b int) int {\n return a + b\n}", Package: "math", Summary: "仅静态证据，未作测量。"}
	for _, claim := range []string{"Add 是高性能实现。", "Add 的耗时低于其他实现。", "Add 必然比其它实现更快。"} {
		if got, _ := Verify(Case{ID: "perf", Category: "性能断言", Claim: claim, Section: 7, Evidence: []Evidence{plain}}); got != Unsupported {
			t.Fatalf("%s 应因无测量被拒绝: %s", claim, got)
		}
	}
	if got, _ := Verify(Case{ID: "perf-limited", Category: "性能断言", Claim: "未做测量，无法判断 Add 的性能。", Section: 7, Evidence: []Evidence{plain}}); got != Supported {
		t.Fatalf("限定声明被误拒: %s", got)
	}
	measured := plain
	measured.Summary = "基准实测：Add 平均耗时 12 微秒。"
	if got, reasons := Verify(Case{ID: "measured", Category: "性能断言", Claim: "基准实测显示 Add 平均耗时约 12 微秒。", Section: 7, Evidence: []Evidence{measured}}); got != Supported {
		t.Fatalf("实测声明被误拒: %s %v", got, reasons)
	}
	if got, _ := Verify(Case{ID: "fake-measure", Category: "性能断言", Claim: "基准实测显示 Add 平均耗时约 5 微秒。", Section: 7, Evidence: []Evidence{plain, measured}}); got != Supported {
		t.Fatalf("多证据实测声明不应被拒: %s", got)
	}
}

func TestEvidenceViewCollectsNamesAndSymbols(t *testing.T) {
	e := newEvidence(Case{Evidence: []Evidence{
		{ID: 1, File: "internal/impl/ops.go", Package: "impl", Code: "func (r *Reader) Load(raw []byte) ([]byte, error) {\n return raw, nil\n}"},
	}})
	if !e.words["Load"] || !e.words["Reader"] || !e.packages["impl"] || !e.names["Load"] {
		t.Fatalf("标识符收集异常: %+v", e.words)
	}
	if !e.hasAny("Load") || e.hasAny("missing") {
		t.Fatal("证据匹配异常")
	}
}

func TestClauseSplitting(t *testing.T) {
	parts := clauses("先校验，再返回；错误。")
	if len(parts) != 3 || strings.TrimSpace(parts[0]) != "先校验" || strings.TrimSpace(parts[1]) != "再返回" {
		t.Fatalf("分句异常: %q", parts)
	}
	if got := clauses(""); len(got) != 0 {
		t.Fatalf("空文本应返回空分句: %q", got)
	}
}
