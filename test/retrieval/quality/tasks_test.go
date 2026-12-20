package quality

import (
	"strings"
	"testing"
)

func TestSummarizeTasks(t *testing.T) {
	const header = "task_id,used_context,source_search,gap_found\r\n"
	report, err := SummarizeTasks(strings.NewReader("\uFEFF" + header + "a,1,0,0\r\nb,1,1,1\r\nc,0,0,0\r\nd,0,1,0\r\n"))
	if err != nil || report != (TaskSummary{Total: 4, Context: 2, WithoutSearch: 2, Searched: 2, Gaps: 1, ContextOnly: 1, Rate: 0.5, ContextOnlyRate: 0.25}) {
		t.Fatal(report, err)
	}
	for _, input := range []string{"", header, header + ",1,0,0", header + "a,1,1,0\na,1,0,0", header + "a,0,1,1", header + "a,1,0,1", header + "a,?,0,0", header + "a,1,1"} {
		if _, err := SummarizeTasks(strings.NewReader(input)); err == nil {
			t.Errorf("接受了非法输入 %q", input)
		}
	}
}
