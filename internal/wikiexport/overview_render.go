package wikiexport

import (
	"fmt"
	"path"
	"strings"

	"repo-wiki/internal/retrieval"
)

func (p Prompt) validOverview(doc *article, coverage map[int]bool) bool {
	used, total := 0, 0
	hasEntry, matched := false, false
	start := doc.Sections[3]
	for i, s := range p.Excerpts {
		if s.Test {
			continue
		}
		total++
		if coverage[i+1] {
			used++
		}
		if s.Entry != "" {
			hasEntry = true
		}
	}
	for _, id := range start.Refs {
		ex := p.Excerpts[id-1]
		if ex.Entry == "" {
			continue
		}
		name, _, _ := strings.Cut(strings.TrimPrefix(ex.Entry, "func "), "(")
		name, _, _ = strings.Cut(name, "[")
		for _, word := range identifier.FindAllString(start.Text, -1) {
			if name == word {
				matched = true
			}
		}
	}
	return used*2 >= total && (!hasEntry || matched)
}

func (c *catalog) navigation() string {
	var b strings.Builder
	n := 0
	for _, s := range c.overview.modules {
		if s.module.article != nil {
			n++
		}
	}
	fmt.Fprintf(&b, "### 模块导读\n\n全库 %d 组，汇总输入包括 %d 组模型分析、%d 组仅有静态证据。下列导航最多列出 80 组。\n\n", len(c.Units), n, len(c.overview.modules)-n)
	for _, m := range c.Units[:min(80, len(c.Units))] {
		target := "../../../knowledge/zh/" + m.ID + "/概述.md"
		if len(m.Files) >= 3 {
			target = "../核心功能模块/" + m.ID + ".md"
		}
		fmt.Fprintf(&b, "- %s · [%s](%s)\n", literal(path.Dir(m.Files[0].Path)), literal(m.Title), target)
	}
	return b.String() + "\n"
}

// 包含关系与静态调用分别绘制。图只使用本地目录和已复核的实际调用点。
func (c *catalog) architecture() string {
	var b strings.Builder
	b.WriteString("虚线表示目录归属，实线表示跨目录静态调用样例。图中最多展示 32 个非测试路径目录和 32 对调用。\n\n```mermaid\ngraph TB\n R[\"项目\"]\n")
	ids := map[string]int{}
	var refs []string
	for _, f := range c.Whole.Files {
		dir := path.Dir(f.Path)
		if f.Test || ids[dir] != 0 {
			continue
		}
		id := len(ids) + 1
		ids[dir] = id
		label := graphLabel(dir)
		if dir == "." {
			label = "根目录"
		}
		fmt.Fprintf(&b, " R -.->|包含| P%d[\"%s\"]\n", id, label)
		refs = append(refs, link(f.Path, 0))
		if id >= 32 {
			break
		}
	}
	if len(ids) == 0 {
		return c.Whole.diagram()
	}
	seen := map[[2]int]bool{}
	var examples []call
	for _, e := range c.Whole.Calls {
		a, bID := ids[path.Dir(e.From.Path)], ids[path.Dir(e.To.Path)]
		pair := [2]int{a, bID}
		if a == 0 || bID == 0 || a == bID || seen[pair] {
			continue
		}
		if retrieval.IsTestPath(e.From.Path) || retrieval.IsTestPath(e.To.Path) {
			continue
		}
		seen[pair] = true
		fmt.Fprintf(&b, " P%d -->|调用 %s| P%d\n", a, graphLabel(e.To.Name), bID)
		refs = append(refs, link(e.From.Path, e.Line))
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
