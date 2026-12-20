// budget 负责上下文预算的默认值、上限与回执构造。
package context

import "repo-wiki/internal/model"

// resolveBudget 按是否自动与任务复杂度算出有效预算；显式值限制在 1000~8000。
func (e *Engine) resolveBudget(req Request, task model.TaskType) (budget int, auto bool) {
	budget = req.TokenBudget
	if budget <= 0 {
		auto = true
		budget = e.opts.DefaultBudget
		if isComplex(task) {
			budget = e.opts.ComplexBudget
		}
	}
	if budget < 1000 {
		budget = 1000
	}
	if budget > 8000 {
		budget = 8000
	}
	return budget, auto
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
