package retrieval

import "testing"

func TestDefaultWeights(t *testing.T) {
	w := DefaultWeights()
	if w.Body <= 0 || w.Exact <= 0 || w.Title <= 0 || w.Authority <= 0 {
		t.Fatalf("默认权重应全部为正: %+v", w)
	}
	sum := w.Exact + w.Title + w.Body + w.Relation + w.Authority + w.Freshness
	if sum <= 0 || sum > 1.5 {
		t.Fatalf("默认权重和应接近 1: %.3f", sum)
	}
	if got := activeWeights(Weights{}); got != DefaultWeights() {
		t.Fatalf("全零权重应回落默认值: %+v", got)
	}
	if got := activeWeights(Weights{Body: -1, Exact: -1}); got != DefaultWeights() {
		t.Fatalf("负权重应视为 0 并回落默认值: %+v", got)
	}
}

func TestKindAndPathFactors(t *testing.T) {
	if canonicalKind("SOURCE") != kindFile || canonicalKind("weird") != kindFile {
		t.Fatal("source 与未知 kind 应归为 file")
	}
	if canonicalKind(" Config ") != kindConfig {
		t.Fatal("kind 应大小写不敏感并去空白")
	}
	if pathFactor("config_change", "config/app.yaml") <= 1 {
		t.Fatal("config_change 应提升配置文件路径")
	}
	if pathFactor("architecture_analysis", "docs/modules/_module.yaml") <= 1 {
		t.Fatal("architecture_analysis 应提升模块元数据路径")
	}
	if pathFactor("bug_fix", "internal/a_test.go") <= 1 {
		t.Fatal("bug_fix 应略提升测试路径")
	}
	if kindFactor("unknown_task", kindCard) != 1 {
		t.Fatal("未知任务类型应均权")
	}
}
