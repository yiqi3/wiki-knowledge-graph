package quality

import (
	"encoding/json"
	"os"
	"path/filepath"
	"testing"
)

// 检查门槛本身，防止今后仅凭总体百分数放过损坏的对照或不完整的语料。
func TestRealReportGate(t *testing.T) {
	data, err := os.ReadFile(filepath.Join("..", "out", "holdout.json"))
	if err != nil {
		t.Fatal(err)
	}
	load := func() RealReport {
		t.Helper()
		var r RealReport
		if err := json.Unmarshal(data, &r); err != nil {
			t.Fatal(err)
		}
		return r
	}
	if err := load().Check(); err != nil {
		t.Fatal(err)
	}
	for reason, mutate := range map[string]func(*RealReport){
		"超出预算的空结果": func(r *RealReport) { r.Rejections[0].Reason = "budget_exhausted" },
		"错误目标":     func(r *RealReport) { r.Chains[0].Extra++ },
		"缺失中间步骤":   func(r *RealReport) { r.Chains[0].Lines = nil },
		"伪造直连":     func(r *RealReport) { r.Chains[0].Shortcut = true },
		"正文遗漏":     func(r *RealReport) { r.Projects[0].Docs-- },
		"题目缺失":     func(r *RealReport) { r.PerQuestion = r.PerQuestion[1:] },
		"重复路径":     func(r *RealReport) { q := &r.PerQuestion[0]; q.ReturnedPaths = []string{"a", "a"} },
		"全体固定分母不足": func(r *RealReport) { r.Aggregate["precision_at_5"] = 0.849 },
		"定位得分不足":   func(r *RealReport) { r.Groups["lookup"]["mrr"] = 0.8 },
	} {
		t.Run(reason, func(t *testing.T) {
			r := load()
			mutate(&r)
			if r.Check() == nil {
				t.Fatal("门槛未生效")
			}
		})
	}
}
