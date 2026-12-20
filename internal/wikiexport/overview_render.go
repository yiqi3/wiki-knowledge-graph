package wikiexport

import (
	"fmt"
	"path"
	"regexp"
	"strings"
)

var qualifiedEntry = regexp.MustCompile(`([A-Za-z_][A-Za-z0-9_]*)\.([A-Z][A-Za-z0-9_]*)`)

func (p Prompt) validOverview(doc *article, coverage map[int]bool) bool {
	used, total := 0, 0
	hasEntry, matched := false, false
	if len(doc.Sections) != 7 || len(p.Excerpts) == 0 {
		return false
	}
	start := doc.Sections[3]
	packages := map[string]bool{}
	declared := map[string]bool{}
	for i, s := range p.Excerpts {
		if s.Test {
			continue
		}
		packages[s.Package] = true
		total++
		if coverage[i+1] {
			used++
		}
		if s.Entry != "" {
			hasEntry = true
		}
	}
	for _, id := range start.Refs {
		if id < 1 || id > len(p.Excerpts) {
			return false
		}
		ex := p.Excerpts[id-1]
		if ex.Test || ex.Entry == "" {
			continue
		}
		name, _, _ := strings.Cut(strings.TrimPrefix(ex.Entry, "func "), "(")
		name, _, _ = strings.Cut(name, "[")
		declared[ex.Package+"."+name] = true
		for _, word := range identifier.FindAllString(start.Text, -1) {
			if name == word {
				matched = true
			}
		}
	}
	for _, q := range qualifiedEntry.FindAllStringSubmatch(start.Text, -1) {
		if packages[q[1]] && !declared[q[0]] {
			return false
		}
	}
	return used*2 >= total && (!hasEntry || matched)
}

func (c *catalog) navigation() string {
	var b strings.Builder
	n := 0
	wanted := map[*unit]snippet{}
	for _, s := range c.overview.modules {
		wanted[s.module] = s
		if s.module.article != nil {
			n++
		}
	}
	fmt.Fprintf(&b, "### 模块导读\n\n全库 %d 组，汇总输入包括 %d 组模型分析、%d 组仅有静态证据。下列导航最多列出 80 组。\n\n", len(c.Units), n, len(c.overview.modules)-n)
	used := map[*unit]bool{}
	if doc := c.Whole.article; doc != nil {
		for _, sec := range doc.Sections {
			for _, id := range sec.Refs {
				used[c.overview.modules[id-1].module] = true
			}
		}
	}
	total, cited := 0, 0
	for _, m := range c.Units {
		if m.hasProduction() {
			total++
			if used[m] {
				cited++
			}
		}
	}
	fmt.Fprintf(&b, "含生产源码的分组共 %d 个，总览正文引用 %d 个。未引用组仍保留模块入口与独立说明。\n\n", total, cited)
	for _, m := range c.Units[:min(80, len(c.Units))] {
		target := "../../../knowledge/zh/" + m.ID + "/概述.md"
		if len(m.Files) >= 3 {
			target = "../核心功能模块/" + m.ID + ".md"
		}
		suffix := ""
		if !m.hasProduction() {
			suffix = " · 非生产"
		} else if !used[m] {
			suffix = " · 正文未引"
		}
		if ex := wanted[m]; ex.Entry != "" {
			if name := declarationName.FindStringSubmatch(ex.Entry); len(name) > 1 {
				suffix += " · " + literal(ex.Package+"."+name[1]) + " " + link(ex.file, ex.line)
			}
		}
		fmt.Fprintf(&b, "- %s · [%s](%s)%s\n", literal(path.Dir(m.Files[0].Path)), literal(m.Title), target, suffix)
	}
	return b.String() + "\n" + c.Whole.buildNotes()
}

// 包含关系与静态调用分别绘制。图只使用本地目录和已复核的实际调用点。
func (c *catalog) architecture() string {
	var b strings.Builder
	b.WriteString("虚线表示目录归属，实线表示跨目录静态调用样例。图中最多展示 32 个当前构建下的生产目录和 32 对调用。\n\n```mermaid\ngraph TB\n R[\"项目\"]\n")
	ids := map[string]int{}
	var refs []string
	for _, f := range c.Whole.Files {
		dir := path.Dir(f.Path)
		if !f.production() || ids[dir] != 0 {
			continue
		}
		id := len(ids) + 1
		ids[dir] = id
		label := graphLabel(dir)
		if dir == "." {
			label = "根目录"
		}
		fmt.Fprintf(&b, " R -.->|包含| P%d[\"%s\"]\n", id, label)
		if len(refs) < 2 {
			refs = append(refs, link(f.Path, 0))
		}
		if id >= 32 {
			break
		}
	}
	if len(ids) == 0 {
		return "本次未识别默认构建下的生产目录。\n\n```mermaid\ngraph TB\n R[\"非生产样本\"]\n```\n\n**图表来源** " + c.Whole.refs(2) + "\n"
	}
	seen := map[[2]int]bool{}
	var examples []call
	for _, e := range c.Whole.directProduction() {
		a, bID := ids[path.Dir(e.From.Path)], ids[path.Dir(e.To.Path)]
		pair := [2]int{a, bID}
		if a == 0 || bID == 0 || a == bID || seen[pair] {
			continue
		}
		seen[pair] = true
		fmt.Fprintf(&b, " P%d -->|调用 %s| P%d\n", a, graphLabel(e.To.Name), bID)
		if len(refs) < 5 {
			refs = append(refs, link(e.From.Path, e.Line))
		}
		examples = append(examples, e)
		if len(seen) >= 32 {
			break
		}
	}
	b.WriteString("```\n\n**图表来源** " + strings.Join(refs, "、") + "\n")
	if len(examples) > 0 {
		b.WriteString("\n### 跨目录调用依据\n\n" + evidence(examples))
	}
	return b.String()
}

// 汇总服务失败时，保留原始模块分析和可定位的入口，不将拼接结果计作模型总稿。
func (c *catalog) extractedOverview() string {
	var body, entries strings.Builder
	body.WriteString("### 功能列表与技术栈\n\n独立汇总稿不可用。以下按组展示已通过引用检查的模型原文，语义待验证。\n\n")
	count := 0
	for _, s := range c.overview.modules {
		m := s.module
		if s.Test || m.article == nil {
			continue
		}
		fmt.Fprintf(&body, "- %s · %s %s\n", literal(s.Package), m.article.Sections[0].Text, m.references(0))
		fmt.Fprintf(&body, "  - %s %s\n", m.article.Sections[4].Text, m.references(4))
		if s.Entry != "" {
			fmt.Fprintf(&entries, "- %s · %s · %s\n", literal(s.Package), literal(s.Entry), link(s.file, s.line))
		}
		count++
		if count >= 20 {
			break
		}
	}
	if count == 0 {
		return ""
	}
	if entries.Len() > 0 {
		body.WriteString("\n### 快速上手入口\n\n" + entries.String())
	}
	return body.String() + "\n"
}
