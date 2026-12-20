package wikiexport

import "strings"

// 总览的分组编号通过原模块的局部编号映射到源码。快速上手优先展示实际入口。
func (m *unit) references(i int) string {
	var refs []string
	seen := map[string]bool{}
	add := func(s snippet) {
		l := link(s.file, s.line)
		if !seen[l] {
			refs = append(refs, l)
			seen[l] = true
		}
	}
	for _, id := range m.article.Sections[i].Refs {
		ex := m.excerpts[id-1]
		if ex.module == nil || ex.module.article == nil || i == 3 {
			add(ex)
			continue
		}
		section := 0
		if i == 2 || i == 4 {
			section = i
		}
		if i == 5 {
			section = 5
		}
		sub := ex.module
		ids := sub.article.Sections[section].Refs
		for _, n := range ids[:min(len(ids), 2)] {
			add(sub.excerpts[n-1])
		}
	}
	if i == 2 || i == 4 {
		names := map[string]bool{}
		groups := map[int]bool{}
		for _, id := range m.article.Sections[i].Refs {
			groups[id] = true
		}
		for _, word := range identifier.FindAllString(m.article.Sections[i].Text, -1) {
			names[word] = true
		}
		for _, b := range m.bridges {
			if (groups[b.From] || groups[b.To]) && (names[b.Caller] || names[b.Callee]) {
				add(snippet{file: b.site.From.Path, line: b.site.Line})
				add(snippet{file: b.site.To.Path, line: b.site.To.StartLine})
			}
		}
	}
	return strings.Join(refs, "、")
}

func (m *unit) prose(i int) string {
	if m.article == nil {
		return ""
	}
	return m.article.Sections[i].Text + "\n\n**段落依据** " + m.references(i) + "\n\n"
}

func (m *unit) citedFiles() []string {
	var files []string
	seen := map[string]bool{}
	add := func(file string) {
		if !seen[file] && len(files) < 12 {
			files = append(files, file)
			seen[file] = true
		}
	}
	for _, s := range m.excerpts {
		add(s.file)
	}
	for _, f := range m.Files {
		add(f.Path)
	}
	return files
}
