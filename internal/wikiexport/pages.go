package wikiexport

import (
	"fmt"
	"go/ast"
	"maps"
	"slices"
	"strconv"
	"strings"
	"unicode"
	"unicode/utf8"

	"go.yaml.in/yaml/v3"
	"repo-wiki/internal/model"
)

func goImports(f *ast.File) []string {
	if f == nil {
		return nil
	}
	var out []string
	for _, imp := range f.Imports {
		s, err := strconv.Unquote(imp.Path.Value)
		if err == nil && !strings.ContainsAny(s, "@:\\") && !strings.HasPrefix(s, "/") {
			out = append(out, s)
		}
	}
	return out
}

func (m *unit) stack() string {
	refs := map[string]string{}
	for _, f := range m.Files {
		if m.article != nil && !f.production() && m.hasProduction() {
			continue
		}
		for _, imp := range f.Imports {
			if refs[imp] == "" {
				refs[imp] = f.Path
			}
		}
	}
	if len(refs) == 0 {
		return "没有可列出的 Go 导入声明。当前按文件类型统计语言，其他语言的包管理器、框架版本和运行时依赖需要另查清单。\n"
	}
	var b strings.Builder
	fmt.Fprintf(&b, "实际读到 %d 个不同的 Go 导入路径。以下每项列出一处导入文件，最多展示十二项。\n\n", len(refs))
	keys := slices.Sorted(maps.Keys(refs))
	for _, k := range keys[:min(12, len(keys))] {
		fmt.Fprintf(&b, "- %s — %s\n", literal(k), link(refs[k], 0))
	}
	return b.String()
}

func (m *unit) style() string {
	counts := map[string]int{}
	examples := map[string]string{}
	for _, f := range m.Files {
		for _, n := range f.Symbols {
			first, _ := utf8.DecodeRuneInString(n.Name)
			key := "其他开头"
			switch {
			case unicode.IsUpper(first):
				key = "大写字母开头"
			case unicode.IsLower(first):
				key = "小写字母开头"
			case first == '_':
				key = "下划线开头"
			}
			counts[key]++
			if examples[key] == "" {
				examples[key] = literal(n.Name) + " " + link(n.Path, n.StartLine)
			}
		}
	}
	var b strings.Builder
	for _, k := range slices.Sorted(maps.Keys(counts)) {
		fmt.Fprintf(&b, "- %s共 %d 处，例如 %s。\n", k, counts[k], examples[k])
	}
	if b.Len() == 0 {
		b.WriteString("没有足够的符号样本归纳命名习惯。\n")
	}
	b.WriteString("\n这些统计包含测试和非导出定义，只描述已有写法。修改公开名称时需另外核对其他包的引用、配置中的字符串以及兼容性要求。\n")
	return b.String()
}

func (m *unit) boundary() string {
	if m.ID == "project" {
		return fmt.Sprintf("全库按目录组织，当前记录了 %d 条静态调用边。下表选取调用位置，完整边集及证据类型保存在 graph.json。", len(m.Calls))
	}
	return fmt.Sprintf("从本组文件可追踪到 %d 个其他分组，另有 %d 条来自其他分组的调用边。分组是浏览目录，跨组调用可能发生在同一个语言包内。", len(m.Dependencies), len(m.Incoming))
}

func (m *unit) refs(n int) string {
	var links []string
	for _, f := range m.Files[:min(n, len(m.Files))] {
		links = append(links, link(f.Path, 0))
	}
	return strings.Join(links, "、")
}

func (m *unit) page(draft string) string {
	var b strings.Builder
	fmt.Fprintf(&b, "# %s\n\n<cite>\n**本文引用的文件**\n\n", literal(m.Title))
	for _, f := range m.citedFiles() {
		fmt.Fprintf(&b, "- %s\n", link(f, 0))
	}
	b.WriteString("</cite>\n\n## 目录\n")
	parts := []string{"简介", "核心组件", "架构总览", "详细分析", "依赖分析", "性能考虑", "结论"}
	for i, k := range parts {
		fmt.Fprintf(&b, "%d. [%s](#%s)\n", i+1, k, k)
	}
	used := map[string]bool{}
	section := func(i int, body string) {
		refs := m.sectionRefs(body)
		if m.article != nil {
			refs = m.pageReferences(i, used)
			title := ""
			if m.ID == "project" {
				title = []string{"", "功能列表", "模块关系", "快速上手", "技术栈与依赖", "", ""}[i]
				if title != "" {
					title = "### " + title + "\n\n"
				}
			}
			body = title + m.article.Sections[i].Text + "\n\n**章节来源** " + refs + "\n\n" + body
			fmt.Fprintf(&b, "\n## %s\n\n%s\n", parts[i], strings.TrimSpace(body))
			return
		}
		fmt.Fprintf(&b, "\n## %s\n\n%s\n\n**章节来源** %s\n", parts[i], body, refs)
	}
	if m.article != nil {
		m.authored(section)
		return b.String()
	}
	section(0, m.stats()+"\n\n状态为待验证。下文的定义与调用均来自工作区静态快照。先按文件表找到符号，再对照箭头和调用行检查实际分支。表格最多列出十二个文件，完整路径清单见模块索引。")
	section(1, m.directory+m.descriptions()+fileTable(m.Files))
	if m.architecture != "" {
		section(2, m.architecture)
	} else {
		section(2, m.diagram())
	}
	section(3, m.boundary()+"\n\n"+m.quickStart()+"\n\n"+m.flowAnalysis()+"\n"+evidence(m.sample(12))+m.branches()+m.draftSection(draft))
	incoming := ""
	if m.ID != "project" {
		incoming = "\n### 来自其他分组的调用\n\n" + strings.ReplaceAll(evidence(m.Incoming[:min(len(m.Incoming), 6)]), "- E", "- I")
	}
	section(4, m.stack()+incoming)
	section(5, m.hotspot())
	section(6, "[本节为通用指导/总结性内容]\n\n变更前按节点 ID 分别检查调用方和被调方。图中的调用仅表示静态分析的候选关系，同名目标可能有多个。每条边需要独立的调用点，间接路径不能作为直接调用的证明。修改后重新生成并校验文档，再用测试核对关键分支的输入和输出。")
	return b.String()
}

var cardKinds = []string{"概述", "架构设计", "技术栈", "编码规范"}

func (m *unit) card(title, kind, body string) string {
	if m.article != nil {
		body = m.cardBody(kind) + body
	}
	if kind == "overview" && len(m.Files) < 3 {
		body += "\n" + m.quickStart()
	}
	fm, _ := yaml.Marshal(map[string]any{"name": m.Title + " · " + title, "kind": kind, "status": model.StatusPending, "basis": "工作区文件摘要与静态分析", "source_files": m.cardSources(kind), "module": m.ID})
	return "---\n" + string(fm) + "---\n\n## " + literal(m.Title) + " · " + title + "\n\n" + m.stats() + "\n\n" + body + "\n\n**章节来源** " + m.sectionRefs(body) + "\n\n[本节为通用指导/总结性内容] 引用对应本次扫描的工作区。修改、移动或删除来源后，应重新核对定义位置和依赖方向，结合测试确认实际行为，再决定是否采纳为已验证知识。\n"
}
func (m *unit) cards(draft string) map[string]string {
	return map[string]string{
		"概述":   m.card("概述", "overview", m.descriptions()+"### 关键文件\n\n"+fileTable(m.Files)+"\n"+m.boundary()+m.branches()),
		"架构设计": m.card("架构设计", "architecture", m.diagram()+"\n### 调用证据\n\n"+evidence(m.sample(12))+m.draftSection(draft)),
		"技术栈":  m.card("技术栈", "tech_stack", "### 导入与文件类型\n\n"+m.stack()),
		"编码规范": m.card("编码规范", "conventions", "### 命名与维护\n\n"+m.style()),
	}
}
