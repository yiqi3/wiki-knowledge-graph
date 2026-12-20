package retrieval

import (
	"math"
	"testing"

	"repo-wiki/internal/model"
)

func TestRankOrderAndFilter(t *testing.T) {
	hits := []model.DocHit{
		{Key: "k1", Kind: "file", Path: "a.go", Title: "A", Score: 0.5},
		{Key: "k2", Kind: "config", Path: "config.yaml", Title: "配置", Score: 9},
		{Key: "k3", Kind: "card", Path: "wiki/card.md", Title: "卡片", Score: 2},
	}
	out := Rank(hits, model.TaskConfigChange, 0.15, 10)
	if len(out) != 3 {
		t.Fatalf("应返回 3 条，实际 %d", len(out))
	}
	if out[0].Path != "config.yaml" {
		t.Fatalf("配置任务应把配置项排第一，实际 %s (%.3f)", out[0].Path, out[0].Score)
	}
	if out[0].Kind != "config" {
		t.Fatalf("配置 kind 应归一为 config，实际 %q", out[0].Kind)
	}
	for i := 1; i < len(out); i++ {
		if out[i-1].Score < out[i].Score {
			t.Fatalf("结果必须按分数降序: %v", out)
		}
	}
	for _, it := range out {
		if it.Score < 0 || it.Score > 1 {
			t.Fatalf("相关度必须在 0~1: %.3f", it.Score)
		}
		if it.Why == "" {
			t.Fatalf("每条必须填写中文命中原因: %+v", it)
		}
		if it.Confidence != model.ConfidenceHigh && it.Confidence != model.ConfidenceMedium && it.Confidence != model.ConfidenceLow {
			t.Fatalf("置信度三态非法: %q", it.Confidence)
		}
	}
}

func TestRankTaskWeightsDiffer(t *testing.T) {
	hits := []model.DocHit{
		{Key: "symbol", Kind: "symbol", Path: "internal/auth/login.go", Title: "Login", Score: 3},
		{Key: "card", Kind: "card", Path: "wiki/knowledge/auth.md", Title: "认证", Score: 3},
		{Key: "page", Kind: "page", Path: "wiki/architecture/overview.md", Title: "概览", Score: 3},
	}
	bug := Rank(hits, model.TaskBugFix, 0, 10)
	if bug[0].Kind != "symbol" {
		t.Fatalf("bug_fix 应优先代码符号，实际 %s", bug[0].Kind)
	}
	explain := Rank(hits, model.TaskCodeExplain, 0, 10)
	if explain[0].Kind != "card" {
		t.Fatalf("code_explain 应优先知识/记忆，实际 %s", explain[0].Kind)
	}
	archHits := []model.DocHit{
		{Key: "file", Kind: "file", Path: "internal/main.go", Title: "main", Score: 3},
		{Key: "page", Kind: "page", Path: "wiki/architecture/overview.md", Title: "架构", Score: 3},
	}
	if arch := Rank(archHits, model.TaskArchitecture, 0, 10); arch[0].Kind != "page" {
		t.Fatalf("architecture_analysis 应优先架构页面，实际 %s", arch[0].Kind)
	}
	plain := Rank(hits, model.TaskAuto, 0, 10)
	// 默认任务均权：同分同标题的卡片与页面应并列同分，不偏向任一 kind。
	var cardScore, pageScore float64
	for _, it := range plain {
		switch it.Kind {
		case "card":
			cardScore = it.Score
		case "page":
			pageScore = it.Score
		}
	}
	if math.Abs(cardScore-pageScore) > 1e-9 {
		t.Fatalf("默认任务应对 card/page 均权，实际 card=%.4f page=%.4f", cardScore, pageScore)
	}
}

func TestRankFiltersLowAndMergesAndCaps(t *testing.T) {
	if got := Rank(nil, model.TaskAuto, 0.15, 5); len(got) != 0 || !IsLowConfidence(got) {
		t.Fatalf("空输入应返回空且低置信度: %v", got)
	}
	if got := Rank([]model.DocHit{{Key: "k", Kind: "file", Path: "a.go", Score: 1}}, model.TaskAuto, 0.15, 0); len(got) != 0 {
		t.Fatalf("maxItems<=0 应返回空: %v", got)
	}
	low := Rank([]model.DocHit{{Key: "k", Kind: "file", Path: "a.go", Score: 0.01}}, model.TaskAuto, 0.5, 5)
	if len(low) != 0 {
		t.Fatalf("低于 minScore 应丢弃: %+v", low)
	}
	merged := Rank([]model.DocHit{
		{Key: "a1", Kind: "file", Path: "a.go", Title: "旧标题", Score: 2},
		{Key: "a2", Kind: "file", Path: "a.go", Title: "新标题", Score: 8},
		{Key: "b", Kind: "file", Path: "b.go", Score: 1},
	}, model.TaskAuto, 0, 10)
	if len(merged) != 2 {
		t.Fatalf("相同 path 应合并，实际 %d 条", len(merged))
	}
	if merged[0].Path != "a.go" || merged[0].Title != "新标题" {
		t.Fatalf("合并应保留最高分那条: %+v", merged[0])
	}
	many := make([]model.DocHit, 0, 8)
	for i := 0; i < 8; i++ {
		many = append(many, model.DocHit{Key: string(rune('a' + i)), Kind: "file", Path: "p" + string(rune('a'+i)) + ".go", Score: float64(8 - i)})
	}
	capped := Rank(many, model.TaskAuto, 0, 3)
	if len(capped) != 3 {
		t.Fatalf("maxItems 应截断且不补齐，实际 %d", len(capped))
	}
	onlyTwo := Rank(many[:2], model.TaskAuto, 0, 5)
	if len(onlyTwo) != 2 {
		t.Fatalf("不足 maxItems 不应补齐，实际 %d", len(onlyTwo))
	}
	for _, it := range Rank([]model.DocHit{{Key: "neg", Kind: "file", Path: "c.go", Score: -5}}, model.TaskAuto, 0, 5) {
		if it.Path != "c.go" || it.Score <= 0 {
			t.Fatalf("负数分数应按绝对值换算正相关度: %+v", it)
		}
	}
}

func TestRankMonotonicAndUnknownKind(t *testing.T) {
	one := func(score float64, kind string) model.SearchItem {
		out := Rank([]model.DocHit{{Key: "k", Kind: kind, Path: "x/main.go", Title: "t", Score: score}}, model.TaskAuto, 0, 5)
		if len(out) != 1 {
			t.Fatalf("应返回 1 条")
		}
		return out[0]
	}
	a, b := one(1, "unknown_kind"), one(5, "unknown_kind")
	if !(a.Score < b.Score && b.Score <= 1) {
		t.Fatalf("相关度应随原始分单调递增且不超过 1: %.3f %.3f", a.Score, b.Score)
	}
	if a.Kind != "file" {
		t.Fatalf("未知 kind 应按 file 处理，实际 %q", a.Kind)
	}
}
