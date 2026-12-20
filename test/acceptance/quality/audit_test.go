// audit_test 独立审计实现者报告：从 per_question 明细重算聚合值，并核对标注路径真实存在。
package qualityaccept

import (
	"encoding/json"
	"math"
	"os"
	"path/filepath"
	"slices"
	"sort"
	"testing"
)

// reportDoc 只读取报告中的最小字段，不依赖实现者包内类型。
type reportDoc struct {
	Aggregate   map[string]float64            `json:"aggregate"`
	PerProject  map[string]map[string]float64 `json:"per_project"`
	PerQuestion []reportQuestion              `json:"per_question"`
}

type reportQuestion struct {
	Scope    string   `json:"scope"`
	Category string   `json:"category"`
	Recall   float64  `json:"recall_at_5"`
	P5       float64  `json:"precision_at_5"`
	PK       float64  `json:"precision_at_k"`
	RR       float64  `json:"mrr"`
	Project  string   `json:"project"`
	ID       string   `json:"id"`
	Query    string   `json:"query"`
	Expected []string `json:"expected_paths"`
	Returned []string `json:"returned_paths"`
	Relevant []string `json:"relevant_paths"`
	Rank     int      `json:"first_relevant_rank"`
}

// reportPath 相对本包目录解析：test/acceptance/quality → 仓库根 test/retrieval/out；可用环境变量覆盖。
const reportPath = "../../retrieval/out/report.json"

func resolvedReportPath() string {
	if p := os.Getenv("REPORT_PATH"); p != "" {
		return p
	}
	if _, err := os.Stat(reportPath); err == nil {
		return reportPath
	}
	if _, err := os.Stat(filepath.Join("..", "..", "..", "test", "retrieval", "out", "report.json")); err == nil {
		return filepath.Join("..", "..", "..", "test", "retrieval", "out", "report.json")
	}
	return reportPath
}

func loadReport(t *testing.T) reportDoc {
	t.Helper()
	path := resolvedReportPath()
	data, err := os.ReadFile(path)
	if err != nil {
		t.Fatalf("报告读取失败（%s）: %v", path, err)
	}
	var doc reportDoc
	if err := json.Unmarshal(data, &doc); err != nil {
		t.Fatalf("报告 JSON 无法解析: %v", err)
	}
	if len(doc.PerQuestion) == 0 {
		t.Fatalf("报告缺少 per_question 明细，无法独立复算")
	}
	return doc
}

func setOf(list []string) map[string]bool {
	m := make(map[string]bool, len(list))
	for _, s := range list {
		m[s] = true
	}
	return m
}

// recompute 独立按事先约定口径复算；返回结果与聚合值。
func recompute(qs []reportQuestion) map[string]float64 {
	var recall, precision5, precisionK, mrr, rMax float64
	slots := 0
	var returned, irrelevant int
	for _, q := range qs {
		rel := setOf(q.Expected)
		hits := 0
		first := 0
		for i, p := range q.Returned {
			if rel[p] {
				if first == 0 {
					first = i + 1
				}
				delete(rel, p)
				hits++
			}
		}
		returned += len(q.Returned)
		irrelevant += len(q.Returned) - hits
		if len(q.Expected) > 0 {
			recall += float64(hits) / float64(len(q.Expected))
			n := min(len(q.Expected), 5)
			slots += n
			rMax += float64(n) / float64(len(q.Expected))
		}
		precision5 += float64(hits) / 5.0
		if len(q.Returned) > 0 {
			precisionK += float64(hits) / float64(len(q.Returned))
		}
		if first > 0 {
			mrr += 1.0 / float64(first)
		}
	}
	n := float64(len(qs))
	irr := 0.0
	if returned > 0 {
		irr = float64(irrelevant) / float64(returned)
	}
	return map[string]float64{
		"recall_at_5_ceiling": rMax / n, "precision_at_5_ceiling": float64(slots) / (5 * n),
		"recall_at_5": recall / n, "precision_at_5": precision5 / n,
		"precision_at_k": precisionK / n, "mrr": mrr / n, "irrelevant_ratio": irr,
	}
}

func approx(a, b float64) bool { return math.Abs(a-b) < 1e-6 }

// TestAuditReportRecompute 对照实现者报告聚合值与独立重算值，不一致即失败。
func TestAuditReportRecompute(t *testing.T) {
	doc := loadReport(t)
	got := recompute(doc.PerQuestion)
	for k, want := range got {
		if v, ok := doc.Aggregate[k]; !ok || !approx(v, want) {
			t.Errorf("聚合值不一致 %s: 报告=%.6f 独立重算=%.6f", k, v, want)
		}
	}
	// 若报告声明 Precision@5 用实际返回数做分母，此处会暴露与固定分母 5 的差异。
	if v, ok := doc.Aggregate["precision_at_5"]; ok && !approx(v, got["precision_at_5"]) {
		t.Logf("提示：报告 precision_at_5=%.6f，独立固定分母 5 复算=%.6f（若报告声明用实际返回数，应在文档写明）", v, got["precision_at_5"])
	}
	t.Logf("独立重算聚合: %v", got)
}

// TestAuditAnnotationValidity 核对标注基本合法性：题号唯一、无空答案、返回条数不超 5。
func TestAuditAnnotationValidity(t *testing.T) {
	doc := loadReport(t)
	seen := make(map[string]bool)
	for _, q := range doc.PerQuestion {
		key := q.Project + "/" + q.ID
		if seen[key] {
			t.Errorf("题号重复: %s", key)
		}
		seen[key] = true
		if len(q.Expected) == 0 {
			t.Errorf("题目 %s 没有标注答案", key)
		}
		if len(q.Returned) > 5 {
			t.Errorf("题目 %s 返回 %d 条，超过 top5", key, len(q.Returned))
		}
		for _, p := range q.Relevant {
			if !setOf(q.Expected)[p] {
				t.Errorf("题目 %s 的相关结果 %q 不在 expected_paths 中", key, p)
			}
		}
	}
	projects := make(map[string]bool)
	for _, q := range doc.PerQuestion {
		projects[q.Project] = true
	}
	names := make([]string, 0, len(projects))
	for p := range projects {
		names = append(names, p)
	}
	sort.Strings(names)
	t.Logf("报告覆盖项目: %v，总题数=%d", names, len(doc.PerQuestion))
}

// 只信任独立题库和实际返回路径，防止报告缺题或命中明细自证。
func TestReportMatchesOriginalLabels(t *testing.T) {
	gold := map[string]reportQuestion{}
	for _, s := range loadQuestionSets(t) {
		for _, q := range s.Questions {
			gold[s.Project+"/"+q.ID] = reportQuestion{Query: q.Query, Expected: q.Expected}
		}
	}
	for _, r := range loadReport(t).PerQuestion {
		key := r.Project + "/" + r.ID
		q, ok := gold[key]
		if !ok || q.Query != r.Query || !slices.Equal(q.Expected, r.Expected) {
			t.Fatalf("%s 与题库不符", key)
		}
		delete(gold, key)
		hits := []string{}
		first := 0
		for i, p := range r.Returned {
			if slices.Contains(q.Expected, p) && !slices.Contains(hits, p) {
				hits = append(hits, p)
				if first == 0 {
					first = i + 1
				}
			}
		}
		if !slices.Equal(hits, r.Relevant) || r.Rank != first {
			t.Errorf("%s 命中明细错误", key)
		}
	}
	if len(gold) > 0 {
		t.Errorf("报告缺少 %d 题", len(gold))
	}
}
