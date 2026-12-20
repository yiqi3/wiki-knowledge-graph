package quality

import "testing"

func TestEvaluateMainAndHoldout(t *testing.T) {
	main, err := LoadDir("../cases")
	if err != nil {
		t.Fatal(err)
	}
	report, err := Run(main, zeroTime)
	if err != nil {
		t.Fatal(err)
	}
	if report.Metrics.Total != 48 || report.Metrics.Accuracy != 1 || report.Metrics.FalsePositives != 0 || report.Metrics.FalseNegatives != 0 {
		t.Fatalf("主集指标异常: %+v", report.Metrics)
	}
	for _, c := range report.Cases {
		if !c.Correct {
			t.Fatalf("主集未命中 %s: %v", c.ID, c.Reasons)
		}
	}
	holdout, err := LoadDir("../holdout")
	if err != nil {
		t.Fatal(err)
	}
	holdReport, err := Run(holdout, zeroTime)
	if err != nil {
		t.Fatal(err)
	}
	if holdReport.Metrics.Total != 24 || holdReport.Metrics.Accuracy != 1 {
		t.Fatalf("留出集指标异常: %+v", holdReport.Metrics)
	}
	if holdReport.DatasetSHA256 == report.DatasetSHA256 {
		t.Fatal("两个数据集摘要不应相同")
	}
}

func TestDiagnosticRetainsKnownMisses(t *testing.T) {
	cases, err := LoadDir("../diagnostic")
	if err != nil {
		t.Fatal(err)
	}
	report, err := Run(cases, zeroTime)
	if err != nil {
		t.Fatal(err)
	}
	if report.Metrics.FalseNegatives == 0 || report.Metrics.FalsePositives != 0 {
		t.Fatalf("诊断集需要保留漏判且不能误判: %+v", report.Metrics)
	}
	missed := map[string]bool{}
	for _, c := range report.Cases {
		if !c.Correct {
			if c.Expected != Unsupported || c.Predicted != Supported {
				t.Fatalf("只应记录漏判: %+v", c)
			}
			missed[c.ID] = true
		}
	}
	for _, id := range []string{"dg-01", "dg-02", "dg-06", "dg-07", "dg-09", "dg-11"} {
		if !missed[id] {
			t.Fatalf("缺少已知漏判 %s", id)
		}
	}
}
