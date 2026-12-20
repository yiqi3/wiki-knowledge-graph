package quality

import (
	"math"
	"testing"
)

func TestTopFiveCountsUniquePathsOnly(t *testing.T) {
	q := Question{ExpectedPaths: []string{"a", "b", "c"}}
	r, hits, irrelevant := scoreQuestion("p", q, []string{"x", "a", "a", "a", "b", "c"})
	if hits != 2 || irrelevant != 3 || len(r.ReturnedPaths) != 5 || r.MRR != 0.5 || r.PrecisionAt5 != 0.4 || r.Recall != 2.0/3 {
		t.Fatal(r, hits, irrelevant)
	}
	other, _, _ := scoreQuestion("p", Question{ExpectedPaths: []string{"a", "b", "c", "d", "e", "f"}}, nil)
	m := Aggregate([]QuestionResult{r, other})
	if m["precision_at_5_ceiling"] != 0.8 || math.Abs(m["recall_at_5_ceiling"]-11.0/12) > 1e-9 {
		t.Fatal(m)
	}
}

func TestEmptyOrDuplicateLabelsRejected(t *testing.T) {
	for _, paths := range [][]string{nil, {""}, {"a", "a"}} {
		q := Question{ID: "test", Annotation: "依据", Query: "查询", ExpectedPaths: paths, ExpectedSymbols: []string{"Fn"}}
		if validateSet(QuestionSet{Project: "p", Questions: []Question{q}}) == nil {
			t.Fatal(paths)
		}
	}
}
