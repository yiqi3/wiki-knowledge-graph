// Package usage 只处理调用方主动报告的任务，不从检索命中、会话或日志推断搜索行为。
package usage

import (
	"errors"
	"strings"
	"unicode"
	"unicode/utf8"
)

type Record struct {
	ID       string `json:"-"`
	Context  bool
	Searched bool
	Gap      bool
}

func Parse(id, used, search, gap string) (Record, error) {
	for _, v := range []string{used, search, gap} {
		if v != "1" && v != "0" {
			return Record{}, errors.New("请明确填写三项标记，每项为 0 或 1")
		}
	}
	r := Record{ID: strings.TrimSpace(id), Context: used == "1", Searched: search == "1", Gap: gap == "1"}
	return r, r.Validate()
}

func (r Record) Validate() error {
	if r.ID == "" || len(r.ID) > 128 || !utf8.ValidString(r.ID) || r.ID != strings.TrimSpace(r.ID) || strings.IndexFunc(r.ID, unicode.IsControl) >= 0 {
		return errors.New("任务标识必须是 1 至 128 字节的非空文本")
	}
	if r.Gap && (!r.Context || !r.Searched) {
		return errors.New("未同时使用上下文和源码搜索，无法将遗漏归因于知识库")
	}
	return nil
}

type Summary struct {
	Total           int     `json:"total_tasks"`
	Context         int     `json:"used_context"`
	WithoutSearch   int     `json:"without_source_search"`
	Searched        int     `json:"used_source_search"`
	Gaps            int     `json:"gaps_found_by_search"`
	ContextOnly     int     `json:"used_context_without_search"`
	Rate            float64 `json:"without_source_search_rate"`
	ContextOnlyRate float64 `json:"context_without_search_rate"`
}

func (s *Summary) Add(r Record) {
	s.Total++
	if r.Context {
		s.Context++
	}
	if r.Searched {
		s.Searched++
	} else if r.Context {
		s.ContextOnly++
	}
	if r.Gap {
		s.Gaps++
	}
	s.Calculate()
}

// 两种比例都以全部已报告任务为分母。没有使用上下文也没有搜索的任务不计为上下文贡献。
func (s *Summary) Calculate() {
	s.WithoutSearch = s.Total - s.Searched
	if s.Total == 0 {
		s.Rate, s.ContextOnlyRate = 0, 0
		return
	}
	s.Rate = float64(s.WithoutSearch) / float64(s.Total)
	s.ContextOnlyRate = float64(s.ContextOnly) / float64(s.Total)
}

func Header() []string { return []string{"task_id", "used_context", "source_search", "gap_found"} }
