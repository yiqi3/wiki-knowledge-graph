// engine 编排任务上下文的检索、排序、文件匹配、预算裁剪与缺口输出。
package context

import (
	"context"
	"errors"
	"strings"

	"repo-wiki/internal/model"
	"repo-wiki/internal/retrieval"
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
	taskType, source := identifyTask(req.Query, req.TaskType)
	keywords := extractKeywords(req.Query)
	queryTokens := retrieval.NormalizeQuery(req.Query)
	maxItems := req.MaxItems
	if maxItems <= 0 || maxItems > 20 {
		maxItems = e.opts.MaxItems
	}
	maxItemTokens := req.MaxItemTokens
	if maxItemTokens <= 0 {
		maxItemTokens = e.opts.MaxItemTokens
	}
	resp := Response{
		Task:        TaskSection{TaskType: taskType, TaskTypeSource: source, Keywords: keywords, TargetModules: []string{}, RelatedSymbols: []string{}},
		Knowledge:   []KnowledgeItem{},
		Files:       []FileItem{},
		Relations:   RelationsSection{Enabled: req.IncludeRelations, Items: []RelationItem{}},
		History:     HistorySection{Enabled: req.IncludeHistory, Items: []HistoryItem{}},
		Gaps:        GapsSection{Items: []GapItem{}},
		Suggestions: []string{},
	}
	if resp.Relations.Enabled {
		resp.Relations.Note = "关系图谱尚未接入，本条未启用证据检索，不编造调用关系"
	}
	if resp.History.Enabled {
		resp.History.Note = "历史决策来源尚未接入，本条为空"
	}
	if len(queryTokens) == 0 {
		resp.Gaps.Status = "blocked"
		resp.Gaps.Reason = "empty_query"
		resp.Confidence = model.ConfidenceLow
		resp.Suggestions = append(resp.Suggestions, "查询没有可用词元，请补充更具体的模块名、函数名或问题描述")
		return resp, nil
	}
	hits, err := e.store.SearchDocs(queryTokens, hitLimit(maxItems))
	if err != nil {
		return Response{}, err
	}
	ranked := retrieval.Rank(hits, taskType, e.opts.MinScore, hitLimit(maxItems))
	files, _ := e.store.ListFiles()
	fileIndex := make(map[string]model.FileEntry, len(files))
	for _, f := range files {
		fileIndex[f.Path] = f
	}
	if len(ranked) == 0 {
		resp.Gaps.Status = "blocked"
		resp.Gaps.Reason = "not_found"
		resp.Gaps.Items = append(resp.Gaps.Items, GapItem{Type: "not_in_kb", Reason: "知识库未找到足够相关的信息"})
		resp.Confidence = model.ConfidenceLow
		resp.Suggestions = append(resp.Suggestions, "知识库未找到足够相关的信息，请读取源码确认或补充知识")
		e.fillBudget(&resp, req, maxItems, maxItemTokens, 0, 0)
		return resp, nil
	}
	conf := retrieval.ConfidenceOf(ranked)
	resp.Confidence = conf
	budget := req.TokenBudget
	auto := false
	if budget <= 0 {
		auto = true
		if isComplex(taskType) {
			budget = e.opts.ComplexBudget
		} else {
			budget = e.opts.DefaultBudget
		}
	}
	if budget < 1000 {
		budget = 1000
	}
	if budget > 8000 {
		budget = 8000
	}
	used, omitted, truncated := 0, 0, false
	seen := make(map[string]bool)
	for _, it := range ranked {
		if len(resp.Knowledge) >= maxItems {
			omitted++
			truncated = true
			resp.Gaps.Items = append(resp.Gaps.Items, GapItem{Type: "found_not_read", Path: it.Path, Reason: "max_items", Tier: it.Kind})
			continue
		}
		body := e.bodyFor(it)
		if seen[it.Path] {
			continue
		}
		seen[it.Path] = true
		// 超单条上限整条剔除、不截断，避免把长页面摘录成误导性的半句话。
		fullTokens := EstimateTokens(body)
		if fullTokens > maxItemTokens {
			omitted++
			truncated = true
			resp.Gaps.Items = append(resp.Gaps.Items, GapItem{Type: "found_not_read", Path: it.Path, Tokens: fullTokens, Reason: "item_too_large", Tier: it.Kind})
			continue
		}
		ex, tk := excerpt(body, maxItemTokens)
		if used+tk > budget && len(resp.Knowledge) > 0 {
			omitted++
			truncated = true
			resp.Gaps.Items = append(resp.Gaps.Items, GapItem{Type: "found_not_read", Path: it.Path, Tokens: tk, Reason: "budget_exhausted", Tier: it.Kind})
			continue
		}
		status := "unverified"
		if _, ok := fileIndex[it.Path]; ok {
			status = "verified_source_present"
		} else if it.Kind == "file" || it.Kind == "symbol" {
			resp.Gaps.Items = append(resp.Gaps.Items, GapItem{Type: "source_not_indexed", Path: it.Path, Reason: "路径不在文件索引中"})
		}
		ki := KnowledgeItem{
			Kind: it.Kind, Path: it.Path, Title: it.Title, Excerpt: ex, Tokens: tk,
			Score: it.Score, Confidence: it.Confidence, Why: it.Why,
			SourcePath: it.Path, KnowledgeStatus: status,
		}
		resp.Knowledge = append(resp.Knowledge, ki)
		used += tk
		if it.Kind == "file" || it.Kind == "symbol" {
			fi := FileItem{Path: it.Path, Purpose: it.Why, MatchedBy: "search", SourceStatus: "indexed"}
			if _, ok := fileIndex[it.Path]; !ok {
				fi.SourceStatus = "not_indexed"
				resp.Gaps.Items = append(resp.Gaps.Items, GapItem{Type: "source_not_indexed", Path: it.Path, Reason: "文件未扫描入库"})
			}
			if len(resp.Files) < maxItems {
				resp.Files = append(resp.Files, fi)
			}
		}
	}
	if used > budget {
		truncated = true
	}
	resp.Gaps.Status = "ok"
	if len(resp.Gaps.Items) > 0 {
		resp.Gaps.Status = "partial"
		resp.Gaps.Reason = resp.Gaps.Items[0].Reason
	}
	if conf == model.ConfidenceLow {
		resp.Gaps.Status = "blocked"
		if resp.Gaps.Reason == "" {
			resp.Gaps.Reason = "low_confidence"
		}
		resp.Suggestions = append(resp.Suggestions, "检索置信度低，建议读取相关源码核实后再下结论")
	}
	if conf == model.ConfidenceMedium {
		resp.Suggestions = append(resp.Suggestions, "存在中等置信度候选，请结合源码确认是否对应用户问题")
	}
	e.fillBudget(&resp, req, maxItems, maxItemTokens, used, omitted)
	resp.Budget.Auto = auto
	resp.Budget.Requested = req.TokenBudget
	resp.Budget.Effective = budget
	resp.Budget.Truncated = truncated
	resp.Budget.Sections = 7
	resp.Budget.Omitted = omitted
	return resp, nil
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

func hitLimit(maxItems int) int {
	if maxItems < 5 {
		return 5
	}
	return maxItems * 4
}

func isComplex(t model.TaskType) bool {
	switch t {
	case model.TaskArchitecture, model.TaskImpactAnalysis, model.TaskSecurityAnalysis,
		model.TaskPerfOptimization, model.TaskDBChange:
		return true
	}
	return false
}

func (e *Engine) fillBudget(resp *Response, req Request, maxItems, maxItemTokens, used, omitted int) {
	budget := req.TokenBudget
	if budget <= 0 {
		budget = e.opts.DefaultBudget
	}
	resp.Budget = BudgetSection{
		Requested: req.TokenBudget, Effective: budget, MaxItems: maxItems, MaxItemTokens: maxItemTokens,
		Used: used, Utilization: float64(used) / float64(budget), Sections: 7, Omitted: omitted, Truncated: omitted > 0,
	}
}
