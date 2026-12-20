// Package context 实现任务上下文引擎：识别任务、检索排序、预算裁剪并输出七段结构。
package context

import (
	"repo-wiki/internal/model"
)

// Store 是上下文引擎依赖的项目存储最小接口，便于用假实现测试。
type Store interface {
	SearchDocs(tokens []string, limit int) ([]model.DocHit, error)
	GetFile(path string) (model.FileEntry, bool, error)
}

// Options 是上下文引擎的默认参数。
type Options struct {
	MaxItems      int
	DefaultBudget int
	ComplexBudget int
	MaxItemTokens int
	MinScore      float64
}

// DefaultOptions 返回文档约定的默认值：最多 5 个对象、普通 2000/复杂 4000 token、单条 1200。
func DefaultOptions() Options {
	return Options{MaxItems: 5, DefaultBudget: 2000, ComplexBudget: 4000, MaxItemTokens: 1200, MinScore: 0.15}
}

// Request 是 kb_context 的入参。
type Request struct {
	ProjectID        string `json:"project_id,omitempty"`
	Query            string `json:"query"`
	TaskType         string `json:"task_type,omitempty"`
	Scope            string `json:"scope,omitempty"`
	MaxItems         int    `json:"max_items,omitempty"`
	TokenBudget      int    `json:"token_budget,omitempty"`
	MaxItemTokens    int    `json:"max_item_tokens,omitempty"`
	IncludeRelations bool   `json:"include_relations,omitempty"`
	IncludeHistory   bool   `json:"include_history,omitempty"`
}

// TaskSection 是返回结构的「任务识别」段。
type TaskSection struct {
	TaskType       model.TaskType `json:"task_type"`
	TaskTypeSource string         `json:"task_type_source"`
	Keywords       []string       `json:"keywords"`
	TargetModules  []string       `json:"target_modules"`
	RelatedSymbols []string       `json:"related_symbols"`
}

// KnowledgeItem 是「核心知识」中的一条。
type KnowledgeItem struct {
	DocKey          string           `json:"doc_key,omitempty"`
	Kind            string           `json:"kind"`
	Path            string           `json:"path"`
	Title           string           `json:"title,omitempty"`
	Excerpt         string           `json:"excerpt,omitempty"`
	Tokens          int              `json:"tokens"`
	Score           float64          `json:"score"`
	Confidence      model.Confidence `json:"confidence"`
	Why             string           `json:"why,omitempty"`
	SourcePath      string           `json:"source_path,omitempty"`
	KnowledgeStatus string           `json:"knowledge_status,omitempty"`
}

// FileItem 是「相关文件」中的一条。
type FileItem struct {
	Path         string   `json:"path"`
	Symbols      []string `json:"symbols,omitempty"`
	Purpose      string   `json:"purpose,omitempty"`
	MatchedBy    string   `json:"matched_by,omitempty"`
	SourceStatus string   `json:"source_status"`
}

// RelationItem 描述一条关系证据；当前无图谱时留空，不编造。
type RelationItem struct {
	From   string `json:"from"`
	To     string `json:"to"`
	Type   string `json:"type"`
	Source string `json:"source"`
	Line   int    `json:"line,omitempty"`
	Status string `json:"status"`
}

// RelationsSection 是「关系信息」段。
type RelationsSection struct {
	Enabled bool           `json:"enabled"`
	Items   []RelationItem `json:"items"`
	Note    string         `json:"note,omitempty"`
}

// HistoryItem 是「历史决策」中的一条。
type HistoryItem struct {
	DocKey      string   `json:"doc_key"`
	Version     int      `json:"version"`
	SourceFiles []string `json:"source_files,omitempty"`
	Basis       string   `json:"basis,omitempty"`
	Tokens      int      `json:"tokens"`
	Topic       string   `json:"topic"`
	Summary     string   `json:"summary"`
	Status      string   `json:"status,omitempty"`
}

// HistorySection 是「历史决策」段。
type HistorySection struct {
	Enabled bool          `json:"enabled"`
	Items   []HistoryItem `json:"items"`
	Note    string        `json:"note,omitempty"`
}

// GapItem 描述一条知识缺口。
type GapItem struct {
	Symbol string `json:"symbol,omitempty"`
	Type   string `json:"type"`
	Path   string `json:"path,omitempty"`
	Tokens int    `json:"tokens,omitempty"`
	Reason string `json:"reason,omitempty"`
	Tier   string `json:"tier,omitempty"`
}

// GapsSection 是「知识缺口」段。
type GapsSection struct {
	Status string    `json:"status"`
	Reason string    `json:"reason,omitempty"`
	Items  []GapItem `json:"items"`
}

// BudgetSection 是预算回执。
type BudgetSection struct {
	Requested     int     `json:"requested"`
	Effective     int     `json:"effective"`
	Auto          bool    `json:"auto"`
	MaxItems      int     `json:"max_items"`
	MaxItemTokens int     `json:"max_item_tokens"`
	Used          int     `json:"used"`
	Utilization   float64 `json:"utilization"`
	Sections      int     `json:"sections"`
	Truncated     bool    `json:"truncated"`
	Omitted       int     `json:"omitted"`
}

// Response 是七段固定结构的任务上下文。
type Response struct {
	Task        TaskSection      `json:"task"`
	Knowledge   []KnowledgeItem  `json:"knowledge"`
	Files       []FileItem       `json:"files"`
	Relations   RelationsSection `json:"relations"`
	History     HistorySection   `json:"history"`
	Gaps        GapsSection      `json:"gaps"`
	Suggestions []string         `json:"suggestions"`
	Budget      BudgetSection    `json:"budget"`
	Confidence  model.Confidence `json:"confidence"`
}
