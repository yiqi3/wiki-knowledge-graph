package context

import "testing"

func TestCamelAlias(t *testing.T) {
	cases := map[string]string{
		"extra_ignore_dirs": "ExtraIgnoreDirs",
		"batch_size":        "BatchSize",
		"BatchSize":         "",
		"UPPER_CASE":        "",
		"extra__dirs":       "",
		"read":              "",
	}
	for in, want := range cases {
		if got := camelAlias(in); got != want {
			t.Errorf("camelAlias(%q)=%q，期望 %q", in, got, want)
		}
	}
}

func TestKeepMissingOnlyDropsToolPrefix(t *testing.T) {
	if got := keepMissing([]string{"kb_graph"}, []string{"handleGraph"}, "kb_graph 的 handleGraph 在哪里实现？"); len(got) != 0 {
		t.Fatalf("工具名前缀不应阻断 Go 符号: %v", got)
	}
	if got := keepMissing([]string{"kb_graph"}, []string{"handleGraph"}, "kb_graph 和 handleGraph 分别在哪里实现？"); len(got) != 1 {
		t.Fatalf("显式并列时必须保留缺失项: %v", got)
	}
	if got := keepMissing([]string{"MissingStore"}, []string{"ReadPayload"}, "MissingStore ReadPayload 的定义在哪？"); len(got) != 1 {
		t.Fatalf("未知 Go 名字不能因另一个命中被忽略: %v", got)
	}
	if got := keepMissing([]string{"foo_bar"}, []string{"ReadPayload"}, "foo_bar ReadPayload 的定义在哪？"); len(got) != 1 {
		t.Fatalf("普通下划线名字不是工具名: %v", got)
	}
}

func TestDropGenericTerms(t *testing.T) {
	if got := dropGenericTerms([]string{"go", "record"}); len(got) != 2 {
		t.Fatalf("全部为通用词时保留原词: %v", got)
	}
	if got := dropGenericTerms([]string{"Who", "calls", "normalize"}); len(got) != 1 || got[0] != "normalize" {
		t.Fatalf("英文问句只保留具体标识符: %v", got)
	}
}

func TestAsksCallerEnglish(t *testing.T) {
	for _, q := range []string{"Who calls NormalizeQuery?", "callers of NormalizeQuery", "NormalizeQuery called by Build"} {
		if !asksCaller.MatchString(q) {
			t.Errorf("未识别调用方问句: %q", q)
		}
	}
	for _, q := range []string{"NormalizeQuery 在哪里实现？", "Where is NormalizeQuery defined?"} {
		if asksCaller.MatchString(q) {
			t.Errorf("误判为调用方问句: %q", q)
		}
	}
}
