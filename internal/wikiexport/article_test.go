package wikiexport

import (
	"encoding/json"
	"strings"
	"testing"
)

func TestArticleUsesLocalEvidence(t *testing.T) {
	p := Prompt{Excerpts: []snippet{{ID: 1, file: "a.go", line: 4}, {ID: 2, file: "b.go", line: 6}}}
	doc := article{Title: "输入处理"}
	for i := 0; i < 7; i++ {
		doc.Sections = append(doc.Sections, articleSection{"这一段解释返回值的约束。", []int{i%2 + 1}})
	}
	b, _ := json.Marshal(doc)
	if !p.Review(string(b)) || p.Review(string(b)+"{}") || p.Review(strings.Replace(string(b), "输入处理", "https://example.org", 1)) {
		t.Fatal("正文结构校验异常")
	}
	m := unit{article: p.parseArticle(string(b)), excerpts: p.Excerpts}
	if !strings.Contains(m.prose(1), "file://b.go#L6") {
		t.Fatal("缺失本地证据")
	}
	for _, ids := range [][]int{nil, {}, {0}, {3}} {
		doc.Sections[0].Refs = ids
		b, _ = json.Marshal(doc)
		if p.Review(string(b)) {
			t.Fatal(ids)
		}
	}
}
func TestSnippetScope(t *testing.T) {
	a := newAudit("sample")
	f := a.add("secret.go", []byte("package sample\n// private note\nfunc Start()string{return \"private value\"}"))
	ex := extractSnippet(a.fs, candidates(f)[0].fn, false)
	ex.ID = 1
	data, _ := json.Marshal(ex)
	if strings.Contains(string(data), "private") || strings.Contains(string(data), "secret.go") || !strings.Contains(string(data), "Start") {
		t.Fatal("片段范围错误")
	}
}
