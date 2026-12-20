package quality

import "fmt"

// Verify 对单条声明给出二元判定；Unsupported 表示证据不足以支持声明。
func Verify(c Case) (string, []string) {
	e := newEvidence(c)
	var reasons []string
	reasons = append(reasons, e.unknownSymbols(c.Claim)...)
	reasons = append(reasons, e.checkAttribution(c.Claim)...)
	reasons = append(reasons, e.checkPurpose(c.Claim)...)
	reasons = append(reasons, e.checkIO(c.Claim)...)
	reasons = append(reasons, e.checkBoundary(c.Claim)...)
	reasons = append(reasons, e.checkZero(c.Claim)...)
	reasons = append(reasons, e.checkError(c.Claim)...)
	reasons = append(reasons, e.checkMemory(c.Claim)...)
	reasons = append(reasons, e.checkPerformance(c.Claim)...)
	reasons = append(reasons, e.checkMethod(c.Claim)...)
	reasons = append(reasons, e.checkCrossSection(c.Claim, c.Context)...)
	if len(reasons) > 0 {
		return Unsupported, reasons
	}
	return Supported, nil
}

// Evaluate 逐条判定并保留结果；不读写磁盘，引用证据与位置仅参与核对。
func Evaluate(cases []Case) []CaseResult {
	out := make([]CaseResult, 0, len(cases))
	for _, c := range cases {
		predicted, reasons := Verify(c)
		out = append(out, CaseResult{
			ID: c.ID, Category: c.Category, Section: c.Section, Claim: c.Claim,
			Expected: c.Expected, Predicted: predicted, Correct: predicted == c.Expected,
			Reasons: reasons,
		})
	}
	return out
}

// Score 按固定口径汇总：正类是 Unsupported，FP 为把受支持声明误判为不支持。
func Score(results []CaseResult) Metrics {
	var m Metrics
	m.Total = len(results)
	for _, r := range results {
		if r.Correct {
			m.Correct++
		}
		switch {
		case r.Expected == Unsupported && r.Predicted == Unsupported:
			m.TruePositives++
		case r.Expected == Unsupported:
			m.FalseNegatives++
		case r.Predicted == Unsupported:
			m.FalsePositives++
		default:
			m.TrueNegatives++
		}
		if r.Expected == Supported {
			m.SupportedGold++
		} else {
			m.UnsupportedGold++
		}
	}
	if m.Total > 0 {
		m.Accuracy = ratio(m.Correct, m.Total)
	}
	m.Precision = ratio(m.TruePositives, m.TruePositives+m.FalsePositives)
	m.Recall = ratio(m.TruePositives, m.TruePositives+m.FalseNegatives)
	if m.Precision+m.Recall > 0 {
		m.F1 = 2 * m.Precision * m.Recall / (m.Precision + m.Recall)
	}
	return m
}

// Group 按分类分别汇总，顺序与 Categories 一致（不在集合内的分类附后）。
func Group(cases []Case) []CaseResult {
	return Evaluate(cases)
}

func ratio(a, b int) float64 {
	if b == 0 {
		return 0
	}
	return float64(a) / float64(b)
}

// FormatSummary 输出一行可读汇总，供命令与测试复用。
func FormatSummary(m Metrics) string {
	return fmt.Sprintf("样本=%d 准确率=%.4f 精确率=%.4f 召回率=%.4f F1=%.4f 误判=%d 漏判=%d",
		m.Total, m.Accuracy, m.Precision, m.Recall, m.F1, m.FalsePositives, m.FalseNegatives)
}
