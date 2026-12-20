package wikiexport

import "testing"

func TestFactFactsIgnoreUnparseableSnippets(t *testing.T) {
	if snippetFact("func Broken( {") != nil || snippetFact("") != nil {
		t.Fatal("无法解析的片段不应产生事实")
	}
	if f := snippetFact("func Load() []byte { return nil }"); f == nil || !f.sliceResult || f.nonNilSlice || !f.cleanReturns {
		t.Fatal(f)
	}
	if f := snippetFact("func (s *Stream) Read() ([]byte, error) { return data, err }"); f == nil || f.receiver != "Stream" || !f.nonNilSlice || !f.nonNilError {
		t.Fatal(f)
	}
	if facts := snippetFacts([]snippet{{Code: "func Load() []byte { return nil }", Partial: true}}); facts[0] != nil {
		t.Fatal("截断片段不应产生返回事实")
	}
}

// 接收者类型只在片段里出现一次时，旧检查只识别 Reader/Writer 类角色名，会漏掉任意类型的误称。
func TestFactReceiverMismatchGeneralized(t *testing.T) {
	p := Prompt{Excerpts: []snippet{{ID: 1, Code: "func (s *Stream) Close() error { return nil }"}}}
	facts := snippetFacts(p.Excerpts)
	if !p.factClaim(articleSection{Text: "Reader.Close 会忽略写入失败。", Refs: []int{1}}, facts) {
		t.Fatal("任意类型的接收者误称都应识别")
	}
	if p.factClaim(articleSection{Text: "Stream.Close 会忽略写入失败。", Refs: []int{1}}, facts) {
		t.Fatal("正确接收者被误判")
	}
	if p.factClaim(articleSection{Text: "Reader.End 会忽略写入失败。", Refs: []int{1}}, facts) {
		t.Fatal("非引用片段中的方法不应按接收者判断")
	}
	if p.factClaim(articleSection{Text: "Stream.Close 与 Reader.Close 语义相同。", Refs: []int{1}}, facts) {
		t.Fatal("同时提到真实接收者时不应判定误称")
	}
	p2 := Prompt{Excerpts: []snippet{{ID: 1, Package: "cache", Code: "func (s *Stream) Close() error { return nil }"}}}
	if p2.factClaim(articleSection{Text: "cache.Close 会忽略写入失败。", Refs: []int{1}}, snippetFacts(p2.Excerpts)) {
		t.Fatal("包名限定不应当作类型接收者")
	}
}

// 旧逻辑只要片段含 return nil 就把空切片断言判为风险，存在混合返回时会误判。
func TestFactEmptySliceReturn(t *testing.T) {
	p := Prompt{Excerpts: []snippet{{ID: 1, Code: "func Load(failed bool) []byte { if failed { return nil }; return data }"}}}
	facts := snippetFacts(p.Excerpts)
	if p.factClaim(articleSection{Text: "失败时返回空切片。", Refs: []int{1}}, facts) {
		t.Fatal("存在非 nil 返回时不能断言空切片")
	}
	p.Excerpts = []snippet{{ID: 1, Code: "func Empty() []byte { return nil }"}}
	facts = snippetFacts(p.Excerpts)
	if !p.factClaim(articleSection{Text: "该函数返回空切片。", Refs: []int{1}}, facts) {
		t.Fatal("所有返回均为 nil 时应识别空切片断言")
	}
	if p.factClaim(articleSection{Text: "无法确定是否返回空切片。", Refs: []int{1}}, facts) {
		t.Fatal("带限定的表述不应被拦截")
	}
}

// 旧规则没有核对错误出口，无法识别与所有返回分支相反的错误处理断言。
func TestFactErrorReturn(t *testing.T) {
	p := Prompt{Excerpts: []snippet{{ID: 1, Code: "func Parse(s string) error { return nil }"}}}
	facts := snippetFacts(p.Excerpts)
	if !p.factClaim(articleSection{Text: "解析失败时返回错误。", Refs: []int{1}}, facts) {
		t.Fatal("所有分支返回 nil 时应识别错误断言")
	}
	if p.factClaim(articleSection{Text: "解析成功时返回错误。", Refs: []int{1}}, facts) {
		t.Fatal("带成功限定的表述不能按失败分支判断")
	}
	p.Excerpts = []snippet{{ID: 1, Code: "func Parse(s string) error { if s == \"\" { return errEmpty }; return nil }"}}
	facts = snippetFacts(p.Excerpts)
	if p.factClaim(articleSection{Text: "解析失败时返回错误。", Refs: []int{1}}, facts) {
		t.Fatal("存在非 nil 错误返回时不应判定")
	}
	p.Excerpts = []snippet{{ID: 1, Code: "func Check() error { return errBoom }"}}
	facts = snippetFacts(p.Excerpts)
	if !p.factClaim(articleSection{Text: "检查不会返回错误。", Refs: []int{1}}, facts) {
		t.Fatal("所有分支返回 nil 时否认错误也产生矛盾")
	}
	if p.factClaim(articleSection{Text: "解析失败时不会返回错误。", Refs: []int{1}}, facts) {
		t.Fatal("限定在失败分支的断言不能直接套到任意非 nil 返回")
	}
}

func TestFlaggedUsesFactEvidence(t *testing.T) {
	p := Prompt{Excerpts: []snippet{{ID: 1, Code: "func (s *Stream) Close() error { return nil }"}}}
	doc := &article{Sections: make([]articleSection, 7)}
	doc.Sections[4] = articleSection{Text: "调用 Reader.Close 时忽略失败。", Refs: []int{1}}
	if got := p.flagged(doc); got != "5" {
		t.Fatal(got)
	}
}

// 旧逻辑对截断片段只看到 return nil, 就认定与空切片冲突；完整分支明确返回非 nil 时仍会误判。
func TestAmbiguousMethodUsesReturnFacts(t *testing.T) {
	p := Prompt{Excerpts: []snippet{{ID: 1, Code: "func Load(failed bool) []byte { if failed { return nil }; return data }"}}}
	if p.ambiguousMethod(articleSection{Text: "失败时返回空切片。", Refs: []int{1}}) {
		t.Fatal("存在非 nil 返回时不应报空切片冲突")
	}
	p.Excerpts = []snippet{{ID: 1, Code: "func Load() []byte { return nil }"}}
	if !p.ambiguousMethod(articleSection{Text: "失败时返回空切片。", Refs: []int{1}}) {
		t.Fatal("全部返回 nil 时应识别空切片冲突")
	}
	p.Excerpts = []snippet{{ID: 1, Code: "func (s *Stream) Close() {}"}}
	if !p.ambiguousMethod(articleSection{Text: "Closer 会关闭流。", Refs: []int{1}}) {
		t.Fatal("接口角色误称应保留")
	}
	if p.ambiguousMethod(articleSection{Text: "Closer 与 Stream.Close 都关闭流。", Refs: []int{1}}) {
		t.Fatal("已点名真实方法时不应报角色误称")
	}
}
