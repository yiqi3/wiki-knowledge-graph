package wikiexport

import (
	"regexp"
	"strings"
)

var declarationName = regexp.MustCompile(`^func\s+(?:\([^)]*\)\s*)?([A-Za-z_]\w*)`)

// 总览的分组编号通过原模块的局部编号映射到源码。快速上手优先展示实际入口。
func (m *unit) references(i int) string {
	return m.pageReferences(i, nil)
}

// 每段先选文中明确提及的函数，再选尚未引用的来源，保持章节来源紧邻对应正文。
func (m *unit) pageReferences(i int, used map[string]bool) string {
	if m.ID == "project" {
		if refs := m.overviewRefs(i, used); refs != "" {
			return refs
		}
	}
	var ranks [3][]string
	words := map[string]bool{}
	for _, w := range identifier.FindAllString(m.article.Sections[i].Text, -1) {
		words[w] = true
	}
	seen := map[string]bool{}
	add := func(s snippet) {
		l := link(s.file, s.line)
		if !seen[l] {
			rank := 1
			if used[l] {
				rank = 2
			}
			name := declarationName.FindStringSubmatch(s.Code + s.Entry)
			if len(name) > 1 && words[name[1]] {
				rank = 0
			}
			ranks[rank] = append(ranks[rank], l)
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
		for _, n := range ids {
			add(sub.excerpts[n-1])
		}
	}
	if i == 2 || i == 4 {

		groups := map[int]bool{}
		for _, id := range m.article.Sections[i].Refs {
			groups[id] = true
		}

		for _, b := range m.bridges {
			if (groups[b.From] || groups[b.To]) && (words[b.Caller] || words[b.Callee]) {
				add(snippet{file: b.site.From.Path, line: b.site.Line})
				add(snippet{file: b.site.To.Path, line: b.site.To.StartLine})
			}
		}
	}
	var refs []string
	for _, group := range ranks {
		for _, l := range group {
			if len(refs) >= max(3, len(ranks[0])) {
				break
			}
			if used != nil {
				used[l] = true
			}
			refs = append(refs, l)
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
		if !s.Test {
			add(s.file)
		}
	}
	for _, f := range m.Files {
		if f.production() {
			add(f.Path)
		}
	}
	for _, f := range m.Files {
		if len(files) >= 5 {
			break
		}
		add(f.Path)
	}
	return files
}
