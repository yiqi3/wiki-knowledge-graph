package wikiexport

import (
	"strings"
	"testing"

	"repo-wiki/internal/model"
)

func TestEvidenceReview(t *testing.T) {
	a := model.GraphNode{Name: "Start", Path: "entry.go", StartLine: 3}
	b := model.GraphNode{Name: "Save", Path: "out.go", StartLine: 9}
	m := unit{Files: []*source{{Test: true, Symbols: []model.GraphNode{{Name: "TestStart"}}}, {Symbols: []model.GraphNode{a, b}}}, Calls: []call{{a, b, 4}}}
	p := m.prompt()
	if p.Symbols[0] != "Start" {
		t.Fatal("生产定义未优先展示")
	}
	valid := "E1 核对写入失败时是否正确报告错误"
	for _, bad := range []string{"S1 缺少实际调用证据的描述", "E2 核实调用失败的行为", "E1 重试", valid + "\n" + valid, valid + "[链接](a)", valid + " E7", "E1 关注 Other 调用边界处理的问题", valid + "\x01"} {
		if p.Review(bad) {
			t.Fatal(bad)
		}
	}
	if !p.Review(valid) {
		t.Fatal(valid)
	}
	s := m.draftSection(valid)
	for _, want := range []string{"entry.go#L4", "out.go#L9", "待验证", "写入失败"} {
		if !strings.Contains(s, want) {
			t.Fatal(s)
		}
	}
}
