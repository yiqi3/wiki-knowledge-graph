package quality

import (
	"time"
)

// Run 组装完整报告并附带题库摘要，便于历史结果与样本版本对应。
func Run(cases []Case, now time.Time) (Report, error) {
	hash, err := HashCases(cases)
	if err != nil {
		return Report{}, err
	}
	results := Evaluate(cases)
	r := Report{
		GeneratedAt:   now.UTC().Format(time.RFC3339),
		DatasetSHA256: hash,
		Metrics:       Score(results),
		PerCategory:   map[string]Metrics{},
		Cases:         results,
		Thresholds:    map[string]float64{"accuracy": 0.95, "precision": 0.95, "recall": 0.95},
		Notes: []string{
			"样本来自本仓库源码事实与通用合成样例，离线运行，不调用模型或第三方服务。",
			"正类为声明不被证据支持；误判是把受支持声明判为不支持，漏判是把不受支持声明判为支持。",
			"判定基于显式关键词与源码结构启发式，仅用于约束生成器回归，不代表人工语义理解。",
			"准确率、精确率、召回率与 F1 均按全部样本 micro 汇总，分类桶不参与总分母。",
		},
	}
	byCat := map[string][]Case{}
	for _, c := range cases {
		byCat[c.Category] = append(byCat[c.Category], c)
	}
	for _, category := range Categories {
		if list := byCat[category]; len(list) > 0 {
			r.PerCategory[category] = Score(Evaluate(list))
		}
	}
	return r, nil
}
