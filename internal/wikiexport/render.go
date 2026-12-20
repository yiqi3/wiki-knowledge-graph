package wikiexport

import (
	"encoding/json"
	"errors"
	"fmt"
	"maps"
	"slices"
	"strings"
	"unicode/utf8"

	"go.yaml.in/yaml/v3"
)

const home = "knowledge/zh/"
const pages = "zh/content/"

type Module struct {
	ID       string   `json:"id" yaml:"module_path"`
	Title    string   `json:"title" yaml:"title"`
	Dir      string   `json:"dir_name" yaml:"dir_name"`
	Scope    []string `json:"scope" yaml:"scope,flow"`
	Sources  []string `json:"source_files" yaml:"source_files,flow"`
	Children []string `json:"children" yaml:"children,flow"`
	Depends  []string `json:"depends_on" yaml:"depends_on,flow"`
	Page     string   `json:"page,omitempty" yaml:"page,omitempty"`
}

// 每个模块在总索引中占一行，模块目录内仍保留便于手工核对的展开格式。
type moduleIndex map[string]Module

func (index moduleIndex) MarshalYAML() (any, error) {
	var node yaml.Node
	if err := node.Encode(map[string]Module(index)); err != nil {
		return nil, err
	}
	if len(index) > 380 {
		node.Style = yaml.FlowStyle
	} else {
		for i := 1; i < len(node.Content); i += 2 {
			node.Content[i].Style = yaml.FlowStyle
		}
	}
	return &node, nil
}

type Result struct {
	Checked      int      `json:"ai_reviewed,omitempty"`
	Revised      int      `json:"ai_revised,omitempty"`
	ReusedChecks int      `json:"ai_review_reused,omitempty"`
	MissedChecks int      `json:"ai_review_unavailable,omitempty"`
	Summarized   int      `json:"ai_overview_modules,omitempty"`
	Articles     int      `json:"ai_articles,omitempty"`
	Files        int      `json:"files"`
	Modules      int      `json:"modules"`
	Pages        int      `json:"pages"`
	Cards        int      `json:"cards"`
	Written      int      `json:"written"`
	Unchanged    int      `json:"unchanged"`
	Archived     int      `json:"archived"`
	Generated    int      `json:"ai_generated"`
	Cached       int      `json:"ai_reused"`
	Failed       int      `json:"ai_unavailable"`
	Skipped      []string `json:"insufficient_page_sources,omitempty"`
	Plan         []Module `json:"plan,omitempty"`
}

func outline(units []*unit) Result {
	r := Result{Modules: len(units)}
	for _, m := range units {
		p := Module{ID: m.ID, Title: m.Title, Dir: m.ID, Scope: m.paths(), Sources: m.paths(), Depends: m.Dependencies}
		r.Files += len(m.Files)
		r.Cards += len(cardKinds)
		if len(m.Files) >= 3 {
			p.Page = pages + "核心功能模块/" + m.ID + ".md"
			r.Pages++
		} else {
			r.Skipped = append(r.Skipped, m.Title)
		}
		r.Plan = append(r.Plan, p)
	}
	if r.Files >= 3 && len(units) > 1 {
		r.Pages++
	}
	return r
}

type bundle map[string][]byte

func (c *catalog) render(r *Result, drafts map[string]Draft) (bundle, error) {
	out := bundle{}
	graph, err := json.Marshal(c.Graph)
	if err != nil {
		return nil, err
	}
	out["graph.json"] = graph
	var b strings.Builder
	b.WriteString("# 项目知识导航\n\n" + c.Whole.stats() + "\n\n独立页面至少引用三个不同文件。证据较少的目录只提供卡片。全部内容待验证，原始静态关系见 [graph.json](graph.json)。\n\n")
	root := Module{Title: "项目", Scope: []string{"."}}
	if r.Files >= 3 && len(c.Units) > 1 {
		root.Page = pages + "项目概述/overview.md"
		out[root.Page] = []byte(c.Whole.page(drafts[c.Whole.ID].Text))
		fmt.Fprintf(&b, "[项目概述](%s)\n\n", root.Page)
	}
	if topic := c.importCard(); topic != "" {
		out[home+"依赖管理.md"] = []byte(topic)
		r.Cards++
		b.WriteString("[跨模块依赖管理](" + home + "依赖管理.md)\n\n")
	}
	meta := moduleIndex{}
	for i, m := range c.Units {
		p := r.Plan[i]
		root.Children = append(root.Children, p.ID)
		meta[p.ID] = p
		if err := out.module(&b, m, p, drafts[m.ID].Text); err != nil {
			return nil, err
		}
	}
	meta[""] = root
	data, err := yaml.Marshal(map[string]any{"schema_version": 1, "locale": "zh-CN", "nodes_managed": true, "modules": meta})
	if err != nil {
		return nil, err
	}
	out[home+"_index.yaml"] = data
	nav := b.String()
	if len(c.Units) > 380 {
		rows := strings.Split(nav, "\n- ")
		stride := (len(rows) + 379) / 380
		var compressed strings.Builder
		for i, row := range rows {
			if i > 0 {
				if (i-1)%stride == 0 {
					compressed.WriteString("\n- ")
				} else {
					compressed.WriteString(" · ")
				}
			}
			compressed.WriteString(row)
		}
		nav = compressed.String()
	}
	out["README.md"] = []byte(nav)
	r.Plan = nil
	return out, out.validate()
}

func (out bundle) module(b *strings.Builder, m *unit, p Module, draft string) error {
	dir := home + p.Dir + "/"
	data, err := yaml.Marshal(struct {
		Version int `yaml:"schema_version"`
		Module  `yaml:",inline"`
	}{1, p})
	if err != nil {
		return err
	}
	out[dir+"_module.yaml"] = data
	fmt.Fprintf(b, "- %s（%d 个文件）", literal(p.Title), len(p.Sources))
	if p.Page != "" {
		out[p.Page] = []byte(m.page(draft))
		fmt.Fprintf(b, " · [Wiki](%s)", p.Page)
	}
	for name, body := range m.cards(draft) {
		out[dir+name+".md"] = []byte(body)
	}
	for _, name := range cardKinds {
		fmt.Fprintf(b, " · [%s](%s%s.md)", name, dir, name)
	}
	b.WriteString("\n")
	return nil
}

// 未达到最低证据要求时拒绝发布，不能靠复制引用凑足数量。
func (out bundle) validate() error {
	for _, name := range slices.Sorted(maps.Keys(out)) {
		if !strings.HasSuffix(name, ".md") || name == "README.md" {
			continue
		}
		body := string(out[name])
		if strings.HasPrefix(name, pages) {
			if utf8.RuneCountInString(body) < 800 || strings.Count(body, "](file://") < 3 || !strings.Contains(body, "\x60\x60\x60mermaid") || strings.Count(body, "\n## ") < 8 {
				return fmt.Errorf("页面质量检查失败：%s", name)
			}
		} else {
			_, text, ok := strings.Cut(body, "\n---\n")
			if !ok || utf8.RuneCountInString(text) < 200 || !strings.Contains(body, "source_files:") {
				return errors.New("卡片缺少正文或来源")
			}
		}
	}
	return nil
}
