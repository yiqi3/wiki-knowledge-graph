// report_test 自检已生成的 out/report.json：独立重算聚合值并核对明细约束。
package quality

import (
	"encoding/json"
	"math"
	"os"
	"path/filepath"
	"testing"
)

func TestReportMatchesPerQuestion(t *testing.T) {
	data, err := os.ReadFile(filepath.Join("..", "out", "report.json"))
	if err != nil {
		t.Fatalf("读取报告失败（先运行 go run ./test/retrieval/cmd/eval）: %v", err)
	}
	var report Report
	if err := json.Unmarshal(data, &report); err != nil {
		t.Fatalf("报告 JSON 无法解析: %v", err)
	}
	if len(report.PerQuestion) == 0 {
		t.Fatal("报告没有 per_question 明细")
	}
	seen := map[string]bool{}
	for _, q := range report.PerQuestion {
		key := q.Project + "/" + q.ID
		if seen[key] {
			t.Errorf("题号重复: %s", key)
		}
		seen[key] = true
		if len(q.ExpectedPaths) == 0 {
			t.Errorf("题目 %s 没有标注答案", key)
		}
		if len(q.ReturnedPaths) > 5 {
			t.Errorf("题目 %s 返回 %d 条，超过 top5", key, len(q.ReturnedPaths))
		}
		expected := toSet(q.ExpectedPaths)
		for _, p := range q.RelevantPaths {
			if !expected[p] {
				t.Errorf("题目 %s 的相关结果 %q 不在 expected_paths 中", key, p)
			}
		}
	}
	want := Aggregate(report.PerQuestion)
	for _, k := range MetricKeys {
		if diff := math.Abs(report.Aggregate[k] - want[k]); diff > 1e-9 {
			t.Errorf("聚合值 %s 与逐题重算不一致: 报告=%.9f 重算=%.9f", k, report.Aggregate[k], want[k])
		}
	}
	if report.StructureRelation.TotalExpected != len(report.StructureRelation.Details) {
		t.Errorf("结构关系标注数与明细数不一致")
	}
	if report.StructureRelation.NonStaticConfirmedViolations != 0 {
		t.Errorf("存在非静态证据却标 confirmed 的调用边: %d", report.StructureRelation.NonStaticConfirmedViolations)
	}
	if report.Incremental.Total == 0 || report.Incremental.Passed != report.Incremental.Total {
		t.Errorf("增量检查未全部通过: %+v", report.Incremental.Checks)
	}
	for _, d := range report.KnownDefects {
		if !d.Reproduced {
			t.Logf("已知缺陷未复现（可能已修复，需更新文档与报告）: %s %s", d.ID, d.Observed)
		}
	}
}
