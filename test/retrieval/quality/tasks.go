package quality

import (
	"encoding/csv"
	"errors"
	"fmt"
	"io"
	"slices"
	"strings"

	"repo-wiki/internal/usage"
)

type TaskSummary = usage.Summary

func SummarizeTasks(input io.Reader) (TaskSummary, error) {
	r := csv.NewReader(input)
	r.FieldsPerRecord = 4
	header, err := r.Read()
	if err == nil {
		header[0] = strings.TrimPrefix(header[0], "\uFEFF")
	}
	if err != nil || !slices.Equal(header, usage.Header()) {
		return TaskSummary{}, errors.New("任务统计表头应为 " + strings.Join(usage.Header(), ","))
	}
	var report TaskSummary
	seen := map[string]bool{}
	for {
		row, err := r.Read()
		if err == io.EOF {
			break
		}
		if err != nil {
			return TaskSummary{}, fmt.Errorf("第 %d 条任务无法读取", report.Total+1)
		}
		record, err := usage.Parse(row[0], row[1], row[2], row[3])
		if err != nil {
			return TaskSummary{}, fmt.Errorf("第 %d 条任务无效: %w", report.Total+1, err)
		}
		if seen[record.ID] {
			return TaskSummary{}, fmt.Errorf("第 %d 条任务重复", report.Total+1)
		}
		seen[record.ID] = true
		report.Add(record)
	}
	if report.Total == 0 {
		return TaskSummary{}, errors.New("没有真实任务记录，无法计算比例")
	}
	return report, nil
}
