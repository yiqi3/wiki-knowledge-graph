// engine 编排任务上下文：识别任务、检索排序、装入七段结构并给出预算与缺口。
package context

import (
	"context"
	"errors"
	"strings"

	"repo-wiki/internal/model"
	"repo-wiki/internal/retrieval"
	"repo-wiki/internal/storage"
)

// Engine 是任务上下文引擎。
type Engine struct {
	store Store
	opts  Options
}

// New 创建上下文引擎；非正值参数用默认值补齐。
func New(store Store, opts Options) *Engine {
	d := DefaultOptions()
	if opts.MaxItems > 0 {
		d.MaxItems = opts.MaxItems
	}
	if opts.DefaultBudget > 0 {
		d.DefaultBudget = opts.DefaultBudget
	}
	if opts.ComplexBudget > 0 {
		d.ComplexBudget = opts.ComplexBudget
	}
	if opts.MaxItemTokens > 0 {
		d.MaxItemTokens = opts.MaxItemTokens
	}
	if opts.MinScore > 0 {
		d.MinScore = opts.MinScore
	}
	if store == nil {
		store = emptyStore{}
	}
	return &Engine{store: store, opts: d}
}

type emptyStore struct{}

func (emptyStore) SearchDocs([]string, int) ([]model.DocHit, error) { return nil, nil }
func (emptyStore) ListFiles() ([]model.FileEntry, error)            { return nil, nil }
func (emptyStore) GetFile(string) (model.FileEntry, bool, error) {
	return model.FileEntry{}, false, nil
}

// Build 生成七段任务上下文；无命中时如实返回 blocked/not_found。
func (e *Engine) Build(ctx context.Context, req Request) (Response, error) {
	if strings.TrimSpace(req.Query) == "" {
		return Response{}, errors.New("query 不能为空")
	}
	if raw := strings.TrimSpace(req.Scope); raw != "" {
		s, ok := e.store.(*storage.Store)
		if !ok {
			return Response{}, storage.ErrScope
		}
		view, err := s.ForScope(raw)
		if err != nil {
			return Response{}, err
		}
		e = &Engine{store: view, opts: e.opts}
	}
	taskType, source := identifyTask(req.Query, req.TaskType)
	maxItems := req.MaxItems
	if maxItems <= 0 || maxItems > 20 {
		maxItems = e.opts.MaxItems
	}
	maxItemTokens := req.MaxItemTokens
	if maxItemTokens <= 0 {
		maxItemTokens = e.opts.MaxItemTokens
	}
	resp := newResponse(req, taskType, source, e.opts)
	queryTokens := retrieval.NormalizeQuery(req.Query)
	if len(queryTokens) == 0 {
		e.block(&resp, "empty_query", "查询没有可用词元，请补充更具体的模块名、函数名或问题描述")
		e.fillBudget(&resp, req, maxItems, maxItemTokens, 0, 0)
		return resp, nil
	}
	hits, err := e.candidates(ctx, req.Query, queryTokens, hitLimit(maxItems), &resp)
	if err != nil {
		return Response{}, err
	}
	ranked := retrieval.Rank(hits, taskType, e.opts.MinScore, hitLimit(maxItems))
	if len(ranked) == 0 {
		resp.Gaps.Items = append(resp.Gaps.Items, GapItem{Type: "not_in_kb", Reason: "知识库未找到足够相关的信息"})
		e.block(&resp, "not_found", "知识库未找到足够相关的信息，请读取源码确认或补充知识")
		e.fillBudget(&resp, req, maxItems, maxItemTokens, 0, 0)
		return resp, nil
	}
	conf := retrieval.ConfidenceOf(ranked)
	resp.Confidence = conf
	budget, _ := e.resolveBudget(req, taskType)
	ins := &itemInserter{
		e: e, resp: &resp, maxItems: maxItems,
		maxItemTokens: maxItemTokens, budget: budget, seen: map[string]bool{},
	}
	if err := ins.addRanked(ranked); err != nil {
		return Response{}, err
	}
	if err := ins.addHistory(); err != nil {
		return Response{}, err
	}

	resp.Gaps.Status = "ok"
	if len(resp.Gaps.Items) > 0 {
		resp.Gaps.Status = "partial"
		resp.Gaps.Reason = resp.Gaps.Items[0].Reason
	}
	e.fillRelations(&resp, relationTerms(req.Query, resp.Task.Keywords), maxItems)
	if len(resp.Knowledge) == 0 {
		e.block(&resp, "budget_exhausted", "请调整预算或缩小查询范围")
	} else if conf == model.ConfidenceLow {
		resp.Gaps.Status = "blocked"
		if resp.Gaps.Reason == "" {
			resp.Gaps.Reason = "low_confidence"
		}
		resp.Suggestions = append(resp.Suggestions, "检索置信度低，建议读取相关源码核实后再下结论")
	}
	if conf == model.ConfidenceMedium {
		resp.Suggestions = append(resp.Suggestions, "存在中等置信度候选，请结合源码确认是否对应用户问题")
	}
	e.fillBudget(&resp, req, maxItems, maxItemTokens, ins.used, ins.omitted)
	return resp, nil
}

func newResponse(req Request, task model.TaskType, source string, opts Options) Response {
	keywords := extractKeywords(req.Query)
	resp := Response{
		Task:      TaskSection{TaskType: task, TaskTypeSource: source, Keywords: keywords, TargetModules: []string{}, RelatedSymbols: []string{}},
		Knowledge: []KnowledgeItem{}, Files: []FileItem{},
		Relations: RelationsSection{Enabled: req.IncludeRelations, Items: []RelationItem{}},
		History:   HistorySection{Enabled: req.IncludeHistory, Items: []HistoryItem{}},
		Gaps:      GapsSection{Items: []GapItem{}}, Suggestions: []string{},
	}
	if resp.History.Enabled {
		resp.History.Note = "未找到关联的项目决策或经验记录"
	}
	return resp
}

func (e *Engine) block(resp *Response, reason, suggestion string) {
	resp.Gaps.Status = "blocked"
	resp.Gaps.Reason = reason
	resp.Confidence = model.ConfidenceLow
	resp.Suggestions = append(resp.Suggestions, suggestion)
}

func (e *Engine) bodyFor(it model.SearchItem) string {
	if it.Content != "" {
		return it.Content
	}
	if it.Snippet != "" {
		return it.Snippet
	}
	if file, ok, err := e.store.GetFile(it.Path); err == nil && ok {
		return file.Path
	}
	return ""
}
