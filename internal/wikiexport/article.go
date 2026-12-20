package wikiexport

import (
	"encoding/json"
	"io"
	"path"
	"strings"
	"unicode"
	"unicode/utf8"
)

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
	if len(raw) > 8192 || len(p.Excerpts) == 0 {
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
	if len(coverage) < min(2, len(p.Excerpts)) {
		return nil
	}
	return &doc
}

func (m *unit) prose(i int) string {
	if m.article == nil {
		return ""
	}
	s := m.article.Sections[i]
	var refs []string
	seen := map[int]bool{}
	for _, id := range s.Refs {
		if seen[id] {
			continue
		}
		seen[id] = true
		ex := m.excerpts[id-1]
		refs = append(refs, link(ex.file, ex.line))
	}
	return s.Text + "\n\n**段落依据** " + strings.Join(refs, "、") + "\n\n"
}

func (c *catalog) attach(r *Result, drafts map[string]Draft) {
	for _, m := range append([]*unit{&c.Whole}, c.Units...) {
		d := drafts[m.ID]
		if !d.Article {
			continue
		}
		m.excerpts = m.samples()
		m.article = Prompt{Excerpts: m.excerpts}.parseArticle(d.Text)
		if m.article == nil {
			continue
		}
		if m.ID != "project" {
			m.Title = m.article.Title
		}
		r.Articles++
	}
	var nav strings.Builder
	for i, m := range c.Units {
		r.Plan[i].Title = m.Title
		if i >= 80 || c.Whole.article == nil {
			continue
		}
		if i == 0 {
			nav.WriteString("### 模块导读\n\n模型正文依据有限样本。下面按实际目录列出各组，未出现在正文中的模块也可独立查阅。\n\n")
		}
		nav.WriteString("- " + literal(path.Dir(m.Files[0].Path)) + " · " + literal(m.Title) + " · " + link(m.Files[0].Path, 0) + "\n")
	}
	if nav.Len() > 0 {
		c.Whole.directory = nav.String() + "\n"
	}
}
