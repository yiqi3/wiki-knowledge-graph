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
		if f.production() {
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
		section(3, m.quickStart()+"\n"+m.flowAnalysis())
		section(4, m.importEvidence())
		section(5, m.costEvidence())
		section(6, "[本节为通用指导/总结性内容]")
		return
	}
	section(0, "本文由模型依据函数片段编写，内容待验证。"+m.stats())
	var files []*source
	for _, f := range m.Files {
		if f.production() {
			files = append(files, f)
		}
	}
	if len(files) == 0 {
		files = m.Files
	}
	section(1, m.directory+fileTable(files))
	section(2, m.diagram())
	section(3, m.quickStart()+"\n"+m.flowAnalysis()+"\n"+m.branches())
	section(4, m.boundary()+"\n\n"+m.stack())
	section(5, m.costEvidence())
	section(6, "[本节为通用指导/总结性内容]")
}

func (m *unit) cardBody(kind string) string {
	switch kind {
	case "overview":
		return m.prose(0) + m.prose(3)
	case "architecture":
		return m.prose(2) + m.prose(1)
	case "tech_stack":
		return m.prose(4) + m.prose(5) + m.costEvidence() + "\n\n"
	default:
		return m.prose(6)
	}
}

// 摘要不携带导入路径。另列工作区中带域名的直接导入，不据此推断版本或运行时加载。
func (m *unit) importEvidence() string {
	var b strings.Builder
	seen := map[string]bool{}
	for _, f := range m.Files {
		if !f.production() {
			continue
		}
		for _, imp := range f.Imports {
			domain, _, _ := strings.Cut(imp, "/")
			if seen[imp] || !strings.Contains(domain, ".") || strings.HasPrefix(domain, ".") || imp == m.modulePath || strings.HasPrefix(imp, m.modulePath+"/") {
				continue
			}
			seen[imp] = true
			b.WriteString("- " + literal(imp) + " · " + link(f.Path, 0) + "\n")
			if len(seen) >= 12 {
				break
			}
		}
		if len(seen) >= 12 {
			break
		}
	}
	if b.Len() == 0 {
		return ""
	}
	return "### 本地导入证据\n\n上文模型只收到模块摘要和选定调用。下列带域名的直接导入来自本地当前生产路径，排除已识别的当前模块，最多列出十二项。是否参与构建还取决于构建条件。\n\n" + b.String()
}
