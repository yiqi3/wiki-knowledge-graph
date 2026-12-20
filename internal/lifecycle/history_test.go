package lifecycle

import (
	"context"
	"strings"
	"testing"

	task "repo-wiki/internal/context"
	"repo-wiki/internal/model"
)

func TestHistoryBySourceAndKnowledgeStatus(t *testing.T) {
	s := newStore(t)
	if err := s.UpsertFiles([]model.FileEntry{{Path: "auth.go"}}); err != nil {
		t.Fatal(err)
	}
	if err := s.UpsertDocs([]model.Doc{{Key: "file:auth.go", Kind: "file", Path: "auth.go", Title: "auth.go", Body: "authenticate", Tokens: []string{"authenticate"}}}); err != nil {
		t.Fatal(err)
	}
	in := WriteInput{DocKey: "card:auth", Kind: "card", Title: "认证决策", Body: "avoidreuse", Summary: "必须重新验证", Status: model.StatusVerified, SourceFiles: []string{"auth.go"}, Basis: "读取源码"}
	if _, err := WriteKnowledge(s, in, ""); err != nil {
		t.Fatal(err)
	}
	e := task.New(s, task.DefaultOptions())
	ask := func(q string, history bool) task.Response {
		r, err := e.Build(context.Background(), task.Request{Query: q, IncludeHistory: history, TokenBudget: 10})
		if err != nil {
			t.Fatal(err)
		}
		return r
	}
	r := ask("authenticate", true)
	if len(r.Knowledge) != 1 || len(r.History.Items) != 1 || r.History.Items[0].Summary != in.Summary || r.History.Items[0].Status != in.Status || r.Budget.Used != r.Knowledge[0].Tokens+r.History.Items[0].Tokens || r.Budget.Utilization != float64(r.Budget.Used)/1000 {
		t.Fatalf("缺少相关决策或计费有误 %+v", r)
	}
	if len(ask("authenticate", false).History.Items) != 0 {
		t.Fatal("未请求历史")
	}
	if _, err := MarkPossiblyStale(s, []string{in.DocKey}, "来源变更"); err != nil {
		t.Fatal(err)
	}
	r = ask("avoidreuse", true)
	if len(r.Knowledge) != 1 || r.Knowledge[0].KnowledgeStatus != model.StatusPossiblyStale || len(r.Gaps.Items) == 0 || r.Gaps.Items[0].Type != model.StatusPossiblyStale {
		t.Fatalf("未标记过期 %+v", r)
	}
	if err := Deprecate(s, in.DocKey, "已替换"); err != nil {
		t.Fatal(err)
	}
	if len(ask("authenticate", true).History.Items) != 0 || len(ask("avoidreuse", true).Knowledge) != 0 {
		t.Fatal("已失效知识仍在使用")
	}
	in.DocKey = "card:large"
	in.Summary = strings.Repeat("长", 2000)
	if _, err := WriteKnowledge(s, in, ""); err != nil {
		t.Fatal(err)
	}
	r = ask("authenticate", true)
	if len(r.History.Items) != 0 || !r.Budget.Truncated {
		t.Fatal("长决策必须整体省略")
	}
}
