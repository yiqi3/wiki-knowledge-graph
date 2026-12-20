package quality

import (
	"context"
	engine "repo-wiki/internal/context"
	"strings"
	"testing"
)

func TestConditionsOutsideEncoding(t *testing.T) {
	e, err := OpenProjectFiles(t.TempDir(), "policy", map[string]string{
		"gate/auth.go":  "package gate\nfunc DisallowUnknownTokens(){}",
		"gate/input.go": "package gate\nfunc Log(){ /* missing required token */ }",
		"gate/noise.go": "package gate\nvar requiredToken int\n" + strings.Repeat("// unrelated\n", 24) + "var missing bool",
		"api/send.go":   "package api\nfunc Send(){}",
		"api/queue.go":  "package api\ntype Queue struct{}\nfunc (Queue) Send(){}",
	})
	if err != nil {
		t.Fatal(err)
	}
	defer e.Close()
	for q, want := range map[string]string{
		"How does Gate reject unknown tokens?":    "gate/auth.go",
		"Gate 缺少必填令牌会报什么错误？":                      "gate/input.go",
		"How does Billing reject unknown tokens?": "",
		"How does Gate reject unknown keys?":      "",
		"Send 在哪些包定义了同名入口？":                       "api/send.go",
	} {
		r, err := e.Ask(q, false)
		if err != nil {
			t.Fatal(err)
		}
		if want == "" && len(r.Knowledge) > 0 || want != "" && (len(r.Knowledge) != 1 || r.Knowledge[0].Path != want) {
			t.Errorf("%s: %+v", q, r.Knowledge)
		}
	}
	r, err := engine.New(e.Store, engine.DefaultOptions()).Build(context.Background(), engine.Request{Query: "How does Gate reject unknown tokens?", Scope: "api"})
	if err != nil || len(r.Knowledge) != 0 {
		t.Fatal("范围外命中", err, r.Knowledge)
	}
}
