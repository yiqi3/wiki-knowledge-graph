// metrics 汇总每题的召回、精确率、MRR 与无关结果比例，口径写死便于独立复算。
package quality

// MetricKeys 列出聚合指标键，顺序固定。
var MetricKeys = []string{"recall_at_5", "precision_at_5", "precision_at_k", "mrr", "irrelevant_ratio"}

// scoreQuestion 按返回路径与标注路径计算单题指标；Precision@5 固定分母 5。
func scoreQuestion(project string, q Question, paths []string) (QuestionResult, int, int) {
	paths = paths[:min(5, len(paths))]
	r := QuestionResult{
		Project: project, ID: q.ID, Category: q.Category, Style: q.Style, Query: q.Query,
		ExpectedPaths: q.ExpectedPaths, ExpectedSymbols: q.ExpectedSymbols, ExpectedCards: q.ExpectedCards,
		ReturnedPaths: paths, RelevantPaths: []string{}, SymbolHits: []string{},
	}
	if r.ExpectedPaths == nil {
		r.ExpectedPaths = []string{}
	}
	if r.ExpectedSymbols == nil {
		r.ExpectedSymbols = []string{}
	}
	if r.ExpectedCards == nil {
		r.ExpectedCards = []string{}
	}
	if r.ReturnedPaths == nil {
		r.ReturnedPaths = []string{}
	}
	expected := toSet(q.ExpectedPaths)
	hits := 0
	for i, p := range paths {
		if expected[p] {
			// 同一路径占用后续名次，但重复结果没有新增信息。
			delete(expected, p)
			hits++
			r.RelevantPaths = append(r.RelevantPaths, p)
			if r.FirstRelevantRank == 0 {
				r.FirstRelevantRank = i + 1
			}
		}
	}
	if total := len(q.ExpectedPaths); total > 0 {
		r.Recall = float64(hits) / float64(total)
	}
	r.PrecisionAt5 = float64(hits) / 5.0
	if len(paths) > 0 {
		r.PrecisionAtK = float64(hits) / float64(len(paths))
	}
	if r.FirstRelevantRank > 0 {
		r.MRR = 1.0 / float64(r.FirstRelevantRank)
	}
	return r, hits, len(paths) - hits
}

// Aggregate 把逐题明细聚合成宏平均指标；无关比例按实际返回条数 micro 汇总。
func Aggregate(results []QuestionResult) map[string]float64 {
	out := make(map[string]float64, len(MetricKeys))
	if len(results) == 0 {
		for _, k := range MetricKeys {
			out[k] = 0
		}
		return out
	}
	var recall, p5, pk, mrr, pMax, rMax float64
	var returned, hits int
	for _, r := range results {
		if want := len(r.ExpectedPaths); want > 0 {
			pMax += float64(min(want, 5)) / 5
			rMax += float64(min(want, 5)) / float64(want)
		}
		recall += r.Recall
		p5 += r.PrecisionAt5
		pk += r.PrecisionAtK
		mrr += r.MRR
		returned += len(r.ReturnedPaths)
		hits += len(r.RelevantPaths)
	}
	n := float64(len(results))
	out["precision_at_5_ceiling"] = pMax / n
	out["recall_at_5_ceiling"] = rMax / n
	out["recall_at_5"] = recall / n
	out["precision_at_5"] = p5 / n
	out["precision_at_k"] = pk / n
	out["mrr"] = mrr / n
	if returned > 0 {
		out["irrelevant_ratio"] = float64(returned-hits) / float64(returned)
	} else {
		out["irrelevant_ratio"] = 0
	}
	return out
}

// groupBy 按键分组后聚合，用于分档与分查询风格统计。
func groupBy(results []QuestionResult, key func(QuestionResult) string) map[string]map[string]float64 {
	groups := make(map[string][]QuestionResult)
	for _, r := range results {
		groups[key(r)] = append(groups[key(r)], r)
	}
	out := make(map[string]map[string]float64, len(groups))
	for k, list := range groups {
		out[k] = Aggregate(list)
		out[k]["count"] = float64(len(list))
	}
	return out
}

func toSet(list []string) map[string]bool {
	m := make(map[string]bool, len(list))
	for _, s := range list {
		m[s] = true
	}
	return m
}
