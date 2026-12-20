package qualityaccept

import (
	"encoding/json"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
)

type realReport struct {
	reportDoc
	Suite    string                        `json:"suite"`
	Five     map[string]float64            `json:"five_or_more"`
	Groups   map[string]map[string]float64 `json:"per_kind"`
	Negative []struct {
		ID, Project, Scope, Query, Reason string
		Returned                          []string `json:"returned_paths"`
		Blocked                           bool
	} `json:"negative_controls"`
	Chains []struct {
		ID, Project string
		Nodes       []string
		Matched     bool
		Extra       int   `json:"extra_targets"`
		Shortcut    bool  `json:"false_shortcut"`
		Lines       []int `json:"call_lines"`
	}
}

type realLabel struct {
	ID, Kind, Scope, Query string
	Evidence               []string
}

type realAnswers struct {
	Questions map[string]realLabel
	Chains    map[string][]string
}

func readAuditJSON(t *testing.T, subdir, name string, v any) {
	t.Helper()
	b, err := os.ReadFile(filepath.Join("../../retrieval", subdir, name+".json"))
	if err != nil {
		t.Fatal(err)
	}
	if err := json.Unmarshal(b, v); err != nil {
		t.Fatal(name, err)
	}
}

func readRealAnswers(t *testing.T, projects []string) realAnswers {
	a := realAnswers{map[string]realLabel{}, map[string][]string{}}
	for _, project := range projects {
		var labels struct {
			Questions []realLabel
			Chains    []struct {
				ID    string
				Nodes []string
			}
		}
		readAuditJSON(t, "real", project, &labels)
		for _, q := range labels.Questions {
			a.Questions[project+"/"+q.ID] = q
		}
		for _, c := range labels.Chains {
			a.Chains[project+"/"+c.ID] = c.Nodes
		}
	}
	return a
}

func verifyQuestion(t *testing.T, q reportQuestion, src realLabel) {
	t.Helper()
	var expected, hits []string
	for _, e := range src.Evidence {
		p, _, _ := strings.Cut(e, "#")
		expected = append(expected, p)
	}
	if len(expected) == 0 || !slices.Equal(expected, q.Expected) || src.Query != q.Query || src.Scope != q.Scope || src.Kind != q.Category {
		t.Fatalf("%s 标注或问题有变化", q.ID)
	}
	if len(q.Returned) > 5 || len(setOf(q.Returned)) != len(q.Returned) {
		t.Fatalf("%s 重复或越过前五位", q.ID)
	}
	first := 0
	for i, p := range q.Returned {
		if q.Scope != "" && !strings.HasPrefix(p, strings.TrimPrefix(q.Scope, "path:")+"/") {
			t.Errorf("%s 超出范围 %s", q.ID, p)
		}
		if slices.Contains(expected, p) {
			if first == 0 {
				first = i + 1
			}
			hits = append(hits, p)
		}
	}
	m := recompute([]reportQuestion{q})
	if first != q.Rank || !slices.Equal(hits, q.Relevant) || !approx(q.P5, m["precision_at_5"]) || !approx(q.PK, m["precision_at_k"]) ||
		!approx(q.Recall, m["recall_at_5"]) || !approx(q.RR, m["mrr"]) {
		t.Errorf("%s 的逐题结果有误", q.ID)
	}
}

func checkAggregation(t *testing.T, name string, qs []reportQuestion, metrics map[string]float64) {
	t.Helper()
	if len(qs) == 0 || name != "aggregate" && int(metrics["count"]) != len(qs) {
		t.Fatalf("%s 题数不符", name)
	}
	for k, want := range recompute(qs) {
		if got, ok := metrics[k]; !ok || !approx(got, want) {
			t.Errorf("%s %s=%f，独立复算为 %f", name, k, got, want)
		}
	}
}

func auditPositives(t *testing.T, doc realReport, a realAnswers) {
	t.Helper()
	groups := map[string][]reportQuestion{}
	perProject := map[string][]reportQuestion{}
	var wide []reportQuestion
	for _, q := range doc.PerQuestion {
		key := q.Project + "/" + q.ID
		verifyQuestion(t, q, a.Questions[key])
		delete(a.Questions, key)
		groups[q.Category] = append(groups[q.Category], q)
		perProject[q.Project] = append(perProject[q.Project], q)
		if len(q.Expected) >= 5 {
			wide = append(wide, q)
		}
	}
	checkAggregation(t, "aggregate", doc.PerQuestion, doc.Aggregate)
	checkAggregation(t, "five_or_more", wide, doc.Five)
	if len(groups) != len(doc.Groups) || len(perProject) != len(doc.PerProject) {
		t.Fatal("存在未知分组")
	}
	for kind, qs := range groups {
		checkAggregation(t, kind, qs, doc.Groups[kind])
	}
	for proj, qs := range perProject {
		checkAggregation(t, proj, qs, doc.PerProject[proj])
	}
}

// 直接从冻结题集和返回明细核对报告，不复用评测包的计分、分组或拒答判定函数。
func TestAuditRealSuites(t *testing.T) {
	for suite, projects := range map[string][]string{"real": {"uuid", "oauth2", "sdk", "wiki"}, "holdout": {"sys"}} {
		t.Run(suite, func(t *testing.T) {
			var doc realReport
			readAuditJSON(t, "out", suite, &doc)
			if suite != doc.Suite {
				t.Fatal("报告名称不符")
			}
			a := readRealAnswers(t, projects)
			auditPositives(t, doc, a)
			for _, q := range doc.Negative {
				key := q.Project + "/" + q.ID
				want := a.Questions[key]
				if want.Kind != "reject" || want.Query != q.Query || want.Scope != q.Scope || !q.Blocked || q.Reason != "not_found" || len(q.Returned) > 0 {
					t.Error(key, "无效拒答")
				}
				delete(a.Questions, key)
			}
			for _, c := range doc.Chains {
				key := c.Project + "/" + c.ID
				if !slices.Equal(a.Chains[key], c.Nodes) || !c.Matched || c.Shortcut || c.Extra != 0 || len(c.Lines)+1 != len(c.Nodes) || len(c.Lines) == 0 || slices.Min(c.Lines) <= 0 {
					t.Error(key, "缺失调用证据或出现额外目标")
				}
				delete(a.Chains, key)
			}
			if len(a.Questions)+len(a.Chains) != 0 {
				t.Fatalf("报告漏掉 %d 道题和 %d 条链", len(a.Questions), len(a.Chains))
			}
		})
	}
}
