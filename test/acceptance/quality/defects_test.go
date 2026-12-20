// defects_test 刻画独立验收复现的检索缺陷：当前行为不符合预期，修复后本测试会失败并提示更新报告。
package qualityaccept

import (
	"strings"
	"testing"
)

// TestCharacterize_SmallCorpusIDF 两篇文档时查询词 IDF 为 0，BM25 原始分为 0，检索整体 blocked。
func TestCharacterize_SmallCorpusIDF(t *testing.T) {
	env := newProject(t, map[string]string{
		"a.go": "package main\nfunc Alpha() {}\n",
		"b.go": "package main\nfunc Beta() {}\n",
	})
	resp := ask(t, env.store, "Alpha", false)
	if len(resp.Knowledge) > 0 {
		t.Fatalf("缺陷可能已修复：2 篇文档中 Alpha 已能命中，请更新 docs/verification/quality.md")
	}
	t.Logf("缺陷复现：2 篇文档中查询 Alpha 返回 blocked/%s，知识库仅 2 篇时 IDF 归零导致过滤", resp.Gaps.Reason)
}

// TestCharacterize_SingleDocCorpus 单文档库任何查询都返回 not_found。
func TestCharacterize_SingleDocCorpus(t *testing.T) {
	env := newProject(t, map[string]string{
		"only.go": "package main\n// Only 唯一函数。\nfunc Only() {}\n",
	})
	resp := ask(t, env.store, "Only", false)
	if len(resp.Knowledge) > 0 {
		t.Fatalf("缺陷可能已修复：单文档库已能命中，请更新 docs/verification/quality.md")
	}
	t.Logf("缺陷复现：单文档库查询 Only 返回 blocked/%s", resp.Gaps.Reason)
}

// TestCharacterize_NaturalLanguageBigramAND 自然语言问题因跨词二元组参与 AND 而召回失败。
func TestCharacterize_NaturalLanguageBigramAND(t *testing.T) {
	env := newProject(t, merge(fillerDocs(8), sampleRepo()))
	resp := ask(t, env.store, "配置在哪里定义", false)
	for _, p := range pathsOf(resp) {
		if p == "config/config.go" {
			t.Fatalf("缺陷可能已修复：自然语言问题已命中 config/config.go，请更新 docs/verification/quality.md")
		}
	}
	if resp.Gaps.Status != "blocked" || !strings.Contains(strings.Join(resp.Task.Keywords, " "), "置在") {
		t.Fatalf("现象变化：gaps=%s keywords=%v，请人工复核并更新报告", resp.Gaps.Status, resp.Task.Keywords)
	}
	t.Logf("缺陷复现：自然语言问题未命中，keywords=%v，跨词二元组参与 AND 导致", resp.Task.Keywords)
}

