package retrieval

import (
	"testing"

	"repo-wiki/internal/model"
)

func items(scores ...float64) []model.SearchItem {
	out := make([]model.SearchItem, len(scores))
	for i, s := range scores {
		out[i] = model.SearchItem{Kind: "file", Path: "a.go", Score: s}
	}
	return out
}

func TestConfidenceOfRules(t *testing.T) {
	cases := []struct {
		name  string
		items []model.SearchItem
		want  model.Confidence
	}{
		{"空结果", nil, model.ConfidenceLow},
		{"全低于阈值", items(0.2, 0.1), model.ConfidenceLow},
		{"高分散top", items(0.9, 0.4), model.ConfidenceHigh},
		{"单条高分", items(0.85), model.ConfidenceHigh},
		{"多条高分并列", items(0.9, 0.85), model.ConfidenceMedium},
		{"中等分", items(0.45, 0.2), model.ConfidenceMedium},
		{"高但未拉开", items(0.7, 0.65), model.ConfidenceMedium},
	}
	for _, c := range cases {
		if got := ConfidenceOf(c.items); got != c.want {
			t.Errorf("%s: got %s want %s", c.name, got, c.want)
		}
	}
}

func TestIsLowConfidence(t *testing.T) {
	if !IsLowConfidence(nil) || !IsLowConfidence(items(0.1)) {
		t.Fatal("空或全低分应为低置信度")
	}
	if IsLowConfidence(items(0.8)) {
		t.Fatal("高分不应为低置信度")
	}
}

func TestItemConfidenceMatchesThresholds(t *testing.T) {
	if itemConfidence(highThreshold) != model.ConfidenceHigh {
		t.Fatal("达到 high 阈值应为 high")
	}
	if itemConfidence(mediumThreshold) != model.ConfidenceMedium {
		t.Fatal("达到 medium 阈值应为 medium")
	}
	if itemConfidence(mediumThreshold-0.01) != model.ConfidenceLow {
		t.Fatal("低于 medium 阈值应为 low")
	}
}
