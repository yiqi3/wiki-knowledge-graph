package usage

import (
	"strings"
	"testing"
)

func TestTaskValidation(t *testing.T) {
	for _, id := range []string{"", " ", "a\nb", strings.Repeat("x", 129), string([]byte{0xff})} {
		if _, err := Parse(id, "1", "0", "0"); err == nil {
			t.Fatal("任务标识未校验")
		}
	}
	for _, bits := range [][3]string{{"", "1", "0"}, {"1", "1", "true"}, {"1", "0", "1"}, {"0", "1", "1"}, {"2", "0", "0"}} {
		if _, err := Parse("task", bits[0], bits[1], bits[2]); err == nil {
			t.Fatal(bits)
		}
	}
}

func TestSummaryCountsSearchSeparately(t *testing.T) {
	var m Summary
	for _, r := range []Record{
		{ID: "1", Context: true}, {ID: "2"}, {ID: "3", Context: true, Searched: true, Gap: true}, {ID: "4", Searched: true},
	} {
		m.Add(r)
	}
	if m.Total != 4 || m.Context != 2 || m.Searched != 2 || m.Gaps != 1 || m.Rate != .5 || m.ContextOnlyRate != .25 || m.ContextOnly != 1 || m.WithoutSearch != 2 {
		t.Fatal(m)
	}
}
