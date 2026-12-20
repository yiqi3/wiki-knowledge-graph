package wikiexport

import (
	"cmp"
	"fmt"
	"maps"
	"net/url"
	"path"
	"slices"
	"strings"

	"repo-wiki/internal/model"
	"repo-wiki/internal/retrieval"
)

func literal(s string) string {
	return "\x60" + strings.ReplaceAll(strings.Join(strings.Fields(s), " "), "\x60", "｀") + "\x60"
}
func link(file string, line int) string {
	u := (&url.URL{Path: file}).EscapedPath()
	u = strings.NewReplacer("(", "%28", ")", "%29").Replace(u)
	label := strings.NewReplacer("[", "［", "]", "］", "<", "＜", ">", "＞", "|", "｜").Replace(path.Base(file))
	if line > 0 {
		label += fmt.Sprintf(" L%d", line)
		u += fmt.Sprintf("#L%d", line)
	}
	return "[" + label + "](file://" + u + ")"
}
func (m *unit) paths() []string {
	list := make([]string, 0, len(m.Files))
	for _, f := range m.Files {
		list = append(list, f.Path)
	}
	return list
}

func (m *unit) stats() string {
	langs := map[string]int{}
	tests, symbols, lines := 0, 0, 0
	for _, f := range m.Files {
		langs[f.Language]++
		if f.Test {
			tests++
		}
		lines += f.Lines
		symbols += len(f.Symbols)
	}
	var parts []string
	for _, lang := range slices.Sorted(maps.Keys(langs)) {
		parts = append(parts, fmt.Sprintf("%s %d 个", lang, langs[lang]))
	}
	return fmt.Sprintf("%s 覆盖 %d 个文件，共 %d 行，其中按路径识别的测试文件有 %d 个。文件类型分布为 %s。图谱记录了 %d 个符号定义和 %d 条从本范围发出的静态调用边。", literal(m.Title), len(m.Files), lines, tests, strings.Join(parts, "、"), symbols, len(m.Calls))
}

func fileTable(files []*source) string {
	var b strings.Builder
	b.WriteString("| 文件 | 语言与行数 | 定义位置（按源码顺序，最多四处） |\n|---|---|---|\n")
	for _, f := range files[:min(len(files), 12)] {
		var names []string
		for _, n := range f.Symbols[:min(4, len(f.Symbols))] {
			names = append(names, literal(n.Name)+" "+link(n.Path, n.StartLine))
		}
		if len(names) == 0 {
			names = []string{"未抽取到符号，按文件查看"}
		}
		kind := ""
		if f.Test {
			kind = "（测试）"
		}
		fmt.Fprintf(&b, "| %s%s | %s · %d | %s |\n", link(f.Path, 0), kind, f.Language, f.Lines, strings.Join(names, "、"))
	}
	return b.String()
}

// 选取实际调用点。优先覆盖不同的生产调用方，避免一个测试函数占满图表。
func (m *unit) sample(limit int) []call {
	var main, rest []call
	seen := map[string]bool{}
	targets := map[string]bool{}
	for _, e := range m.Calls {
		if !seen[e.From.ID] && !targets[e.To.ID] && !retrieval.IsTestPath(e.From.Path) {
			main = append(main, e)
			seen[e.From.ID] = true
			targets[e.To.ID] = true
			if len(main) == limit {
				return main
			}
		} else if len(rest) < limit {
			rest = append(rest, e)
		}
	}
	return append(main, rest[:min(len(rest), limit-len(main))]...)
}
func graphLabel(s string) string {
	return strings.Map(func(r rune) rune {
		if r >= '0' && r <= '9' || r >= 'a' && r <= 'z' || r >= 'A' && r <= 'Z' || r == '_' || r == '.' || r >= 0x4e00 && r <= 0x9fff {
			return r
		}
		return '_'
	}, s)
}

func (m *unit) diagram() string {
	if m.article != nil && m.ID != "project" {
		if edges := m.articleCalls(); len(edges) > 0 {
			return m.sequence(edges)
		}
	}
	var b strings.Builder
	b.WriteString("\x60\x60\x60mermaid\nflowchart LR\n")
	edges := m.sample(8)
	var refs []string
	ids := map[string]int{}
	node := func(n model.GraphNode) int {
		if ids[n.ID] == 0 {
			ids[n.ID] = len(ids) + 1
			fmt.Fprintf(&b, " N%d[\"%s · %s L%d\"]\n", ids[n.ID], graphLabel(n.Name), graphLabel(path.Base(n.Path)), n.StartLine)
		}
		return ids[n.ID]
	}
	for _, e := range edges {
		src, dst := node(e.From), node(e.To)
		fmt.Fprintf(&b, " N%d -->|L%d| N%d\n", src, e.Line, dst)
		refs = append(refs, link(e.From.Path, e.Line))
	}
	if len(edges) == 0 {
		for i, f := range m.Files[:min(6, len(m.Files))] {
			fmt.Fprintf(&b, " M[范围] -->|包含| F%d[\"%s\"]\n", i, graphLabel(path.Base(f.Path)))
			refs = append(refs, link(f.Path, 0))
		}
	}
	b.WriteString("\x60\x60\x60\n\n**图表来源** " + strings.Join(refs, "、") + "\n")
	return b.String()
}

func evidence(calls []call) string {
	var b strings.Builder
	for i, e := range calls {
		fmt.Fprintf(&b, "- E%d · %s 在 %s 调用 %s，目标定义见 %s。\n", i+1, literal(e.From.Name), link(e.From.Path, e.Line), literal(e.To.Name), link(e.To.Path, e.To.StartLine))
	}
	if len(calls) == 0 {
		b.WriteString("当前图谱没有这类静态边，不能据此排除接口分派、运行时注册或配置驱动的调用。\n")
	}
	return b.String()
}

func (m *unit) hotspot() string {
	n := map[string]int{}
	targets := map[string]model.GraphNode{}
	for _, e := range m.Calls {
		n[e.To.ID]++
		targets[e.To.ID] = e.To
	}
	ids := slices.Sorted(maps.Keys(n))
	if len(ids) == 0 {
		return "此范围没有可计数的静态调用点。文件清单和定义位置可用于定位实现，但当前证据无法识别运行时热点。"
	}
	slices.SortStableFunc(ids, func(a, b string) int { return cmp.Compare(n[b], n[a]) })
	top := targets[ids[0]]
	return fmt.Sprintf("在本范围发出的调用边中，%s 被指向 %d 次，定义见 %s。这个数字表示静态引用规模，不代表执行频次或耗时。若要调整该实现，先复核这些调用点，再用实际输入测量延迟与分配量。", literal(top.Name), n[top.ID], link(top.Path, top.StartLine))
}
