// Package lifecycle 管理知识生命周期：写入证据、状态流转、冲突保留与任务结束维护。
package lifecycle

import (
	"repo-wiki/internal/model"
	"repo-wiki/internal/storage"
)

// WriteInput 是一次知识写入请求，必须带证据与验证状态。
type WriteInput struct {
	DocKey      string   `json:"doc_key"`
	Path        string   `json:"path,omitempty"`
	Kind        string   `json:"kind"`
	Title       string   `json:"title"`
	Body        string   `json:"body"`
	Status      string   `json:"status"`
	Basis       string   `json:"basis,omitempty"`
	Module      string   `json:"module,omitempty"`
	Symbols     []string `json:"symbols,omitempty"`
	Summary     string   `json:"summary,omitempty"`
	SourceFiles []string `json:"source_files,omitempty"`
	Actor       string   `json:"actor,omitempty"`
}

// WriteOutcome 返回写入结果；发生冲突时原知识保留且不覆盖。
type WriteOutcome struct {
	Written          bool   `json:"written"`
	Status           string `json:"status"`
	Version          int    `json:"version,omitempty"`
	ConflictRecorded bool   `json:"conflict_recorded"`
	Note             string `json:"note,omitempty"`
}

// CloseInput 是任务结束时的维护输入；ChangedFiles 为空时自动取工作区差异。
type CloseInput struct {
	Query           string   `json:"query,omitempty"`
	ChangedFiles    []string `json:"changed_files,omitempty"`
	Findings        []string `json:"findings,omitempty"`
	Decisions       []string `json:"decisions,omitempty"`
	Issues          []string `json:"issues,omitempty"`
	VerifiedResults []string `json:"verified_results,omitempty"`
	CommitHash      string   `json:"commit_hash,omitempty"`
}

// CloseSuggestion 描述一条受影响知识及建议动作。
type CloseSuggestion struct {
	DocKey        string `json:"doc_key"`
	Path          string `json:"path,omitempty"`
	Kind          string `json:"kind,omitempty"`
	OldStatus     string `json:"old_status,omitempty"`
	NewStatus     string `json:"new_status,omitempty"`
	Reason        string `json:"reason"`
	NeedsReverify bool   `json:"needs_reverify"`
}

// CloseOutcome 是任务结束维护结果：只给建议并标记风险，不自动写入未验证知识。
type CloseOutcome struct {
	Changes          []model.Change    `json:"changes"`
	AffectedDocs     []CloseSuggestion `json:"affected_docs"`
	StaleMarked      []string          `json:"stale_marked"`
	SuggestedActions []string          `json:"suggested_actions"`
	Gaps             []string          `json:"gaps"`
	Summary          string            `json:"summary"`
}

// Conflicts 返回待处理冲突清单（委托存储层）。
func Conflicts(store *storage.Store, status string) ([]storage.ConflictRecord, error) {
	return store.ListConflicts(status)
}

// ResolveConflict 标记冲突已处理；不自动改写知识内容。
func ResolveConflict(store *storage.Store, id int64, resolution string) error {
	return store.ResolveConflict(id, resolution)
}
