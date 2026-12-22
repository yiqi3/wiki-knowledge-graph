// inputs 定义各工具的入参结构，字段用 snake_case 与设计文档一致。
package mcp

// contextInput 对应 kb_context。
type contextInput struct {
	WorkspaceID      string `json:"workspace_id,omitempty"`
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

type projectInput struct {
	WorkspaceID string `json:"workspace_id,omitempty"`
	Action      string `json:"action"`
	ProjectID   string `json:"project_id,omitempty"`
	RepoRoot    string `json:"repo_root,omitempty"`
}

type changesInput struct {
	WorkspaceID string `json:"workspace_id,omitempty"`
	ProjectID   string `json:"project_id,omitempty"`
	Action      string `json:"action"`
	Base        string `json:"base,omitempty"`
	Target      string `json:"target,omitempty"`
}

type knowledgeWriteInput struct {
	ProjectID   string   `json:"project_id,omitempty"`
	Kind        string   `json:"kind"`
	Path        string   `json:"path"`
	Title       string   `json:"title"`
	Content     string   `json:"content"`
	SourceFiles []string `json:"source_files,omitempty"`
	Basis       string   `json:"basis,omitempty"`
	Status      string   `json:"status,omitempty"`
	Module      string   `json:"module,omitempty"`
	Symbols     []string `json:"symbols,omitempty"`
	Summary     string   `json:"summary,omitempty"`
}

type memoryInput struct {
	ProjectID string `json:"project_id,omitempty"`
	Action    string `json:"action"`
	Scope     string `json:"scope,omitempty"`
	Topic     string `json:"topic,omitempty"`
	Content   string `json:"content,omitempty"`
}

type graphInput struct {
	WorkspaceID string `json:"workspace_id,omitempty"`
	ProjectID   string `json:"project_id,omitempty"`
	Action      string `json:"action"`
	Node        string `json:"node,omitempty"`
	Depth       int    `json:"depth,omitempty"`
	Direct      bool   `json:"direct,omitempty"`
	Full        bool   `json:"full,omitempty"`
}

type indexInput struct {
	WorkspaceID string `json:"workspace_id,omitempty"`
	ProjectID   string `json:"project_id,omitempty"`
	Action      string `json:"action"`
}

type sessionCloseInput struct {
	WorkspaceID     string   `json:"workspace_id,omitempty"`
	ProjectID       string   `json:"project_id,omitempty"`
	Query           string   `json:"query,omitempty"`
	ChangedFiles    []string `json:"changed_files,omitempty"`
	Findings        []string `json:"findings,omitempty"`
	Decisions       []string `json:"decisions,omitempty"`
	Issues          []string `json:"issues,omitempty"`
	VerifiedResults []string `json:"verified_results,omitempty"`
	CommitHash      string   `json:"commit_hash,omitempty"`
}

type maintenanceInput struct {
	ProjectID  string `json:"project_id,omitempty"`
	Action     string `json:"action"`
	DocKey     string `json:"doc_key,omitempty"`
	Reason     string `json:"reason,omitempty"`
	ConflictID int64  `json:"conflict_id,omitempty"`
	Resolution string `json:"resolution,omitempty"`
	Version    int    `json:"version,omitempty"`
	SourceRoot string `json:"source_root,omitempty"`
	Lang       string `json:"lang,omitempty"`
}
