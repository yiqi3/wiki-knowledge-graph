package wikiexport

import (
	"bytes"
	"fmt"
	"maps"
	"slices"
	"strings"
	"unicode/utf8"

	"go.yaml.in/yaml/v3"

	"repo-wiki/internal/model"
)

// 仅引用文件开头明确的注释或文档标题，不把注释转述成已验证事实。
func fileSummary(body []byte) string {
	first, _, _ := bytes.Cut(body, []byte{'\n'})
	line := strings.TrimSpace(string(first))
	for _, prefix := range []string{"// ", "# ", "-- "} {
		if !strings.HasPrefix(line, prefix) {
			continue
		}
		text := strings.TrimSpace(strings.TrimPrefix(line, prefix))
		if utf8.RuneCountInString(text) > 150 || strings.ContainsAny(text, "<>/\\@") || strings.Contains(text, "Copyright") {
			return ""
		}
		return text
	}
	return ""
}

func (m *unit) descriptions() string {
	var b strings.Builder
	n := 0
	for _, f := range m.Files {
		if f.Summary == "" || f.Test {
			continue
		}
		if n == 0 {
			b.WriteString("### 文件自述（首行摘录）\n\n")
		}
		fmt.Fprintf(&b, "- %s · %s\n", link(f.Path, 1), literal(f.Summary))
		n++
		if n == 6 {
			break
		}
	}
	if n > 0 {
		b.WriteByte('\n')
	}
	return b.String()
}

func (m *unit) cardSources(kind string) []string {
	names := m.paths()
	if kind == "architecture" {
		if m.article != nil {
			for _, e := range m.articleCalls() {
				names = append(names, e.To.Path)
			}
		}
		for _, e := range m.sample(12) {
			names = append(names, e.To.Path)
		}
	}
	slices.Sort(names)
	return slices.Compact(names)
}

// 至少两个模块中存在显式导入时才列为共享依赖，不从相似的目录名推测。
func (c *catalog) importCard() string {
	imports := map[string]map[string]string{}
	for _, m := range c.Units {
		for _, f := range m.Files {
			if !f.production() {
				continue
			}
			for _, imp := range f.Imports {
				if imports[imp] == nil {
					imports[imp] = map[string]string{}
				}
				if imports[imp][m.ID] == "" {
					imports[imp][m.ID] = f.Path
				}
			}
		}
	}
	var keys []string
	for k, refs := range imports {
		if len(refs) > 1 {
			keys = append(keys, k)
		}
	}
	if len(keys) == 0 {
		return ""
	}
	slices.Sort(keys)
	slices.SortStableFunc(keys, func(a, b string) int { return len(imports[b]) - len(imports[a]) })
	sources := map[string]bool{}
	var b strings.Builder
	fmt.Fprintf(&b, "## 共享依赖\n\n本次在当前生产 Go 文件中找到 %d 个跨分组使用的导入路径。以下按涉及的分组数量排序，最多列出十二项，每项展示两个分组各一处直接证据。分组来自目录和文件清单，不能由此推断它们属于不同的可部署服务。\n\n", len(keys))
	for _, key := range keys[:min(len(keys), 12)] {
		refs := imports[key]
		ids := slices.Sorted(maps.Keys(refs))
		a, z := refs[ids[0]], refs[ids[1]]
		sources[a], sources[z] = true, true
		fmt.Fprintf(&b, "- %s · %d 组 · %s、%s\n", literal(key), len(ids), link(a, 0), link(z, 0))
	}
	b.WriteString("\n## 变更影响\n\n[本节为通用指导/总结性内容] 升级前先区分标准库、仓库内部包和外部模块，再查依赖清单确认实际版本。这里统计的是直接导入声明，未推断传递依赖、构建标签或具体运行分支。\n")
	fm, _ := yaml.Marshal(map[string]any{"name": "共享依赖", "kind": "dependency_management", "category": "dependency_management", "scope": []string{"**"}, "basis": "Go 导入声明", "status": model.StatusPending, "source_files": slices.Sorted(maps.Keys(sources))})
	return "---\n" + string(fm) + "---\n\n" + b.String()
}
