package wikiexport

import (
	"encoding/json"
	"io"
	"strings"
	"unicode"
	"unicode/utf8"
)

// 七段中文可能超过八千字节，仍按每段字数和引用个数独立校验。
const MaxArticleBytes = 16 << 10

type articleSection struct {
	Text string `json:"text"`
	Refs []int  `json:"refs"`
}
type article struct {
	Title    string           `json:"title"`
	Sections []articleSection `json:"sections"`
}

// 标题和正文只接受纯文本。引用链接全部由本地生成。
func safeProse(value string, maxLen int) bool {
	if strings.ContainsFunc(value, unicode.IsControl) {
		return false
	}
	value = strings.TrimSpace(value)
	if value == "" || utf8.RuneCountInString(value) > maxLen || !strings.ContainsFunc(value, func(r rune) bool { return unicode.Is(unicode.Han, r) }) {
		return false
	}
	s := strings.ToLower(value)
	return !strings.ContainsAny(s, "[]<>\x60\\") && !strings.Contains(s, "://") && !strings.Contains(s, "www.")
}

func (p Prompt) parseArticle(raw string) *article {
	if len(raw) > MaxArticleBytes || len(p.Excerpts) == 0 {
		return nil
	}
	raw = strings.TrimSpace(raw)
	if strings.HasPrefix(raw, "```json") && strings.HasSuffix(raw, "```") {
		raw = strings.TrimSpace(strings.TrimSuffix(strings.TrimPrefix(raw, "```json"), "```"))
	}
	dec := json.NewDecoder(strings.NewReader(raw))
	dec.DisallowUnknownFields()
	var doc article
	if dec.Decode(&doc) != nil || dec.Decode(new(any)) != io.EOF || !safeProse(doc.Title, 60) || len(doc.Sections) != 7 {
		return nil
	}
	coverage := map[int]bool{}
	for _, s := range doc.Sections {
		if !safeProse(s.Text, 500) || len(s.Refs) == 0 || len(s.Refs) > 9 {
			return nil
		}
		for _, id := range s.Refs {
			if id < 1 || id > len(p.Excerpts) {
				return nil
			}
			coverage[id] = true
		}
	}
	if p.Overview && !p.validOverview(&doc, coverage) {
		return nil
	}
	if len(coverage) < min(2, len(p.Excerpts)) {
		return nil
	}
	return &doc
}

func (c *catalog) attach(r *Result, drafts map[string]Draft) {
	for _, m := range append([]*unit{&c.Whole}, c.Units...) {
		d := drafts[m.ID]
		if !d.Article {
			continue
		}

		m.article = Prompt{Excerpts: m.excerpts, Overview: m.ID == "project"}.parseArticle(d.Text)
		if m.article == nil {
			continue
		}
		if m.ID != "project" {
			m.Title = m.article.Title
		}
		r.Articles++
	}
	for i, m := range c.Units {
		r.Plan[i].Title = m.Title
	}
	if c.overview != nil {
		c.Whole.bridges = c.overview.links
		c.Whole.architecture = c.architecture()
		c.Whole.directory = c.navigation()
		if c.Whole.article == nil && r.Summarized > 0 {
			c.Whole.directory += c.extractedOverview()
		}
	}
}
