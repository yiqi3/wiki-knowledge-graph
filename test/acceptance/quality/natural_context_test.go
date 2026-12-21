package qualityaccept

import (
	"slices"
	"testing"
)

func TestNaturalContextImprovements(t *testing.T) {
	env := newProject(t, map[string]string{
		"worker/normalize.go":            "package worker\nfunc normalize(){}\n",
		"worker/run.go":                  "package worker\nfunc Run(){ normalize() }\n",
		"internal/mcp/project_tool.go":   "package mcp\nfunc scanInto(){}\n",
		"internal/mcp/index_tool.go":     "package mcp\nfunc handleIndex(){ scanInto() }\n",
		"internal/mcp/other_tools.go":    "package mcp\n// other_tools 实现 kb_graph 与 kb_maintenance。\nfunc handleGraph(){}\n",
		"internal/config/config.go":      "package config\ntype ScanConfig struct { ExtraIgnoreDirs []string `yaml:\"extra_ignore_dirs\"` }\n",
		"internal/web/api.go":            "package web\nfunc scan(){ opts := ScanConfig{ExtraIgnoreDirs: []string{}}; _ = opts }\n",
		"test/retrieval/out/report.json": `{"query":"scanInto 如何同步索引？"}` + "\n",
	})
	for _, tc := range []struct {
		query string
		want  []string
	}{
		{"scanInto 如何同步索引？", []string{"internal/mcp/project_tool.go"}},
		{"kb_graph 的 handleGraph 在哪里实现？", []string{"internal/mcp/other_tools.go"}},
		{"Who calls normalize?", []string{"worker/run.go"}},
		{"配置项 extra_ignore_dirs 在哪里读取和使用？", []string{"internal/config/config.go", "internal/web/api.go"}},
	} {
		got := pathsOf(ask(t, env.store, tc.query, false))
		slices.Sort(got)
		if !slices.Equal(got, tc.want) {
			t.Errorf("%s 命中 %v，期望 %v", tc.query, got, tc.want)
		}
	}
	resp := ask(t, env.store, "Who calls normalize?", true)
	if !slices.Equal(resp.Task.RelatedSymbols, []string{"normalize"}) {
		t.Fatalf("英文调用方问句应记录相关符号: %v", resp.Task.RelatedSymbols)
	}
	found := false
	for _, item := range resp.Relations.Items {
		if item.Type == "calls" && item.From == "symbol:worker/run.go:Run:2" {
			found = true
		}
	}
	if !found {
		t.Fatalf("英文调用方问句应返回调用关系: %+v", resp.Relations.Items)
	}
}
