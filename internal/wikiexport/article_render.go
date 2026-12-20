package wikiexport

import (
	"path"
	"strings"
)

// 同目录有多组时按生产文件分配，再优先把同名测试放回所属组。保持原来的目录标识和每组上限。
func balance(units []*unit) {
	byDir := map[string][]*unit{}
	for _, m := range units {
		dir := path.Dir(m.Files[0].Path)
		byDir[dir] = append(byDir[dir], m)
	}
	for _, ms := range byDir {
		if len(ms) < 2 {
			continue
		}
		var src, tests []*source
		for _, m := range ms {
			for _, f := range m.Files {
				if f.Test {
					tests = append(tests, f)
				} else {
					src = append(src, f)
				}
			}
			m.Files = nil
		}
		owner := map[string]*unit{}
		for i, f := range src {
			m := ms[i*len(ms)/len(src)]
			m.Files = append(m.Files, f)
			owner[f.Path] = m
		}
		for _, f := range tests {
			m := owner[strings.TrimSuffix(f.Path, "_test.go")+".go"]
			if m == nil || len(m.Files) >= 12 || len(ms[len(ms)-1].Files) == 0 {
				m = ms[0]
				for _, v := range ms {
					if len(v.Files) < len(m.Files) {
						m = v
					}
				}
			}
			m.Files = append(m.Files, f)
		}
	}
}

func (m *unit) hasProduction() bool {
	for _, f := range m.Files {
		if !f.Test {
			return true
		}
	}
	return false
}

func (m *unit) authored(section func(int, string)) {
	if m.ID == "project" {
		section(0, "本页由模型汇总模块分析，内容待验证。"+m.stats())
		section(1, m.directory)
		section(2, m.architecture)
		section(3, m.entries())
		section(4, "")
		section(5, "[本节为通用指导/总结性内容] 仅依据静态实现，未测量耗时和内存。")
		section(6, "")
		return
	}
	section(0, "本文由模型依据函数片段编写，内容待验证。"+m.stats())
	var files []*source
	for _, f := range m.Files {
		if !f.Test {
			files = append(files, f)
		}
	}
	if len(files) == 0 {
		files = m.Files
	}
	section(1, m.directory+fileTable(files))
	section(2, m.diagram())
	section(3, m.branches()+"\n"+evidence(m.sample(5)))
	section(4, m.boundary()+"\n\n"+m.stack())
	section(5, "[本节为通用指导/总结性内容] 性能讨论依据静态实现，未测量耗时和内存。")
	section(6, "")
}

func (m *unit) cardBody(kind string) string {
	switch kind {
	case "overview":
		return m.prose(0) + m.prose(3)
	case "architecture":
		return m.prose(2) + m.prose(1)
	case "tech_stack":
		return m.prose(4) + m.prose(5)
	default:
		return m.prose(6)
	}
}
func (m *unit) entries() string {
	var b strings.Builder
	seen := map[int]bool{}
	for _, id := range m.article.Sections[3].Refs {
		s := m.excerpts[id-1]
		if seen[id] || s.Entry == "" {
			continue
		}
		seen[id] = true
		b.WriteString("- " + literal(s.Package) + " · " + literal(s.Entry) + " · " + link(s.file, s.line) + "\n")
	}
	return b.String()
}
