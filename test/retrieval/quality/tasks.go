package quality

import (
	"encoding/csv"
	"errors"
	"fmt"
	"io"
	"strings"
)

// 普通任务的真实搜索行为只能由调用方观察，离线统计不从命中率猜测工具使用情况。
type TaskSummary struct {
	Total         int     `json:"total_tasks"`
	Context       int     `json:"used_context"`
	WithoutSearch int     `json:"without_source_search"`
	Searched      int     `json:"used_source_search"`
	Gaps          int     `json:"gaps_found_by_search"`
	ContextOnly   int     `json:"used_context_without_search"`
	Rate          float64 `json:"without_source_search_rate"`
}

func SummarizeTasks(input io.Reader) (TaskSummary, error) {
	r := csv.NewReader(input)
	r.FieldsPerRecord = 4
	header, err := r.Read()
	if err != nil || strings.TrimPrefix(header[0], "\uFEFF") != "task_id" || header[1] != "used_context" || header[2] != "source_search" || header[3] != "gap_found" {
		return TaskSummary{}, errors.New("任务统计表头应为 task_id,used_context,source_search,gap_found")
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
		id := strings.TrimSpace(row[0])
		if id == "" || seen[id] {
			return TaskSummary{}, fmt.Errorf("第 %d 条任务标识为空或重复", report.Total+1)
		}
		seen[id] = true
		for _, flag := range row[1:] {
			if flag != "0" && flag != "1" {
				return TaskSummary{}, fmt.Errorf("第 %d 条任务的标记须为 0 或 1", report.Total+1)
			}
		}
		if row[3] == "1" && (row[1] != "1" || row[2] != "1") {
			return TaskSummary{}, fmt.Errorf("第 %d 条任务缺少查询或搜索，无法确认知识遗漏", report.Total+1)
		}
		report.add(row)
	}
	if report.Total == 0 {
		return TaskSummary{}, errors.New("没有真实任务记录，无法计算比例")
	}
	report.Rate = float64(report.WithoutSearch) / float64(report.Total)
	return report, nil
}

func (report *TaskSummary) add(row []string) {
	report.Total++
	if row[1] == "1" {
		report.Context++
	}
	if row[2] == "1" {
		report.Searched++
	} else {
		report.WithoutSearch++
		if row[1] == "1" {
			report.ContextOnly++
		}
	}
	if row[3] == "1" {
		report.Gaps++
	}
}
