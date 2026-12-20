package quality

import (
	"testing"
	"time"
)

var zeroTime = time.Unix(0, 0).UTC()

func TestScoreClassification(t *testing.T) {
	results := []CaseResult{
		{Expected: Unsupported, Predicted: Unsupported, Correct: true},
		{Expected: Unsupported, Predicted: Supported, Correct: false},
		{Expected: Supported, Predicted: Unsupported, Correct: false},
		{Expected: Supported, Predicted: Supported, Correct: true},
	}
	m := Score(results)
	if m.Total != 4 || m.Correct != 2 || m.TruePositives != 1 || m.FalseNegatives != 1 || m.FalsePositives != 1 || m.TrueNegatives != 1 {
		t.Fatalf("分类计数异常: %+v", m)
	}
	if m.Accuracy != 0.5 || m.Precision != 0.5 || m.Recall != 0.5 || m.F1 != 0.5 {
		t.Fatalf("指标计算异常: %+v", m)
	}
	empty := Score(nil)
	if empty.Total != 0 || empty.Precision != 0 || empty.Accuracy != 0 {
		t.Fatalf("空结果应返回零值: %+v", empty)
	}
}

func TestReportBucketsAllCategories(t *testing.T) {
	cases := []Case{
		{ID: "a", Category: "用途", Claim: "用于处理文本。", Section: 1, Evidence: []Evidence{{ID: 1, Code: "func Run(){}"}}, Expected: Supported, Rationale: "用途"},
		{ID: "b", Category: "边界条件", Claim: "为空时返回错误。", Section: 3, Evidence: []Evidence{{ID: 1, Code: "func Run(){}"}}, Expected: Unsupported, Rationale: "无空检查"},
	}
	report, err := Run(cases, zeroTime)
	if err != nil {
		t.Fatal(err)
	}
	if len(report.PerCategory) != 2 || report.PerCategory["用途"].Accuracy != 1 || report.PerCategory["边界条件"].Accuracy != 1 {
		t.Fatalf("分类汇总异常: %+v", report.PerCategory)
	}
	if len(report.Notes) == 0 || report.Thresholds["accuracy"] != 0.95 || report.GeneratedAt == "" {
		t.Fatalf("报告元数据缺失: %+v", report)
	}
}
